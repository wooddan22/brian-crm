package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/ingestion"
)

func TestCommunicationsBatchReturnsPerItemResults(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "token-owner"}}
	ingestionService := &fakeIngestionService{
		result: ingestion.BatchResult{Results: []ingestion.ItemResult{
			{
				ClientMessageID: "client-1",
				Status:          ingestion.ItemStatusCreated,
				CommunicationID: "communication-1",
				ConversationID:  "conversation-1",
			},
		}},
	}
	router := NewRouter(Dependencies{
		DeviceAuth:       NewDeviceBearerAuthenticator(deviceService),
		IngestionService: ingestionService,
	})

	body := `{"messages":[{"client_message_id":"client-1","source_system":"apple_mail"}]}`
	response := performWithHeader(router, http.MethodPost, "/api/communications:batch", body, "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusOK)
	assertJSONPath(t, response, "results.0.client_message_id", "client-1")
	assertJSONPath(t, response, "results.0.status", string(ingestion.ItemStatusCreated))
	assertJSONPath(t, response, "results.0.communication_id", "communication-1")
	assertJSONPath(t, response, "results.0.conversation_id", "conversation-1")
	if ingestionService.calls != 1 {
		t.Fatalf("IngestBatch calls = %d, want 1", ingestionService.calls)
	}
	if ingestionService.owner != "token-owner" {
		t.Fatalf("IngestBatch owner = %q, want token-owner", ingestionService.owner)
	}
	if got := len(ingestionService.input.Messages); got != 1 {
		t.Fatalf("IngestBatch messages length = %d, want 1", got)
	}
}

func TestEmailSpecificBatchRouteIsRemoved(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "token-owner"}}
	ingestionService := &fakeIngestionService{}
	router := NewRouter(Dependencies{
		DeviceAuth:       NewDeviceBearerAuthenticator(deviceService),
		IngestionService: ingestionService,
	})

	response := performWithHeader(router, http.MethodPost, "/api/email/messages:batch", `{"messages":[]}`, "Authorization", "Bearer device-token")

	if response.Code != http.StatusNotFound && response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 404 or 405; body=%s", response.Code, response.Body.String())
	}
	if ingestionService.calls != 0 {
		t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
	}
}

func TestCommunicationsBatchRequiresDeviceToken(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "token-owner"}}
	ingestionService := &fakeIngestionService{}
	router := NewRouter(Dependencies{
		DeviceAuth:       NewDeviceBearerAuthenticator(deviceService),
		IngestionService: ingestionService,
	})

	missing := perform(router, http.MethodPost, "/api/communications:batch", `{"messages":[]}`)
	assertStatus(t, missing, http.StatusUnauthorized)

	invalid := performWithHeader(router, http.MethodPost, "/api/communications:batch", `{"messages":[]}`, "Authorization", "Bearer ")
	assertStatus(t, invalid, http.StatusUnauthorized)

	if ingestionService.calls != 0 {
		t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
	}
}

func TestCommunicationsBatchRejectsInvalidJSON(t *testing.T) {
	router, ingestionService := newAuthenticatedCommunicationsRouter()

	response := performWithHeader(router, http.MethodPost, "/api/communications:batch", `{`, "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusBadRequest)
	if ingestionService.calls != 0 {
		t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
	}
}

func TestCommunicationsBatchRejectsMalformedEnvelope(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing messages", body: `{}`},
		{name: "non-array messages", body: `{"messages":{}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, ingestionService := newAuthenticatedCommunicationsRouter()

			response := performWithHeader(router, http.MethodPost, "/api/communications:batch", tt.body, "Authorization", "Bearer device-token")

			assertStatus(t, response, http.StatusBadRequest)
			if ingestionService.calls != 0 {
				t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
			}
		})
	}
}

func TestCommunicationsBatchRejectsTooManyMessages(t *testing.T) {
	router, ingestionService := newAuthenticatedCommunicationsRouter()
	body := `{"messages":[` + strings.TrimRight(strings.Repeat(`{},`, 101), ",") + `]}`

	response := performWithHeader(router, http.MethodPost, "/api/communications:batch", body, "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusBadRequest)
	if ingestionService.calls != 0 {
		t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
	}
}

func TestCommunicationsBatchRejectsBodyOverLimit(t *testing.T) {
	router, ingestionService := newAuthenticatedCommunicationsRouter()
	body := `{"messages":[{"body_text":"` + strings.Repeat("x", 10*1024*1024) + `"}]}`

	response := performWithHeader(router, http.MethodPost, "/api/communications:batch", body, "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusRequestEntityTooLarge)
	if ingestionService.calls != 0 {
		t.Fatalf("IngestBatch calls = %d, want 0", ingestionService.calls)
	}
}

func newAuthenticatedCommunicationsRouter() (http.Handler, *fakeIngestionService) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "token-owner"}}
	ingestionService := &fakeIngestionService{}
	router := NewRouter(Dependencies{
		DeviceAuth:       NewDeviceBearerAuthenticator(deviceService),
		IngestionService: ingestionService,
	})
	return router, ingestionService
}

type fakeIngestionService struct {
	result ingestion.BatchResult
	err    error

	calls int
	owner domain.ID
	input ingestion.BatchInput
}

func (f *fakeIngestionService) IngestBatch(_ context.Context, owner domain.ID, input ingestion.BatchInput) (ingestion.BatchResult, error) {
	f.calls++
	f.owner = owner
	f.input = input
	if f.err != nil {
		return ingestion.BatchResult{}, f.err
	}
	if f.result.Results != nil {
		return f.result, nil
	}
	return ingestion.BatchResult{Results: []ingestion.ItemResult{}}, nil
}
