package acceptance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

const pendingCloudSyncClient = "pending: Cloud Sync Client not yet implemented"

var errCloudSyncClientAcceptanceNotImplemented = cloudsync.ErrNotImplemented

func TestCloudSyncAC1AuthenticatedUpload(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL: "https://crm.example.test",
		Token:  "raw-device-token",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
		},
		Responses: []cloudSyncBatchResponse{successResponse(createdResult("client-001", "source-001"))},
	})

	if len(outcome.Requests) != 1 {
		t.Fatalf("request count = %d, want 1", len(outcome.Requests))
	}
	req := outcome.Requests[0]
	if req.Method != "POST" {
		t.Fatalf("method = %q, want POST", req.Method)
	}
	if req.Path != "/api/communications:batch" {
		t.Fatalf("path = %q, want /api/communications:batch", req.Path)
	}
	if req.Authorization != "Bearer raw-device-token" {
		t.Fatalf("Authorization = %q, want bearer device token", req.Authorization)
	}
}

func TestCloudSyncAC2MissingTokenStopsBeforeRequest(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "",
		InitialWatermark: "cursor-000",
		Messages:         []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
	})

	if len(outcome.Requests) != 0 {
		t.Fatalf("request count = %d, want no HTTP request", len(outcome.Requests))
	}
	if outcome.ConnectionState != "unauthorized" && outcome.ConnectionState != "not_paired" {
		t.Fatalf("connection state = %q, want unauthorized or not_paired", outcome.ConnectionState)
	}
	if outcome.Watermark != "cursor-000" {
		t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
	}
}

func TestCloudSyncAC3BatchSizeLimit(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:    "https://crm.example.test",
		Token:     "raw-device-token",
		Messages:  fixtureCloudSyncMessages(205),
		Responses: repeatSuccessResponses(3),
	})

	got := requestBatchSizes(outcome.Requests)
	want := []int{100, 100, 5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want %#v", got, want)
	}
	assertNoRequestExceeds(t, outcome.Requests, 100)
}

func TestCloudSyncAC4ConfigurableLowerBatchSize(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:    "https://crm.example.test",
		Token:     "raw-device-token",
		BatchSize: 37,
		Messages:  fixtureCloudSyncMessages(90),
		Responses: repeatSuccessResponses(3),
	})

	got := requestBatchSizes(outcome.Requests)
	want := []int{37, 37, 16}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want configured lower chunking %#v", got, want)
	}
	assertNoRequestExceeds(t, outcome.Requests, 100)
}

func TestCloudSyncAC5RetryRetryableBatchFailure(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	for _, tt := range []struct {
		name     string
		response cloudSyncBatchResponse
	}{
		{name: "transport error", response: transportErrorResponse("connection reset by peer")},
		{name: "timeout", response: timeoutResponse()},
		{name: "408", response: statusResponse(408)},
		{name: "429", response: statusResponse(429)},
		{name: "500", response: statusResponse(500)},
		{name: "503", response: statusResponse(503)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			outcome := mustRunCloudSync(t, cloudSyncScenario{
				APIURL:   "https://crm.example.test",
				Token:    "raw-device-token",
				Messages: []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
				Responses: []cloudSyncBatchResponse{
					tt.response,
					successResponse(createdResult("client-001", "source-001")),
				},
			})

			if len(outcome.Requests) != 2 {
				t.Fatalf("request count = %d, want retry after retryable failure", len(outcome.Requests))
			}
			if outcome.Requests[0].PayloadFingerprint != outcome.Requests[1].PayloadFingerprint {
				t.Fatalf("retry changed payload fingerprint: %#v", outcome.Requests)
			}
			if outcome.Progress.RetriedBatches != 1 {
				t.Fatalf("retried batches = %d, want 1", outcome.Progress.RetriedBatches)
			}
			if len(outcome.Backoffs) != 1 || outcome.Backoffs[0] <= 0 {
				t.Fatalf("backoffs = %#v, want one positive retry delay", outcome.Backoffs)
			}
		})
	}
}

func TestCloudSyncAC6RetryBudgetExhausted(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages:         []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
		Responses: []cloudSyncBatchResponse{
			statusResponse(503),
			statusResponse(503),
			statusResponse(503),
		},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if err == nil {
		t.Fatalf("RunSync() error = nil, want retry budget exhaustion")
	}
	if len(outcome.Requests) != 3 {
		t.Fatalf("request count = %d, want 3 total attempts", len(outcome.Requests))
	}
	if outcome.Watermark != "cursor-000" {
		t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
	}
	if outcome.Progress.RetriedBatches != 2 || outcome.Progress.LastError == "" {
		t.Fatalf("progress = %#v, want retry count and sanitized last error", outcome.Progress)
	}
	assertNoCloudSyncForbiddenDiagnostics(t, outcome.Progress.LastError)
}

func TestCloudSyncAC7NonRetryableRequestFailure(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	for _, status := range []int{400, 401, 403, 413} {
		t.Run(fmt.Sprintf("status-%d", status), func(t *testing.T) {
			outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
				APIURL:           "https://crm.example.test",
				Token:            "raw-device-token",
				InitialWatermark: "cursor-000",
				Messages:         []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
				Responses:        []cloudSyncBatchResponse{statusResponse(status)},
			})
			if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
				expectCloudSyncGoodRed(t, err)
			}
			if len(outcome.Requests) != 1 {
				t.Fatalf("request count = %d, want no retry", len(outcome.Requests))
			}
			if outcome.Watermark != "cursor-000" {
				t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
			}
		})
	}
}

func TestCloudSyncAC8UnauthorizedUpload(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages:         []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
		Responses:        []cloudSyncBatchResponse{statusResponse(401), successResponse(createdResult("client-001", "source-001"))},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if len(outcome.Requests) != 1 {
		t.Fatalf("request count = %d, want retries stopped immediately", len(outcome.Requests))
	}
	if outcome.ConnectionState != "unauthorized" {
		t.Fatalf("connection state = %q, want unauthorized", outcome.ConnectionState)
	}
	if !outcome.RequiresUserAction {
		t.Fatalf("RequiresUserAction = false, want true after 401/403")
	}
	if outcome.Watermark != "cursor-000" {
		t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
	}
}

func TestCloudSyncAC9DuplicateReplayIsSafe(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(
				duplicateResult("client-001", "source-001"),
				duplicateResult("client-002", "source-002"),
			),
		},
	})

	if outcome.Watermark != "cursor-002" {
		t.Fatalf("watermark = %q, want duplicate replay to advance to cursor-002", outcome.Watermark)
	}
	if outcome.Progress.Duplicate != 2 {
		t.Fatalf("duplicate count = %d, want 2", outcome.Progress.Duplicate)
	}
}

func TestCloudSyncAC10PartialSuccessWithSafeItems(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
			fixtureCloudSyncMessage("client-003", "source-003", "cursor-003"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(
				createdResult("client-001", "source-001"),
				duplicateResult("client-002", "source-002"),
				invalidResult("client-003", "source-003", "body_text too large"),
			),
		},
	})

	if outcome.Watermark != "cursor-003" {
		t.Fatalf("watermark = %q, want safe mixed result to advance to cursor-003", outcome.Watermark)
	}
	if outcome.Progress.Created != 1 || outcome.Progress.Duplicate != 1 || outcome.Progress.Invalid != 1 || outcome.Progress.Quarantined != 1 {
		t.Fatalf("progress counts = %#v, want created/duplicate/invalid/quarantined all counted", outcome.Progress)
	}
}

func TestCloudSyncAC11PartialSuccessWithUnsafeItem(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	for _, unsafe := range []cloudSyncItemResult{
		errorResult("client-002", "source-002"),
		{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: "mystery"},
	} {
		t.Run(unsafe.Status, func(t *testing.T) {
			outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
				APIURL:           "https://crm.example.test",
				Token:            "raw-device-token",
				InitialWatermark: "cursor-000",
				Messages: []cloudSyncMessage{
					fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
					fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
				},
				Responses: []cloudSyncBatchResponse{successResponse(createdResult("client-001", "source-001"), unsafe)},
			})
			if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
				expectCloudSyncGoodRed(t, err)
			}
			if outcome.Watermark != "cursor-000" {
				t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
			}
			if outcome.Progress.Error == 0 || outcome.Progress.LastError == "" {
				t.Fatalf("progress = %#v, want unsafe outcome reported", outcome.Progress)
			}
		})
	}
}

func TestCloudSyncAC12InvalidItemQuarantine(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(
				createdResult("client-001", "source-001"),
				invalidResult("client-002", "source-002", "raw header contains /Users/daniel/private/Mail"),
			),
		},
	})

	if outcome.Watermark != "cursor-002" {
		t.Fatalf("watermark = %q, want invalid item skipped after quarantine", outcome.Watermark)
	}
	if len(outcome.Quarantines) != 1 {
		t.Fatalf("quarantine count = %d, want 1", len(outcome.Quarantines))
	}
	assertNoCloudSyncForbiddenDiagnostics(t, outcome.Quarantines[0].Diagnostics)
}

func TestCloudSyncAC13InvalidItemWithoutQuarantine(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		QuarantineFails:  true,
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(invalidResult("client-001", "source-001", "body_text too large")),
		},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if outcome.Watermark != "cursor-000" {
		t.Fatalf("watermark = %q, want unchanged cursor-000 when quarantine fails", outcome.Watermark)
	}
	if outcome.Progress.Quarantined != 0 {
		t.Fatalf("quarantined count = %d, want 0", outcome.Progress.Quarantined)
	}
}

func TestCloudSyncAC14MalformedSuccessResponse(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	tests := []struct {
		name     string
		response cloudSyncBatchResponse
	}{
		{name: "malformed JSON", response: malformedSuccessResponse()},
		{name: "unknown status", response: successResponse(cloudSyncItemResult{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: "accepted"})},
		{name: "duplicate correlation", response: successResponse(createdResult("client-001", "source-001"), duplicateResult("client-001", "source-001"))},
		{name: "missing result", response: successResponse()},
		{name: "extra result", response: successResponse(createdResult("client-001", "source-001"), createdResult("client-extra", "source-extra"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
				APIURL:           "https://crm.example.test",
				Token:            "raw-device-token",
				InitialWatermark: "cursor-000",
				Messages:         []cloudSyncMessage{fixtureCloudSyncMessage("client-001", "source-001", "cursor-001")},
				Responses:        []cloudSyncBatchResponse{tt.response},
			})
			if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
				expectCloudSyncGoodRed(t, err)
			}
			if err == nil {
				t.Fatalf("RunSync() error = nil, want sanitized protocol error")
			}
			if outcome.Watermark != "cursor-000" {
				t.Fatalf("watermark = %q, want unchanged cursor-000", outcome.Watermark)
			}
			assertNoCloudSyncForbiddenDiagnostics(t, outcome.Progress.LastError)
		})
	}
}

func TestCloudSyncAC15PerBatchWatermarkAdvancement(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		BatchSize:        2,
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
			fixtureCloudSyncMessage("client-003", "source-003", "cursor-003"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(createdResult("client-001", "source-001"), createdResult("client-002", "source-002")),
			statusResponse(500),
			statusResponse(500),
			statusResponse(500),
		},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if err == nil {
		t.Fatalf("RunSync() error = nil, want later batch failure")
	}
	if outcome.Watermark != "cursor-002" {
		t.Fatalf("watermark = %q, want durable progress through first safe batch only", outcome.Watermark)
	}
}

func TestCloudSyncAC16ProgressReporting(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome := mustRunCloudSync(t, cloudSyncScenario{
		APIURL:       "https://crm.example.test",
		Token:        "raw-device-token",
		SourceStream: "apple_mail/work@example.test/mailbox:inbox",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
			fixtureCloudSyncMessage("client-003", "source-003", "cursor-003"),
		},
		Responses: []cloudSyncBatchResponse{
			transportErrorResponse("temporary timeout with Bearer raw-device-token"),
			successResponse(
				createdResult("client-001", "source-001"),
				duplicateResult("client-002", "source-002"),
				invalidResult("client-003", "source-003", "body_text contained private note"),
			),
		},
	})

	progress := outcome.Progress
	if progress.SourceStream != "apple_mail/work@example.test/mailbox:inbox" || progress.State == "" {
		t.Fatalf("progress identity/state = %#v, want source stream and current state", progress)
	}
	if progress.Attempted != 3 || progress.Created != 1 || progress.Duplicate != 1 || progress.Invalid != 1 || progress.Quarantined != 1 || progress.RetriedBatches != 1 {
		t.Fatalf("progress counts = %#v, want attempted/created/duplicate/invalid/quarantined/retried counts", progress)
	}
	assertNoCloudSyncForbiddenDiagnostics(t, progress.LastError)
}

func TestCloudSyncAC17BackoffBound(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	delays, err := newCloudSyncClientHarness(t).BackoffSchedule(3)
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if len(delays) != 2 {
		t.Fatalf("backoff count = %d, want two delays before attempts 2 and 3", len(delays))
	}
	if delays[0] < 800*time.Millisecond || delays[0] > 1500*time.Millisecond {
		t.Fatalf("first backoff = %v, want around 1s with jitter", delays[0])
	}
	if delays[1] <= delays[0] {
		t.Fatalf("backoffs = %#v, want exponential increase", delays)
	}
	for _, delay := range delays {
		if delay > 10*time.Second {
			t.Fatalf("backoff = %v, want capped around 10s", delay)
		}
	}
	if delays[0] == time.Second && delays[1] == 2*time.Second {
		t.Fatalf("backoffs = %#v, want jitter rather than exact deterministic powers", delays)
	}
}

func TestCloudSyncAC18DataIntegrityPrefersResendOverSkip(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token",
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			fixtureCloudSyncMessage("client-001", "source-001", "cursor-001"),
			fixtureCloudSyncMessage("client-002", "source-002", "cursor-002"),
		},
		Responses: []cloudSyncBatchResponse{
			successResponse(createdResult("client-001", "source-001"), errorResult("client-002", "source-002")),
		},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	if outcome.Watermark != "cursor-000" {
		t.Fatalf("watermark = %q, want unchanged so uncertain messages resend later", outcome.Watermark)
	}
	if !slices.Contains(outcome.PendingSourceMessageIDs, "source-001") || !slices.Contains(outcome.PendingSourceMessageIDs, "source-002") {
		t.Fatalf("pending resend IDs = %#v, want full attempted range retained", outcome.PendingSourceMessageIDs)
	}
}

func TestCloudSyncAC19DiagnosticRedaction(t *testing.T) {
	requireCloudSyncClientAcceptance(t)

	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), cloudSyncScenario{
		APIURL:           "https://crm.example.test",
		Token:            "raw-device-token-secret",
		InitialWatermark: "cursor-000",
		Messages: []cloudSyncMessage{
			{
				ClientMessageID: "client-001",
				SourceMessageID: "source-001",
				BodyText:        "private customer body",
				RawHeaders:      map[string]string{"Authorization": "Bearer raw-device-token-secret", "Message-ID": "<secret@example.test>"},
				LocalPath:       "/Users/daniel/private/Mail/message.emlx",
				ProposedCursor:  "cursor-001",
			},
		},
		Responses: []cloudSyncBatchResponse{
			malformedSuccessResponseWithBody("bad protocol near private customer body and PAIR-123456"),
		},
	})
	if err != nil && errors.Is(err, errCloudSyncClientAcceptanceNotImplemented) {
		expectCloudSyncGoodRed(t, err)
	}
	for _, surface := range append([]string{outcome.Progress.LastError}, outcome.Diagnostics...) {
		assertNoCloudSyncForbiddenDiagnostics(t, surface)
	}
}

type cloudSyncClientAcceptanceHarness interface {
	RunSync(context.Context, cloudSyncScenario) (cloudSyncOutcome, error)
	BackoffSchedule(totalAttempts int) ([]time.Duration, error)
}

type cloudSyncScenario struct {
	APIURL           string
	Token            string
	BatchSize        int
	SourceStream     string
	InitialWatermark string
	Messages         []cloudSyncMessage
	Responses        []cloudSyncBatchResponse
	QuarantineFails  bool
}

type cloudSyncMessage struct {
	ClientMessageID string
	SourceMessageID string
	BodyText        string
	RawHeaders      map[string]string
	LocalPath       string
	ProposedCursor  string
}

type cloudSyncBatchResponse struct {
	StatusCode int
	Results    []cloudSyncItemResult
	Body       string
	Err        error
	TimedOut   bool
}

type cloudSyncItemResult struct {
	ClientMessageID string
	SourceMessageID string
	Status          string
	Diagnostics     string
}

type cloudSyncOutcome struct {
	Requests                []cloudSyncUploadRequest
	Backoffs                []time.Duration
	Progress                cloudSyncProgress
	Watermark               string
	ConnectionState         string
	RequiresUserAction      bool
	Quarantines             []cloudSyncQuarantine
	PendingSourceMessageIDs []string
	Diagnostics             []string
}

type cloudSyncUploadRequest struct {
	Method             string
	Path               string
	Authorization      string
	Messages           []cloudSyncMessage
	PayloadFingerprint string
}

type cloudSyncProgress struct {
	SourceStream   string
	State          string
	Attempted      int
	Created        int
	Duplicate      int
	Invalid        int
	Quarantined    int
	Error          int
	RetriedBatches int
	LastError      string
}

type cloudSyncQuarantine struct {
	SourceMessageID string
	Diagnostics     string
}

type cloudSyncScaffoldHarness struct{}

func (cloudSyncScaffoldHarness) RunSync(ctx context.Context, scenario cloudSyncScenario) (cloudSyncOutcome, error) {
	result, err := cloudsync.NewClient(cloudsync.Config{}).Run(ctx, cloudSyncRunRequest(scenario))
	return cloudSyncOutcomeFromRunResult(result), err
}

func (cloudSyncScaffoldHarness) BackoffSchedule(totalAttempts int) ([]time.Duration, error) {
	return cloudsync.NewClient(cloudsync.Config{}).BackoffSchedule(totalAttempts)
}

func newCloudSyncClientHarness(t *testing.T) cloudSyncClientAcceptanceHarness {
	t.Helper()
	return cloudSyncScaffoldHarness{}
}

func cloudSyncRunRequest(scenario cloudSyncScenario) cloudsync.RunRequest {
	return cloudsync.RunRequest{
		APIBaseURL:      scenario.APIURL,
		DeviceToken:     scenario.Token,
		BatchSize:       scenario.BatchSize,
		SourceStream:    cloudSyncSourceStream(scenario.SourceStream),
		InitialCursor:   cloudSyncCursor(scenario.InitialWatermark),
		Messages:        cloudSyncMessagesForScaffold(scenario.Messages),
		ResponseScript:  cloudSyncResponsesForScaffold(scenario.Responses),
		QuarantineFails: scenario.QuarantineFails,
	}
}

func cloudSyncMessagesForScaffold(messages []cloudSyncMessage) []cloudsync.Message {
	items := make([]cloudsync.Message, 0, len(messages))
	for _, message := range messages {
		items = append(items, cloudsync.Message{
			LocalMessage: localmail.Message{
				ClientMessageID:  message.ClientMessageID,
				SourceSystem:     "apple_mail",
				SourceAccount:    "work@example.test",
				SourceMailbox:    "inbox",
				SourceMessageID:  message.SourceMessageID,
				SourceKind:       "email",
				Direction:        "inbound",
				BodyText:         message.BodyText,
				RawHeaders:       message.RawHeaders,
				SourceOccurredAt: "2026-01-01T00:00:00Z",
			},
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
			ProposedCursor:  cloudSyncCursor(message.ProposedCursor),
		})
	}
	return items
}

func cloudSyncResponsesForScaffold(responses []cloudSyncBatchResponse) []cloudsync.ScriptedBatchResponse {
	script := make([]cloudsync.ScriptedBatchResponse, 0, len(responses))
	for _, response := range responses {
		script = append(script, cloudsync.ScriptedBatchResponse{
			StatusCode: response.StatusCode,
			Results:    cloudSyncItemResultsForScaffold(response.Results),
			Body:       response.Body,
			Err:        response.Err,
			TimedOut:   response.TimedOut,
		})
	}
	return script
}

func cloudSyncItemResultsForScaffold(results []cloudSyncItemResult) []cloudsync.ItemResult {
	items := make([]cloudsync.ItemResult, 0, len(results))
	for _, result := range results {
		items = append(items, cloudsync.ItemResult{
			ClientMessageID: result.ClientMessageID,
			SourceMessageID: result.SourceMessageID,
			Status:          api.UploadStatus(result.Status),
			Diagnostics:     result.Diagnostics,
		})
	}
	return items
}

func cloudSyncOutcomeFromRunResult(result cloudsync.RunResult) cloudSyncOutcome {
	return cloudSyncOutcome{
		Requests:                cloudSyncRequestsFromRunResult(result.Requests),
		Backoffs:                result.Backoffs,
		Progress:                cloudSyncProgressFromRunResult(result.Progress),
		Watermark:               cloudSyncCursorString(result.Watermark),
		ConnectionState:         string(result.ConnectionState),
		RequiresUserAction:      result.RequiresUserAction,
		Quarantines:             cloudSyncQuarantinesFromRunResult(result.Quarantines),
		PendingSourceMessageIDs: result.PendingSourceMessageIDs,
		Diagnostics:             result.Diagnostics,
	}
}

func cloudSyncRequestsFromRunResult(requests []cloudsync.UploadBatchRequest) []cloudSyncUploadRequest {
	items := make([]cloudSyncUploadRequest, 0, len(requests))
	for _, request := range requests {
		items = append(items, cloudSyncUploadRequest{
			Method:             "POST",
			Path:               "/api/communications:batch",
			Authorization:      "Bearer " + request.AuthorizationBearer,
			Messages:           cloudSyncMessagesFromRunResult(request.Messages),
			PayloadFingerprint: request.PayloadFingerprint,
		})
	}
	return items
}

func cloudSyncMessagesFromRunResult(messages []cloudsync.Message) []cloudSyncMessage {
	items := make([]cloudSyncMessage, 0, len(messages))
	for _, message := range messages {
		items = append(items, cloudSyncMessage{
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
			BodyText:        message.LocalMessage.BodyText,
			RawHeaders:      message.LocalMessage.RawHeaders,
			ProposedCursor:  cloudSyncCursorString(message.ProposedCursor),
		})
	}
	return items
}

func cloudSyncProgressFromRunResult(progress cloudsync.Progress) cloudSyncProgress {
	return cloudSyncProgress{
		SourceStream:   progress.SourceStream,
		State:          string(progress.State),
		Attempted:      progress.Attempted,
		Created:        progress.Created,
		Duplicate:      progress.Duplicate,
		Invalid:        progress.Invalid,
		Quarantined:    progress.Quarantined,
		Error:          progress.Error,
		RetriedBatches: progress.RetriedBatches,
		LastError:      progress.LastError,
	}
}

func cloudSyncQuarantinesFromRunResult(quarantines []watermark.QuarantineRecord) []cloudSyncQuarantine {
	items := make([]cloudSyncQuarantine, 0, len(quarantines))
	for _, quarantine := range quarantines {
		items = append(items, cloudSyncQuarantine{
			SourceMessageID: quarantine.SourceMessageID,
			Diagnostics:     quarantine.Diagnostics,
		})
	}
	return items
}

func cloudSyncSourceStream(sourceStream string) watermark.SourceStream {
	if sourceStream == "" {
		sourceStream = "mailbox:inbox"
	}
	return watermark.SourceStream{
		SourceSystem:   "apple_mail",
		SourceAccount:  "work@example.test",
		SourceStreamID: sourceStream,
	}
}

func cloudSyncCursor(value string) watermark.CursorEnvelope {
	if value == "" {
		return watermark.CursorEnvelope{}
	}
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values:       map[string]string{"cursor": value},
	}
}

func cloudSyncCursorString(cursor watermark.CursorEnvelope) string {
	if cursor.Values == nil {
		return ""
	}
	return cursor.Values["cursor"]
}

func requireCloudSyncClientAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("CLOUD_SYNC_CLIENT_ACCEPTANCE") != "1" {
		t.Skip(pendingCloudSyncClient)
	}
}

func mustRunCloudSync(t *testing.T, scenario cloudSyncScenario) cloudSyncOutcome {
	t.Helper()
	outcome, err := newCloudSyncClientHarness(t).RunSync(context.Background(), scenario)
	if err != nil {
		expectCloudSyncGoodRed(t, err)
	}
	return outcome
}

func expectCloudSyncGoodRed(t *testing.T, err error) {
	t.Helper()
	t.Fatalf("cloud sync client acceptance scaffold is not wired yet: %v", err)
}

func fixtureCloudSyncMessages(count int) []cloudSyncMessage {
	messages := make([]cloudSyncMessage, 0, count)
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("%03d", i)
		messages = append(messages, fixtureCloudSyncMessage("client-"+id, "source-"+id, "cursor-"+id))
	}
	return messages
}

func fixtureCloudSyncMessage(clientID, sourceID, proposedCursor string) cloudSyncMessage {
	return cloudSyncMessage{
		ClientMessageID: clientID,
		SourceMessageID: sourceID,
		BodyText:        "Fixture body for " + sourceID,
		RawHeaders:      map[string]string{"Message-ID": "<" + sourceID + "@example.test>"},
		ProposedCursor:  proposedCursor,
	}
}

func requestBatchSizes(requests []cloudSyncUploadRequest) []int {
	sizes := make([]int, 0, len(requests))
	for _, request := range requests {
		sizes = append(sizes, len(request.Messages))
	}
	return sizes
}

func assertNoRequestExceeds(t *testing.T, requests []cloudSyncUploadRequest, max int) {
	t.Helper()
	for i, request := range requests {
		if len(request.Messages) > max {
			t.Fatalf("request %d message count = %d, want <= %d", i, len(request.Messages), max)
		}
	}
}

func repeatSuccessResponses(count int) []cloudSyncBatchResponse {
	responses := make([]cloudSyncBatchResponse, 0, count)
	for i := 0; i < count; i++ {
		responses = append(responses, successResponse())
	}
	return responses
}

func successResponse(results ...cloudSyncItemResult) cloudSyncBatchResponse {
	return cloudSyncBatchResponse{StatusCode: 200, Results: results}
}

func statusResponse(status int) cloudSyncBatchResponse {
	return cloudSyncBatchResponse{StatusCode: status}
}

func transportErrorResponse(message string) cloudSyncBatchResponse {
	return cloudSyncBatchResponse{Err: errors.New(message)}
}

func timeoutResponse() cloudSyncBatchResponse {
	return cloudSyncBatchResponse{TimedOut: true, Err: errors.New("request timed out")}
}

func malformedSuccessResponse() cloudSyncBatchResponse {
	return cloudSyncBatchResponse{StatusCode: 200, Body: `{"results":[`}
}

func malformedSuccessResponseWithBody(body string) cloudSyncBatchResponse {
	return cloudSyncBatchResponse{StatusCode: 200, Body: body}
}

func createdResult(clientID, sourceID string) cloudSyncItemResult {
	return cloudSyncItemResult{ClientMessageID: clientID, SourceMessageID: sourceID, Status: "created"}
}

func duplicateResult(clientID, sourceID string) cloudSyncItemResult {
	return cloudSyncItemResult{ClientMessageID: clientID, SourceMessageID: sourceID, Status: "duplicate"}
}

func invalidResult(clientID, sourceID, diagnostics string) cloudSyncItemResult {
	return cloudSyncItemResult{ClientMessageID: clientID, SourceMessageID: sourceID, Status: "invalid", Diagnostics: diagnostics}
}

func errorResult(clientID, sourceID string) cloudSyncItemResult {
	return cloudSyncItemResult{ClientMessageID: clientID, SourceMessageID: sourceID, Status: "error", Diagnostics: "temporary persistence failure"}
}

func assertNoCloudSyncForbiddenDiagnostics(t *testing.T, value string) {
	t.Helper()
	for _, forbidden := range []string{
		"raw-device-token",
		"raw-device-token-secret",
		"PAIR-123456",
		"private customer body",
		"Authorization:",
		"Bearer ",
		"/Users/daniel/private",
		"Message-ID:",
	} {
		if strings.Contains(value, forbidden) {
			t.Fatalf("diagnostic surface leaked %q in %q", forbidden, value)
		}
	}
}
