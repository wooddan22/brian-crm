package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/localmail"
)

// HTTPTransport adapts the configured cloud API URL and device token to the
// canonical communications batch endpoint.
type HTTPTransport struct {
	BaseURL       string
	TokenProvider TokenProvider
	HTTPClient    *http.Client
}

// UploadBatch sends a single bounded batch to POST /api/communications:batch.
func (t HTTPTransport) UploadBatch(ctx context.Context, req UploadBatchRequest) (UploadBatchResponse, error) {
	if len(req.Messages) == 0 {
		return UploadBatchResponse{StatusCode: http.StatusOK}, nil
	}

	token, err := t.bearerToken(req)
	if err != nil {
		return UploadBatchResponse{}, err
	}
	baseURL := firstNonEmpty(req.APIBaseURL, t.BaseURL)
	if baseURL == "" {
		return UploadBatchResponse{}, errors.New("api base url is required")
	}

	body, err := json.Marshal(uploadMessagesRequest{Messages: uploadMessages(req.Messages)})
	if err != nil {
		return UploadBatchResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/communications:batch", bytes.NewReader(body))
	if err != nil {
		return UploadBatchResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := t.httpClient().Do(httpReq)
	if err != nil {
		return UploadBatchResponse{}, err
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return UploadBatchResponse{StatusCode: resp.StatusCode}, err
	}
	out := UploadBatchResponse{
		StatusCode: resp.StatusCode,
		Body:       string(rawBody),
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || len(rawBody) == 0 {
		return out, nil
	}

	var decoded uploadMessagesResponse
	if err := json.Unmarshal(rawBody, &decoded); err != nil {
		return out, nil
	}
	out.Results = itemResults(decoded.Results, req.Messages)
	return out, nil
}

func (t HTTPTransport) bearerToken(req UploadBatchRequest) (string, error) {
	if req.AuthorizationBearer != "" {
		return normalizeToken(req.AuthorizationBearer)
	}
	if t.TokenProvider == nil {
		return "", errors.New("device token provider is required")
	}
	return normalizeTokenFromProvider(t.TokenProvider)
}

func normalizeTokenFromProvider(provider TokenProvider) (string, error) {
	token, err := provider.DeviceToken()
	if err != nil {
		return "", err
	}
	return normalizeToken(token)
}

func (t HTTPTransport) httpClient() *http.Client {
	if t.HTTPClient != nil {
		return t.HTTPClient
	}
	return http.DefaultClient
}

type uploadMessagesRequest struct {
	Messages []uploadMessage `json:"messages"`
}

type uploadMessagesResponse struct {
	Results []api.UploadResult `json:"results"`
}

type uploadMessage struct {
	ClientMessageID    string              `json:"client_message_id"`
	SourceSystem       string              `json:"source_system"`
	SourceAccount      string              `json:"source_account"`
	SourceMailbox      string              `json:"source_mailbox,omitempty"`
	SourceMessageID    string              `json:"source_message_id"`
	SourceThreadID     string              `json:"source_thread_id,omitempty"`
	SourceChatID       string              `json:"source_chat_id,omitempty"`
	SourceKind         string              `json:"source_kind"`
	Direction          string              `json:"direction"`
	SourceTimezone     string              `json:"source_timezone,omitempty"`
	SourceOccurredAt   string              `json:"source_occurred_at,omitempty"`
	SourceTimestamp    string              `json:"source_timestamp,omitempty"`
	Subject            string              `json:"subject,omitempty"`
	From               localmail.Address   `json:"from"`
	To                 []localmail.Address `json:"to,omitempty"`
	CC                 []localmail.Address `json:"cc,omitempty"`
	BCC                []localmail.Address `json:"bcc,omitempty"`
	BodyText           string              `json:"body_text,omitempty"`
	BodyHTML           string              `json:"body_html,omitempty"`
	RawHeaders         map[string]string   `json:"raw_headers,omitempty"`
	ParticipantHandles []string            `json:"participant_handles,omitempty"`
}

func uploadMessages(messages []Message) []uploadMessage {
	out := make([]uploadMessage, 0, len(messages))
	for _, message := range messages {
		out = append(out, newUploadMessage(message))
	}
	return out
}

func newUploadMessage(message Message) uploadMessage {
	local := message.LocalMessage
	sourceKind := strings.TrimSpace(local.SourceKind)
	if sourceKind == "" {
		sourceKind = "email"
	}
	direction := strings.TrimSpace(local.Direction)
	if direction == "" {
		direction = "inbound"
	}
	sourceOccurredAt := strings.TrimSpace(local.SourceOccurredAt)
	if sourceOccurredAt == "" {
		switch {
		case local.ReceivedAt != nil:
			sourceOccurredAt = local.ReceivedAt.UTC().Format(time.RFC3339Nano)
		case local.SentAt != nil:
			sourceOccurredAt = local.SentAt.UTC().Format(time.RFC3339Nano)
		}
	}

	return uploadMessage{
		ClientMessageID:    firstNonEmptyNoTrim(message.ClientMessageID, local.ClientMessageID, generatedClientMessageID(local)),
		SourceSystem:       local.SourceSystem,
		SourceAccount:      local.SourceAccount,
		SourceMailbox:      local.SourceMailbox,
		SourceMessageID:    firstNonEmptyNoTrim(message.SourceMessageID, local.SourceMessageID),
		SourceThreadID:     local.SourceThreadID,
		SourceChatID:       local.SourceChatID,
		SourceKind:         sourceKind,
		Direction:          direction,
		SourceTimezone:     local.SourceTimezone,
		SourceOccurredAt:   sourceOccurredAt,
		SourceTimestamp:    local.SourceTimestamp,
		Subject:            local.Subject,
		From:               local.From,
		To:                 local.To,
		CC:                 local.CC,
		BCC:                local.BCC,
		BodyText:           local.BodyText,
		BodyHTML:           local.BodyHTML,
		RawHeaders:         local.RawHeaders,
		ParticipantHandles: local.ParticipantHandles,
	}
}

func itemResults(results []api.UploadResult, messages []Message) []ItemResult {
	sourceByClientID := make(map[string]string, len(messages))
	for _, message := range messages {
		sourceByClientID[message.ClientMessageID] = message.SourceMessageID
	}
	out := make([]ItemResult, 0, len(results))
	for _, result := range results {
		out = append(out, ItemResult{
			ClientMessageID: result.ClientMessageID,
			SourceMessageID: sourceByClientID[result.ClientMessageID],
			Status:          result.Status,
			Diagnostics:     uploadDiagnostics(result),
		})
	}
	return out
}

func uploadDiagnostics(result api.UploadResult) string {
	if len(result.Errors) == 0 {
		return ""
	}
	parts := make([]string, 0, len(result.Errors))
	for _, item := range result.Errors {
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("%s %s %s", item.Field, item.Code, item.Message)))
	}
	return strings.Join(parts, "; ")
}

func firstNonEmptyNoTrim(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func generatedClientMessageID(message localmail.Message) string {
	parts := []string{
		strings.TrimSpace(message.SourceSystem),
		strings.TrimSpace(message.SourceAccount),
		strings.TrimSpace(message.SourceMessageID),
	}
	return strings.Join(nonEmpty(parts...), ":")
}
