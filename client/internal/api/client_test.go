package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/localmail"
)

type fakeTokenStore struct {
	token string
	err   error
}

func (s *fakeTokenStore) SaveDeviceToken(token string) error {
	if s.err != nil {
		return s.err
	}
	s.token = token
	return nil
}

func (s *fakeTokenStore) DeviceToken() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *fakeTokenStore) DeleteDeviceToken() error {
	s.token = ""
	return nil
}

func TestExchangePairingCodeSendsCodeAndMetadataAndStoresToken(t *testing.T) {
	store := &fakeTokenStore{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/sync-devices/pairing-codes:exchange" {
			t.Fatalf("got %s %s", r.Method, r.URL.Path)
		}

		var got struct {
			Code       string `json:"code"`
			Name       string `json:"name"`
			Hostname   string `json:"hostname"`
			Platform   string `json:"platform"`
			AppVersion string `json:"app_version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if got.Code != "PAIR-123" || got.Name != "MacBook Pro" || got.Hostname != "mac.local" || got.Platform != "darwin" || got.AppVersion != "1.2.3" {
			t.Fatalf("unexpected pairing request: %+v", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "raw-device-token"})
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	token, err := client.ExchangePairingCode("PAIR-123", DeviceMetadata{
		Name:       "MacBook Pro",
		Hostname:   "mac.local",
		Platform:   "darwin",
		AppVersion: "1.2.3",
	})
	if err != nil {
		t.Fatalf("exchange pairing code: %v", err)
	}
	if token != "raw-device-token" {
		t.Fatalf("got token %q, want raw-device-token", token)
	}
	if store.token != "raw-device-token" {
		t.Fatalf("stored token %q, want raw-device-token", store.token)
	}
}

func TestCheckDeviceConnectionParsesCurrentDeviceStatus(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	lastUsedAt := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/sync-devices/current" {
			t.Fatalf("got %s %s, want GET /api/sync-devices/current", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer stored-device-token" {
			t.Fatalf("Authorization = %q, want bearer device token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"device": map[string]any{
			"id":           "device-1",
			"user_id":      "user-1",
			"last_used_at": lastUsedAt.Format(time.RFC3339Nano),
		}})
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	status, err := client.CheckDeviceConnection(context.Background())
	if err != nil {
		t.Fatalf("CheckDeviceConnection() error = %v", err)
	}
	if status.DeviceID != "device-1" || status.UserID != "user-1" || status.State != DeviceConnectionStateConnected {
		t.Fatalf("status = %#v, want connected device/user", status)
	}
	if status.LastUsedAt == nil || !status.LastUsedAt.Equal(lastUsedAt) {
		t.Fatalf("LastUsedAt = %v, want %v", status.LastUsedAt, lastUsedAt)
	}
	if status.CheckedAt.IsZero() {
		t.Fatal("CheckedAt is zero")
	}
}

func TestCheckDeviceConnectionMapsUnauthorizedStatus(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "revoked", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	status, err := client.CheckDeviceConnection(context.Background())
	if !errors.Is(err, ErrDeviceUnauthorized) {
		t.Fatalf("CheckDeviceConnection() error = %v, want %v", err, ErrDeviceUnauthorized)
	}
	if status.State != DeviceConnectionStateUnauthorized {
		t.Fatalf("State = %q, want %q", status.State, DeviceConnectionStateUnauthorized)
	}
	if status.CheckedAt.IsZero() {
		t.Fatal("CheckedAt is zero")
	}
}

func TestCheckDeviceConnectionMapsUnreachableCloud(t *testing.T) {
	client := Client{
		BaseURL:    "http://127.0.0.1:1",
		HTTPClient: &http.Client{Timeout: time.Millisecond},
		TokenStore: &fakeTokenStore{token: "stored-device-token"},
	}

	status, err := client.CheckDeviceConnection(context.Background())
	if !errors.Is(err, ErrCloudUnreachable) {
		t.Fatalf("CheckDeviceConnection() error = %v, want %v", err, ErrCloudUnreachable)
	}
	if status.State != DeviceConnectionStateUnreachable {
		t.Fatalf("State = %q, want %q", status.State, DeviceConnectionStateUnreachable)
	}
}

func TestCurrentDeviceAPIsDoNotUploadMessages(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	checkCalls := 0
	revokeCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/communications:batch" {
			t.Fatalf("current device API must not upload messages")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer stored-device-token" {
			t.Fatalf("Authorization = %q, want bearer device token", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/sync-devices/current":
			checkCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"device":{"id":"device-1","user_id":"user-1"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/sync-devices/current":
			revokeCalls++
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	if _, err := client.CheckDeviceConnection(context.Background()); err != nil {
		t.Fatalf("CheckDeviceConnection() error = %v", err)
	}
	if err := client.RevokeCurrentDevice(context.Background()); err != nil {
		t.Fatalf("RevokeCurrentDevice() error = %v", err)
	}
	if checkCalls != 1 || revokeCalls != 1 {
		t.Fatalf("checkCalls=%d revokeCalls=%d, want 1 each", checkCalls, revokeCalls)
	}
}

func TestUploadMessagesSendsBearerToken(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer stored-device-token" {
			t.Fatalf("Authorization header = %q, want bearer token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{
			"client_message_id": "apple_mail:rep@example.com:message-1",
			"status":            "created",
		}}})
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	if _, err := client.UploadMessages([]localmail.Message{testMessage()}); err != nil {
		t.Fatalf("upload messages: %v", err)
	}
}

func TestUploadMessagesPostsCanonicalContractPayload(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/communications:batch" {
			t.Fatalf("path = %s, want /api/communications:batch", r.URL.Path)
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode upload body: %v", err)
		}
		rawMessages, ok := body["messages"].([]any)
		if !ok || len(rawMessages) != 1 {
			t.Fatalf("messages = %#v, want one message", body["messages"])
		}
		message, ok := rawMessages[0].(map[string]any)
		if !ok {
			t.Fatalf("message = %#v, want object", rawMessages[0])
		}
		if got := message["client_message_id"]; got != "apple_mail:rep@example.com:message-1" {
			t.Fatalf("client_message_id = %#v, want deterministic source identity", got)
		}
		if got := message["source_kind"]; got != "email" {
			t.Fatalf("source_kind = %#v, want email", got)
		}
		if got := message["direction"]; got != "inbound" {
			t.Fatalf("direction = %#v, want inbound", got)
		}

		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("re-marshal upload body: %v", err)
		}
		for _, forbidden := range []string{
			"user_id",
			"organization_id",
			"deal_id",
			"conversation_id",
			"processing_status",
			"ai_summary",
			"classification",
		} {
			if strings.Contains(string(encoded), forbidden) {
				t.Fatalf("upload body must not include %s: %s", forbidden, encoded)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{
			"client_message_id": "apple_mail:rep@example.com:message-1",
			"status":            "created",
			"communication_id":  "communication-1",
			"conversation_id":   "conversation-1",
		}}})
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	if _, err := client.UploadMessages([]localmail.Message{testMessage()}); err != nil {
		t.Fatalf("upload messages: %v", err)
	}
}

func TestUploadMessagesUsesProvidedClientMessageID(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode upload body: %v", err)
		}
		if got := body.Messages[0]["client_message_id"]; got != "scanner-client-id" {
			t.Fatalf("client_message_id = %#v, want scanner supplied value", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{
			"client_message_id": "scanner-client-id",
			"status":            "created",
		}}})
	}))
	defer server.Close()

	message := testMessage()
	message.ClientMessageID = "scanner-client-id"
	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	if _, err := client.UploadMessages([]localmail.Message{message}); err != nil {
		t.Fatalf("upload messages: %v", err)
	}
}

func TestUploadMessagesParsesPerItemResults(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{
			{
				"client_message_id": "client-created",
				"status":            "created",
				"communication_id":  "communication-created",
				"conversation_id":   "conversation-created",
			},
			{
				"client_message_id": "client-duplicate",
				"status":            "duplicate",
				"communication_id":  "communication-existing",
				"conversation_id":   "conversation-existing",
			},
			{
				"client_message_id": "client-invalid",
				"status":            "invalid",
				"errors": []map[string]any{{
					"field":   "source_message_id",
					"code":    "required",
					"message": "source_message_id is required",
				}},
			},
			{
				"client_message_id": "client-error",
				"status":            "error",
				"errors": []map[string]any{{
					"field":   "",
					"code":    "persistence_error",
					"message": "message could not be persisted",
				}},
			},
		}})
	}))
	defer server.Close()

	messages := []localmail.Message{
		messageWithClientID("client-created", "source-1"),
		messageWithClientID("client-duplicate", "source-2"),
		messageWithClientID("client-invalid", "source-3"),
		messageWithClientID("client-error", "source-4"),
	}
	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	results, err := client.UploadMessages(messages)
	if err != nil {
		t.Fatalf("upload messages: %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("got %d results, want 4", len(results))
	}
	if results[0].Status != UploadStatusCreated || results[0].CommunicationID != "communication-created" || results[0].ConversationID != "conversation-created" {
		t.Fatalf("created result = %#v", results[0])
	}
	if results[1].Status != UploadStatusDuplicate || results[1].CommunicationID != "communication-existing" || results[1].ConversationID != "conversation-existing" {
		t.Fatalf("duplicate result = %#v", results[1])
	}
	if results[2].Status != UploadStatusInvalid || len(results[2].Errors) != 1 || results[2].Errors[0].Field != "source_message_id" {
		t.Fatalf("invalid result = %#v", results[2])
	}
	if results[3].Status != UploadStatusError || len(results[3].Errors) != 1 || results[3].Errors[0].Code != "persistence_error" {
		t.Fatalf("error result = %#v", results[3])
	}
}

func TestUploadMessagesReturnsClearNon2xxError(t *testing.T) {
	store := &fakeTokenStore{token: "stored-device-token"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "device revoked", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: store}
	_, err := client.UploadMessages([]localmail.Message{testMessage()})
	if err == nil {
		t.Fatal("expected upload error")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "device revoked") {
		t.Fatalf("error %q does not include status and response body", err)
	}
}

func TestUploadMessagesMissingTokenFailsBeforeRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, HTTPClient: server.Client(), TokenStore: &fakeTokenStore{}}
	_, err := client.UploadMessages([]localmail.Message{testMessage()})
	if err == nil {
		t.Fatal("expected missing token error")
	}
	if !strings.Contains(err.Error(), "device token") {
		t.Fatalf("error %q does not mention device token", err)
	}
	if requests != 0 {
		t.Fatalf("server received %d requests, want 0", requests)
	}
}

func testMessage() localmail.Message {
	return localmail.Message{
		SourceSystem:    "apple_mail",
		SourceAccount:   "rep@example.com",
		SourceMailbox:   "INBOX",
		SourceMessageID: "message-1",
		SourceKind:      "email",
		Direction:       "inbound",
		Subject:         "Hello",
		From:            localmail.Address{Email: "from@example.com"},
		To:              []localmail.Address{{Email: "to@example.com"}},
		BodyText:        "body",
	}
}

func messageWithClientID(clientID string, sourceMessageID string) localmail.Message {
	message := testMessage()
	message.ClientMessageID = clientID
	message.SourceMessageID = sourceMessageID
	return message
}
