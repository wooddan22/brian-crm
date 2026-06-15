package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/localmail"
)

type Client struct {
	BaseURL             string
	HTTPClient          *http.Client
	TokenStore          auth.TokenStore
	DeviceTokenProvider func() (string, error)
}

var ErrNotImplemented = errors.New("client api not implemented")

var (
	ErrDeviceUnauthorized = errors.New("device unauthorized or revoked")
	ErrCloudUnreachable   = errors.New("cloud unreachable")
)

type UploadStatus string

const (
	UploadStatusCreated   UploadStatus = "created"
	UploadStatusDuplicate UploadStatus = "duplicate"
	UploadStatusInvalid   UploadStatus = "invalid"
	UploadStatusError     UploadStatus = "error"
)

type UploadResult struct {
	ClientMessageID string            `json:"client_message_id,omitempty"`
	Status          UploadStatus      `json:"status"`
	CommunicationID string            `json:"communication_id,omitempty"`
	ConversationID  string            `json:"conversation_id,omitempty"`
	Errors          []ValidationError `json:"errors,omitempty"`
	Warnings        []Warning         `json:"warnings,omitempty"`
}

type ValidationError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type DeviceMetadata struct {
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version"`
}

type DeviceConnectionState string

const (
	DeviceConnectionStateConnected    DeviceConnectionState = "connected"
	DeviceConnectionStateUnauthorized DeviceConnectionState = "unauthorized"
	DeviceConnectionStateUnreachable  DeviceConnectionState = "unreachable"
)

type DeviceConnectionStatus struct {
	DeviceID   string                `json:"device_id"`
	UserID     string                `json:"user_id"`
	State      DeviceConnectionState `json:"state"`
	LastUsedAt *time.Time            `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time            `json:"revoked_at,omitempty"`
	CheckedAt  time.Time             `json:"checked_at"`
}

func (c Client) ExchangePairingCode(code string, metadata DeviceMetadata) (string, error) {
	httpClient := c.httpClient()

	body, err := json.Marshal(struct {
		Code string `json:"code"`
		DeviceMetadata
	}{
		Code:           code,
		DeviceMetadata: metadata,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/api/sync-devices/pairing-codes:exchange", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", unexpectedStatusError("exchange pairing code", resp)
	}

	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("exchange pairing code: decode response: %w", err)
	}
	result.Token = strings.TrimSpace(result.Token)
	if result.Token == "" {
		return "", errors.New("exchange pairing code: response missing device token")
	}
	if c.TokenStore == nil {
		return "", errors.New("exchange pairing code: device token store is required")
	}
	if err := c.TokenStore.SaveDeviceToken(result.Token); err != nil {
		return "", fmt.Errorf("exchange pairing code: save device token: %w", err)
	}
	return result.Token, nil
}

// CheckDeviceConnection verifies the saved API URL and device token against
// the cloud without uploading local messages.
func (c Client) CheckDeviceConnection(ctx context.Context) (DeviceConnectionStatus, error) {
	checkedAt := time.Now().UTC()
	token, err := c.deviceToken()
	if err != nil {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnauthorized, CheckedAt: checkedAt}, fmt.Errorf("device token: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/api/sync-devices/current", nil)
	if err != nil {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnreachable, CheckedAt: checkedAt}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnreachable, CheckedAt: checkedAt}, fmt.Errorf("%w: %v", ErrCloudUnreachable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnauthorized, CheckedAt: checkedAt}, ErrDeviceUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnreachable, CheckedAt: checkedAt}, fmt.Errorf("%w: %v", ErrCloudUnreachable, unexpectedStatusError("check device connection", resp))
	}

	var result struct {
		Device struct {
			ID         string     `json:"id"`
			UserID     string     `json:"user_id"`
			LastUsedAt *time.Time `json:"last_used_at,omitempty"`
			RevokedAt  *time.Time `json:"revoked_at,omitempty"`
		} `json:"device"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return DeviceConnectionStatus{State: DeviceConnectionStateUnreachable, CheckedAt: checkedAt}, fmt.Errorf("check device connection: decode response: %w", err)
	}

	status := DeviceConnectionStatus{
		DeviceID:   result.Device.ID,
		UserID:     result.Device.UserID,
		State:      DeviceConnectionStateConnected,
		LastUsedAt: result.Device.LastUsedAt,
		RevokedAt:  result.Device.RevokedAt,
		CheckedAt:  checkedAt,
	}
	if status.RevokedAt != nil {
		status.State = DeviceConnectionStateUnauthorized
		return status, ErrDeviceUnauthorized
	}
	return status, nil
}

// RevokeCurrentDevice asks the cloud to revoke the currently authenticated
// sync device.
func (c Client) RevokeCurrentDevice(ctx context.Context) error {
	token, err := c.deviceToken()
	if err != nil {
		return fmt.Errorf("device token: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, strings.TrimRight(c.BaseURL, "/")+"/api/sync-devices/current", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCloudUnreachable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrDeviceUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return unexpectedStatusError("revoke current device", resp)
	}
	return nil
}

func (c Client) UploadMessages(messages []localmail.Message) ([]UploadResult, error) {
	if len(messages) == 0 {
		return nil, nil
	}

	token, err := c.deviceToken()
	if err != nil {
		return nil, fmt.Errorf("device token: %w", err)
	}

	payload := uploadMessagesRequest{Messages: make([]uploadMessage, 0, len(messages))}
	for _, message := range messages {
		payload.Messages = append(payload.Messages, newUploadMessage(message))
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/api/communications:batch", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, unexpectedStatusError("upload messages", resp)
	}

	var result uploadMessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("upload messages: decode response: %w", err)
	}
	return result.Results, nil
}

type uploadMessagesRequest struct {
	Messages []uploadMessage `json:"messages"`
}

type uploadMessagesResponse struct {
	Results []UploadResult `json:"results"`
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

func newUploadMessage(message localmail.Message) uploadMessage {
	sourceKind := strings.TrimSpace(message.SourceKind)
	if sourceKind == "" {
		sourceKind = "email"
	}
	direction := strings.TrimSpace(message.Direction)
	if direction == "" {
		direction = "inbound"
	}
	sourceOccurredAt := strings.TrimSpace(message.SourceOccurredAt)
	if sourceOccurredAt == "" {
		switch {
		case message.ReceivedAt != nil:
			sourceOccurredAt = message.ReceivedAt.UTC().Format(time.RFC3339Nano)
		case message.SentAt != nil:
			sourceOccurredAt = message.SentAt.UTC().Format(time.RFC3339Nano)
		}
	}

	return uploadMessage{
		ClientMessageID:    clientMessageID(message),
		SourceSystem:       message.SourceSystem,
		SourceAccount:      message.SourceAccount,
		SourceMailbox:      message.SourceMailbox,
		SourceMessageID:    message.SourceMessageID,
		SourceThreadID:     message.SourceThreadID,
		SourceChatID:       message.SourceChatID,
		SourceKind:         sourceKind,
		Direction:          direction,
		SourceTimezone:     message.SourceTimezone,
		SourceOccurredAt:   sourceOccurredAt,
		SourceTimestamp:    message.SourceTimestamp,
		Subject:            message.Subject,
		From:               message.From,
		To:                 message.To,
		CC:                 message.CC,
		BCC:                message.BCC,
		BodyText:           message.BodyText,
		BodyHTML:           message.BodyHTML,
		RawHeaders:         message.RawHeaders,
		ParticipantHandles: message.ParticipantHandles,
	}
}

func clientMessageID(message localmail.Message) string {
	if id := strings.TrimSpace(message.ClientMessageID); id != "" {
		return id
	}
	parts := []string{
		strings.TrimSpace(message.SourceSystem),
		strings.TrimSpace(message.SourceAccount),
		strings.TrimSpace(message.SourceMessageID),
	}
	if parts[0] == "" && parts[1] == "" && parts[2] == "" {
		seed, _ := json.Marshal(message)
		sum := sha256.Sum256(seed)
		return "message:" + hex.EncodeToString(sum[:8])
	}
	return strings.Join(parts, ":")
}

func (c Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c Client) deviceToken() (string, error) {
	if c.DeviceTokenProvider != nil {
		token, err := c.DeviceTokenProvider()
		if err != nil {
			return "", err
		}
		token = strings.TrimSpace(token)
		if token == "" {
			return "", auth.ErrDeviceTokenNotFound
		}
		return token, nil
	}
	if c.TokenStore == nil {
		return "", errors.New("token store is required")
	}
	token, err := c.TokenStore.DeviceToken()
	if err != nil {
		return "", err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return token, nil
}

func unexpectedStatusError(operation string, resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Errorf("%s: unexpected status %d", operation, resp.StatusCode)
	}
	return fmt.Errorf("%s: unexpected status %d: %s", operation, resp.StatusCode, message)
}
