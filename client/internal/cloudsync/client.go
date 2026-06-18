package cloudsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
		result.Requests = append(result.Requests, uploadReq)
		result.Progress.State = RunStateUploading
		result.Progress.Attempted += len(messages)

		if _, err := transport.UploadBatch(ctx, uploadReq); err != nil {
			result.ConnectionState = ConnectionStateUnreachable
			result.Progress.State = RunStateFailed
			result.Progress.LastError = err.Error()
			return result, err
		}
	}

	result.ConnectionState = ConnectionStateConnected
	result.Progress.State = RunStateSucceeded
	return result, nil
}

// BackoffSchedule returns the retry delays that would be used for the supplied
// total attempt budget.
func (c *Client) BackoffSchedule(int) ([]time.Duration, error) {
	return nil, ErrNotImplemented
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
