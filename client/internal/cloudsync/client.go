package cloudsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"salesdeal/client/internal/watermark"
)

// NewClient returns a cloud sync coordinator bound to the provided external
// interfaces. The returned client is loadable during scaffolding, but behavior
// remains intentionally unimplemented until phase work begins.
func NewClient(cfg Config) *Client {
	return &Client{Config: cfg}
}

// Run uploads one source-stream run and returns the observable result. It must
// never advance durable progress unless every item in the attempted batch has a
// safe cloud outcome.
func (c *Client) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	result := RunResult{
		Watermark:       req.InitialCursor,
		ConnectionState: ConnectionStateUnknown,
		Progress: Progress{
			SourceStream: sourceStreamName(req.SourceStream),
			State:        RunStatePending,
		},
	}

	token, err := c.deviceToken(req)
	if err != nil {
		result.ConnectionState = ConnectionStateNotPaired
		result.Progress.State = RunStateUnauthorized
		result.Progress.LastError = "device token unavailable"
		return result, nil
	}

	transport := c.transport(req)
	policy := c.retryPolicy()
	maxAttempts := c.maxAttempts(policy)
	backoffs, err := policy.BackoffSchedule(maxAttempts)
	if err != nil {
		result.Progress.State = RunStateFailed
		result.Progress.LastError = "retry schedule unavailable"
		return result, err
	}
	batchSize := effectiveBatchSize(req.BatchSize, c.Config.BatchSize)
	for start := 0; start < len(req.Messages); start += batchSize {
		end := start + batchSize
		if end > len(req.Messages) {
			end = len(req.Messages)
		}
		messages := append([]Message(nil), req.Messages[start:end]...)
		uploadReq := UploadBatchRequest{
			APIBaseURL:          firstNonEmpty(req.APIBaseURL, c.Config.APIBaseURL),
			AuthorizationBearer: token,
			SourceStream:        req.SourceStream,
			Messages:            messages,
			PayloadFingerprint:  payloadFingerprint(messages),
		}
		result.Progress.State = RunStateUploading
		result.Progress.Attempted += len(messages)

		for attempt := 1; attempt <= maxAttempts; attempt++ {
			result.Requests = append(result.Requests, uploadReq)
			response, err := transport.UploadBatch(ctx, uploadReq)
			failure, failed := requestLevelFailure(response, err)
			if !failed {
				break
			}

			if isUnauthorizedFailure(failure) {
				result.ConnectionState = ConnectionStateUnauthorized
				result.RequiresUserAction = true
			}

			lastError := requestFailureMessage(failure)
			if policy.IsRetryable(failure) && attempt < maxAttempts {
				result.Progress.State = RunStateRetrying
				result.Progress.RetriedBatches++
				result.Progress.LastError = lastError
				result.Backoffs = append(result.Backoffs, backoffs[attempt-1])
				continue
			}

			if result.ConnectionState == ConnectionStateUnknown {
				result.ConnectionState = ConnectionStateUnreachable
			}
			if isUnauthorizedFailure(failure) {
				result.Progress.State = RunStateUnauthorized
			} else {
				result.Progress.State = RunStateFailed
			}
			result.Progress.LastError = lastError
			return result, requestFailureError(failure)
		}
	}

	result.ConnectionState = ConnectionStateConnected
	result.Progress.State = RunStateSucceeded
	return result, nil
}

// BackoffSchedule returns the retry delays that would be used for the supplied
// total attempt budget.
func (c *Client) BackoffSchedule(totalAttempts int) ([]time.Duration, error) {
	if totalAttempts <= 0 {
		totalAttempts = c.maxAttempts(c.retryPolicy())
	}
	return c.retryPolicy().BackoffSchedule(totalAttempts)
}

func (c *Client) deviceToken(req RunRequest) (string, error) {
	if c.Config.TokenProvider != nil {
		token, err := c.Config.TokenProvider.DeviceToken()
		if err != nil {
			return "", err
		}
		return normalizeToken(token)
	}
	return normalizeToken(req.DeviceToken)
}

func (c *Client) transport(req RunRequest) BatchTransport {
	if c.Config.Transport != nil {
		return c.Config.Transport
	}
	if len(req.ResponseScript) > 0 {
		return &scriptedBatchTransport{script: req.ResponseScript}
	}
	return HTTPTransport{
		BaseURL:       firstNonEmpty(req.APIBaseURL, c.Config.APIBaseURL),
		TokenProvider: c.Config.TokenProvider,
	}
}

func (c *Client) retryPolicy() RetryPolicy {
	if c.Config.RetryPolicy != nil {
		return c.Config.RetryPolicy
	}
	return StandardRetryPolicy{MaxAttempts: c.Config.MaxAttempts}
}

func (c *Client) maxAttempts(policy RetryPolicy) int {
	if c.Config.MaxAttempts > 0 {
		return c.Config.MaxAttempts
	}
	if standard, ok := policy.(StandardRetryPolicy); ok && standard.MaxAttempts > 0 {
		return standard.MaxAttempts
	}
	return DefaultAttempts
}

func effectiveBatchSize(requestBatchSize, configuredBatchSize int) int {
	size := requestBatchSize
	if size <= 0 {
		size = configuredBatchSize
	}
	if size <= 0 {
		size = DefaultBatchSize
	}
	if size > MaxBatchSize {
		return MaxBatchSize
	}
	return size
}

func normalizeToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("device token is required")
	}
	return token, nil
}

func requestLevelFailure(response UploadBatchResponse, err error) (BatchFailure, bool) {
	if err != nil || response.TimedOut {
		return BatchFailure{
			StatusCode: response.StatusCode,
			Err:        err,
			TimedOut:   response.TimedOut,
		}, true
	}
	if response.StatusCode >= http.StatusBadRequest {
		return BatchFailure{StatusCode: response.StatusCode}, true
	}
	if malformedRequestLevelResponse(response) {
		return BatchFailure{
			StatusCode: response.StatusCode,
			Malformed:  true,
		}, true
	}
	return BatchFailure{}, false
}

func malformedRequestLevelResponse(response UploadBatchResponse) bool {
	body := strings.TrimSpace(response.Body)
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices || body == "" {
		return false
	}
	var decoded struct {
		Results json.RawMessage `json:"results"`
	}
	return json.Unmarshal([]byte(body), &decoded) != nil
}

func isUnauthorizedFailure(failure BatchFailure) bool {
	return failure.StatusCode == http.StatusUnauthorized || failure.StatusCode == http.StatusForbidden
}

func requestFailureMessage(failure BatchFailure) string {
	if failure.Malformed {
		return "malformed request-level response"
	}
	if failure.TimedOut {
		return "request timed out"
	}
	if failure.Err != nil {
		return sanitizeRequestDiagnostic(failure.Err.Error())
	}
	if failure.StatusCode != 0 {
		return fmt.Sprintf("request failed with status %d", failure.StatusCode)
	}
	return "request failed"
}

func requestFailureError(failure BatchFailure) error {
	return errors.New(requestFailureMessage(failure))
}

var bearerDiagnosticPattern = regexp.MustCompile(`(?i)Bearer\s+[^\s,;]+`)

func sanitizeRequestDiagnostic(value string) string {
	value = bearerDiagnosticPattern.ReplaceAllString(value, "Bearer [redacted]")
	if strings.TrimSpace(value) == "" {
		return "request failed"
	}
	return value
}

func payloadFingerprint(messages []Message) string {
	type identity struct {
		ClientMessageID string `json:"client_message_id"`
		SourceMessageID string `json:"source_message_id"`
	}
	payload := make([]identity, 0, len(messages))
	for _, message := range messages {
		payload = append(payload, identity{
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
		})
	}
	encoded, _ := json.Marshal(payload)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func sourceStreamName(stream watermark.SourceStream) string {
	return sourceStreamNameFromParts(stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimRight(strings.TrimSpace(value), "/")
		}
	}
	return ""
}

type scriptedBatchTransport struct {
	next   int
	script []ScriptedBatchResponse
}

func (t *scriptedBatchTransport) UploadBatch(_ context.Context, _ UploadBatchRequest) (UploadBatchResponse, error) {
	if t.next >= len(t.script) {
		return UploadBatchResponse{StatusCode: 200}, nil
	}
	item := t.script[t.next]
	t.next++
	if item.Err != nil {
		return UploadBatchResponse{
			StatusCode: item.StatusCode,
			Results:    append([]ItemResult(nil), item.Results...),
			Body:       item.Body,
			TimedOut:   item.TimedOut,
		}, item.Err
	}
	return UploadBatchResponse{
		StatusCode: item.StatusCode,
		Results:    append([]ItemResult(nil), item.Results...),
		Body:       item.Body,
		TimedOut:   item.TimedOut,
	}, nil
}

func sourceStreamNameFromParts(sourceSystem, sourceAccount, sourceStreamID string) string {
	if sourceSystem == "" && sourceAccount == "" {
		return sourceStreamID
	}
	if sourceStreamID == "" {
		return strings.Join(nonEmpty(sourceSystem, sourceAccount), "/")
	}
	return fmt.Sprintf("%s/%s/%s", sourceSystem, sourceAccount, sourceStreamID)
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}
