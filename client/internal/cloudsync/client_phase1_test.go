package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

func TestRunChunksMessagesAtDefaultBatchSize(t *testing.T) {
	transport := &recordingTransport{}
	client := NewClient(Config{Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:  "https://crm.example.test",
		DeviceToken: "device-token",
		Messages:    testCloudSyncMessages(205),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := batchSizes(result.Requests)
	want := []int{100, 100, 5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(batchSizes(transport.requests), want) {
		t.Fatalf("transport batch sizes = %#v, want %#v", batchSizes(transport.requests), want)
	}
}

func TestRunUsesLowerConfiguredBatchSize(t *testing.T) {
	transport := &recordingTransport{}
	client := NewClient(Config{BatchSize: 37, Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:  "https://crm.example.test",
		DeviceToken: "device-token",
		Messages:    testCloudSyncMessages(90),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := batchSizes(result.Requests)
	want := []int{37, 37, 16}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want %#v", got, want)
	}
}

func TestRunFallsBackToDefaultBatchSizeForZeroOrNegativeConfig(t *testing.T) {
	for _, configured := range []int{0, -10} {
		t.Run("configured", func(t *testing.T) {
			client := NewClient(Config{BatchSize: configured, Transport: &recordingTransport{}})

			result, err := client.Run(context.Background(), RunRequest{
				APIBaseURL:  "https://crm.example.test",
				DeviceToken: "device-token",
				Messages:    testCloudSyncMessages(101),
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			got := batchSizes(result.Requests)
			want := []int{100, 1}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("batch sizes = %#v, want fallback %#v", got, want)
			}
		})
	}
}

func TestRunClampsConfiguredBatchSizeAboveHardMax(t *testing.T) {
	client := NewClient(Config{BatchSize: 250, Transport: &recordingTransport{}})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:  "https://crm.example.test",
		DeviceToken: "device-token",
		Messages:    testCloudSyncMessages(205),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := batchSizes(result.Requests)
	want := []int{100, 100, 5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want clamped %#v", got, want)
	}
}

func TestRunSendsCoordinatorRequestShape(t *testing.T) {
	transport := &recordingTransport{}
	sourceStream := watermark.SourceStream{
		SourceSystem:   "apple_mail",
		SourceAccount:  "work@example.test",
		SourceStreamID: "mailbox:inbox",
	}
	client := NewClient(Config{Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:   "https://crm.example.test",
		DeviceToken:  "device-token",
		SourceStream: sourceStream,
		Messages:     testCloudSyncMessages(1),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if len(result.Requests) != 1 {
		t.Fatalf("request count = %d, want 1", len(result.Requests))
	}
	req := result.Requests[0]
	if req.APIBaseURL != "https://crm.example.test" {
		t.Fatalf("APIBaseURL = %q, want configured run URL", req.APIBaseURL)
	}
	if req.AuthorizationBearer != "device-token" {
		t.Fatalf("AuthorizationBearer = %q, want device token", req.AuthorizationBearer)
	}
	if req.SourceStream != sourceStream {
		t.Fatalf("SourceStream = %#v, want %#v", req.SourceStream, sourceStream)
	}
	if len(req.Messages) != 1 || req.Messages[0].ClientMessageID != "client-001" {
		t.Fatalf("Messages = %#v, want one normalized message", req.Messages)
	}
	if req.PayloadFingerprint == "" {
		t.Fatal("PayloadFingerprint = empty, want stable payload identity")
	}
}

func TestRunMissingTokenShortCircuitsBeforeTransport(t *testing.T) {
	transport := &recordingTransport{}
	initialCursor := watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values:       map[string]string{"cursor": "cursor-000"},
	}
	client := NewClient(Config{Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:    "https://crm.example.test",
		InitialCursor: initialCursor,
		Messages:      testCloudSyncMessages(1),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(transport.requests) != 0 || len(result.Requests) != 0 {
		t.Fatalf("requests = result:%d transport:%d, want no upload", len(result.Requests), len(transport.requests))
	}
	if result.ConnectionState != ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want not_paired", result.ConnectionState)
	}
	if !reflect.DeepEqual(result.Watermark, initialCursor) {
		t.Fatalf("Watermark = %#v, want unchanged %#v", result.Watermark, initialCursor)
	}
}

func TestHTTPTransportPostsCanonicalBatchRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/communications:batch" {
			t.Fatalf("path = %s, want /api/communications:batch", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer transport-token" {
			t.Fatalf("Authorization = %q, want bearer token", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		rawMessages, ok := body["messages"].([]any)
		if !ok || len(rawMessages) != 1 {
			t.Fatalf("messages = %#v, want one message", body["messages"])
		}
		message := rawMessages[0].(map[string]any)
		if got := message["client_message_id"]; got != "client-001" {
			t.Fatalf("client_message_id = %#v, want client-001", got)
		}
		if got := message["source_kind"]; got != "email" {
			t.Fatalf("source_kind = %#v, want email", got)
		}
		if got := message["direction"]; got != "inbound" {
			t.Fatalf("direction = %#v, want inbound", got)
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
			if _, ok := message[forbidden]; ok {
				t.Fatalf("message includes server-controlled field %q: %#v", forbidden, message)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{
			"client_message_id": "client-001",
			"status":            "created",
		}}})
	}))
	defer server.Close()

	transport := HTTPTransport{BaseURL: server.URL, TokenProvider: staticTokenProvider("transport-token"), HTTPClient: server.Client()}
	resp, err := transport.UploadBatch(context.Background(), UploadBatchRequest{
		SourceStream: watermark.SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"},
		Messages:     testCloudSyncMessages(1),
	})
	if err != nil {
		t.Fatalf("UploadBatch() error = %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want 200", resp.StatusCode)
	}
	if len(resp.Results) != 1 || resp.Results[0].Status != api.UploadStatusCreated {
		t.Fatalf("Results = %#v, want created result", resp.Results)
	}
}

func TestHTTPTransportMissingTokenStopsBeforeRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	transport := HTTPTransport{BaseURL: server.URL, TokenProvider: staticTokenProvider(""), HTTPClient: server.Client()}
	_, err := transport.UploadBatch(context.Background(), UploadBatchRequest{Messages: testCloudSyncMessages(1)})
	if err == nil {
		t.Fatal("UploadBatch() error = nil, want missing-token error")
	}
	if requests != 0 {
		t.Fatalf("server received %d requests, want 0", requests)
	}
}

type recordingTransport struct {
	requests []UploadBatchRequest
	response UploadBatchResponse
	err      error
}

func (t *recordingTransport) UploadBatch(_ context.Context, req UploadBatchRequest) (UploadBatchResponse, error) {
	t.requests = append(t.requests, req)
	if t.err != nil {
		return UploadBatchResponse{}, t.err
	}
	if t.response.StatusCode == 0 {
		return UploadBatchResponse{StatusCode: http.StatusOK, Results: synthesizedCreatedResults(req.Messages)}, nil
	}
	return t.response, nil
}

type staticTokenProvider string

func (p staticTokenProvider) DeviceToken() (string, error) {
	if p == "" {
		return "", errors.New("missing token")
	}
	return string(p), nil
}

func testCloudSyncMessages(count int) []Message {
	messages := make([]Message, 0, count)
	for i := 1; i <= count; i++ {
		id := "00" + string(rune('0'+i))
		if i >= 10 {
			id = "0" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		}
		if i >= 100 {
			id = string(rune('0'+i/100)) + string(rune('0'+(i/10)%10)) + string(rune('0'+i%10))
		}
		clientID := "client-" + id
		sourceID := "source-" + id
		messages = append(messages, Message{
			LocalMessage: localmail.Message{
				ClientMessageID:  clientID,
				SourceSystem:     "apple_mail",
				SourceAccount:    "work@example.test",
				SourceMailbox:    "inbox",
				SourceMessageID:  sourceID,
				SourceKind:       "email",
				Direction:        "inbound",
				BodyText:         "body",
				SourceOccurredAt: "2026-01-01T00:00:00Z",
			},
			ClientMessageID: clientID,
			SourceMessageID: sourceID,
			ProposedCursor: watermark.CursorEnvelope{
				Version:      1,
				SourceSystem: "apple_mail",
				Values:       map[string]string{"cursor": "cursor-" + id},
			},
		})
	}
	return messages
}

func batchSizes(requests []UploadBatchRequest) []int {
	sizes := make([]int, 0, len(requests))
	for _, request := range requests {
		sizes = append(sizes, len(request.Messages))
	}
	return sizes
}
