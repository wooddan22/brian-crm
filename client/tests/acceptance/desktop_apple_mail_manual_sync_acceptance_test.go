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

	"salesdeal/client/internal/manualsync"
)

const pendingDesktopAppleMailManualSync = "pending: Desktop Apple Mail Manual Sync not yet implemented"

var errDesktopAppleMailManualSyncNotImplemented = manualsync.ErrNotImplemented

func TestDesktopAppleMailManualSyncAC1ManualSyncStartsRealAppleMailSync(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		InitialWatermark:  "cursor-000",
		AppleMailStreams:  fixtureDesktopManualSyncStreams("inbox", "sent"),
		CloudResponses:    []desktopManualSyncCloudResponse{desktopManualSyncSafeResponse("cursor-002")},
		ProductionBoot:    true,
		ManualSyncClicked: true,
	})

	if !outcome.RunStarted || outcome.Trigger != desktopManualSyncTriggerManual {
		t.Fatalf("RunStarted=%v Trigger=%q, want manual run started", outcome.RunStarted, outcome.Trigger)
	}
	if !reflect.DeepEqual(outcome.AttemptedStreamIDs, []string{"inbox", "sent"}) {
		t.Fatalf("AttemptedStreamIDs = %#v, want all eligible streams", outcome.AttemptedStreamIDs)
	}
	if len(outcome.UploadRequests) == 0 {
		t.Fatalf("UploadRequests = empty, want upload to configured cloud API")
	}
	if req := outcome.UploadRequests[0]; req.APIURL != "https://crm.example.test" || req.Source != "apple_mail" || req.MessageCount == 0 {
		t.Fatalf("first upload request = %#v, want Apple Mail upload to configured API", req)
	}
	if outcome.FinalWatermark != "cursor-002" {
		t.Fatalf("FinalWatermark = %q, want cursor-002 after safe upload", outcome.FinalWatermark)
	}
}

func TestDesktopAppleMailManualSyncAC2ReadinessGatesBlockBeforeLocalWork(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	tests := []struct {
		name     string
		scenario desktopManualSyncScenario
		blocker  desktopManualSyncBlocker
	}{
		{
			name: "missing API URL",
			scenario: desktopManualSyncScenario{
				PairingToken:    "raw-device-token",
				AppleMailAccess: desktopManualSyncAccessReady,
			},
			blocker: desktopManualSyncBlockerMissingAPIURL,
		},
		{
			name: "missing pairing token",
			scenario: desktopManualSyncScenario{
				APIURL:          "https://crm.example.test",
				AppleMailAccess: desktopManualSyncAccessReady,
			},
			blocker: desktopManualSyncBlockerMissingPairingToken,
		},
		{
			name: "source access unavailable",
			scenario: desktopManualSyncScenario{
				APIURL:       "https://crm.example.test",
				PairingToken: "raw-device-token",
			},
			blocker: desktopManualSyncBlockerSourceAccess,
		},
		{
			name: "active run",
			scenario: desktopManualSyncScenario{
				APIURL:          "https://crm.example.test",
				PairingToken:    "raw-device-token",
				AppleMailAccess: desktopManualSyncAccessReady,
				ActiveRun:       true,
			},
			blocker: desktopManualSyncBlockerActiveRun,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.scenario.InitialWatermark = "cursor-123"
			tt.scenario.ManualSyncClicked = true
			outcome := mustRunDesktopAppleMailManualSync(t, tt.scenario)

			if outcome.LocalScanStarted || len(outcome.UploadRequests) != 0 {
				t.Fatalf("LocalScanStarted=%v UploadRequests=%d, want blocked before local work", outcome.LocalScanStarted, len(outcome.UploadRequests))
			}
			if !slices.Contains(outcome.Blockers, tt.blocker) {
				t.Fatalf("Blockers = %#v, missing %q", outcome.Blockers, tt.blocker)
			}
			if outcome.FinalWatermark != "cursor-123" {
				t.Fatalf("FinalWatermark = %q, want unchanged cursor-123", outcome.FinalWatermark)
			}
		})
	}
}

func TestDesktopAppleMailManualSyncAC3AppleMailAccessFailureRecovery(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	for _, access := range []desktopManualSyncAccessState{
		desktopManualSyncAccessMissingFullDiskAccess,
		desktopManualSyncAccessUnsupportedLayout,
	} {
		t.Run(string(access), func(t *testing.T) {
			outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
				APIURL:           "https://crm.example.test",
				PairingToken:     "raw-device-token",
				AppleMailAccess:  access,
				InitialWatermark: "cursor-456",
				DiagnosticInputs: []string{
					"/Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
					"Authorization: Bearer raw-device-token",
				},
				ManualSyncClicked: true,
			})

			if outcome.LocalScanStarted || len(outcome.UploadRequests) != 0 {
				t.Fatalf("LocalScanStarted=%v UploadRequests=%d, want blocked before scan/upload", outcome.LocalScanStarted, len(outcome.UploadRequests))
			}
			if !outcome.SourceAccessRecoveryVisible || len(outcome.SourceAccessActions) == 0 {
				t.Fatalf("recovery visible=%v actions=%#v, want source-access recovery actions", outcome.SourceAccessRecoveryVisible, outcome.SourceAccessActions)
			}
			if outcome.FinalWatermark != "cursor-456" {
				t.Fatalf("FinalWatermark = %q, want unchanged cursor-456", outcome.FinalWatermark)
			}
			if len(outcome.Diagnostics) == 0 {
				t.Fatalf("Diagnostics = empty, want sanitized access diagnostics")
			}
			assertNoDesktopManualSyncForbiddenDiagnostics(t, outcome.AllDiagnosticSurfaces()...)
		})
	}
}

func TestDesktopAppleMailManualSyncAC4ProductionSourceRunnerWiring(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		AppleMailStreams:  fixtureDesktopManualSyncStreams("inbox"),
		ProductionBoot:    true,
		ManualSyncClicked: true,
	})

	want := desktopManualSyncWiring{
		SourceRunnerFactory: "syncengine.NewAppleMailSourceAdapter",
		AppleMailAdapter:    "production",
		CloudSyncClient:     "production",
		APIURLConfig:        "production",
		TokenStore:          "production",
		WatermarkStore:      "durable",
	}
	if outcome.Wiring != want {
		t.Fatalf("Wiring = %#v, want %#v", outcome.Wiring, want)
	}
}

func TestDesktopAppleMailManualSyncAC5AllEligibleAppleMailContent(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	streams := []desktopManualSyncStream{
		{ID: "account-a/inbox", Eligible: true, MessageCount: 2},
		{ID: "account-a/sent", Eligible: true, MessageCount: 1},
		{ID: "account-b/archive", Eligible: true, MessageCount: 3},
		{ID: "account-b/trash", Eligible: false, MessageCount: 4},
	}
	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		AppleMailStreams:  streams,
		ManualSyncClicked: true,
	})

	want := []string{"account-a/inbox", "account-a/sent", "account-b/archive"}
	if !reflect.DeepEqual(outcome.AttemptedStreamIDs, want) {
		t.Fatalf("AttemptedStreamIDs = %#v, want all eligible streams %#v without selection", outcome.AttemptedStreamIDs, want)
	}
	if outcome.RequiredSelection {
		t.Fatalf("RequiredSelection = true, want no account/mailbox/source selection")
	}
}

func TestDesktopAppleMailManualSyncAC6IsolatedStreamFailureAllowsPartialProgress(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		InitialWatermark:  "cursor-000",
		AppleMailStreams:  fixtureDesktopManualSyncStreams("inbox", "sent", "archive"),
		StreamFailures:    map[string]desktopManualSyncFailureKind{"sent": desktopManualSyncFailureStreamLocal},
		ManualSyncClicked: true,
	})

	if !reflect.DeepEqual(outcome.AttemptedStreamIDs, []string{"inbox", "sent", "archive"}) {
		t.Fatalf("AttemptedStreamIDs = %#v, want safe streams attempted after isolated failure", outcome.AttemptedStreamIDs)
	}
	if outcome.Outcome != desktopManualSyncOutcomePartialFailure {
		t.Fatalf("Outcome = %q, want partial failure", outcome.Outcome)
	}
	if !outcome.SafeProgressPreserved {
		t.Fatalf("SafeProgressPreserved = false")
	}
}

func TestDesktopAppleMailManualSyncAC7UnauthorizedCloudResponseStopsRun(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	for _, status := range []int{401, 403} {
		t.Run(fmt.Sprintf("status-%d", status), func(t *testing.T) {
			outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
				APIURL:           "https://crm.example.test",
				PairingToken:     "raw-device-token",
				AppleMailAccess:  desktopManualSyncAccessReady,
				InitialWatermark: "cursor-000",
				AppleMailStreams: fixtureDesktopManualSyncStreamsWithCounts(150),
				CloudResponses: []desktopManualSyncCloudResponse{
					{Status: status, Cursor: "cursor-100"},
					desktopManualSyncSafeResponse("cursor-150"),
				},
				ManualSyncClicked: true,
			})

			if len(outcome.UploadRequests) != 1 {
				t.Fatalf("UploadRequests = %d, want stop after unauthorized response", len(outcome.UploadRequests))
			}
			if !outcome.DeviceUnauthorized || !outcome.RequiresUserAction {
				t.Fatalf("DeviceUnauthorized=%v RequiresUserAction=%v, want unauthorized user-action state", outcome.DeviceUnauthorized, outcome.RequiresUserAction)
			}
			if outcome.FinalWatermark != "cursor-000" {
				t.Fatalf("FinalWatermark = %q, want current batch not advanced", outcome.FinalWatermark)
			}
		})
	}
}

func TestDesktopAppleMailManualSyncAC8TransientCloudRetry(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	for _, failure := range []desktopManualSyncFailureKind{
		desktopManualSyncFailureNetwork,
		desktopManualSyncFailureTimeout,
		desktopManualSyncFailureHTTP429,
		desktopManualSyncFailureHTTP503,
	} {
		t.Run(string(failure), func(t *testing.T) {
			outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
				APIURL:           "https://crm.example.test",
				PairingToken:     "raw-device-token",
				AppleMailAccess:  desktopManualSyncAccessReady,
				InitialWatermark: "cursor-000",
				AppleMailStreams: fixtureDesktopManualSyncStreams("inbox"),
				CloudResponses: []desktopManualSyncCloudResponse{
					{RetryableFailure: failure, Cursor: "cursor-001"},
					{RetryableFailure: failure, Cursor: "cursor-001"},
					{RetryableFailure: failure, Cursor: "cursor-001"},
				},
				ManualSyncClicked: true,
			})

			if len(outcome.RetryAttempts) == 0 || !outcome.BoundedRetryPolicyUsed {
				t.Fatalf("RetryAttempts=%#v BoundedRetryPolicyUsed=%v, want existing bounded retry policy", outcome.RetryAttempts, outcome.BoundedRetryPolicyUsed)
			}
			if outcome.FinalWatermark != "cursor-000" {
				t.Fatalf("FinalWatermark = %q, want failed batch not advanced", outcome.FinalWatermark)
			}
			if len(outcome.RetryEligibleWork) == 0 {
				t.Fatalf("RetryEligibleWork = empty, want failed work preserved")
			}
		})
	}
}

func TestDesktopAppleMailManualSyncAC9PerChunkWatermarkAdvancement(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:           "https://crm.example.test",
		PairingToken:     "raw-device-token",
		AppleMailAccess:  desktopManualSyncAccessReady,
		InitialWatermark: "cursor-000",
		AppleMailStreams: fixtureDesktopManualSyncStreamsWithCounts(205),
		CloudResponses: []desktopManualSyncCloudResponse{
			desktopManualSyncSafeResponse("cursor-100"),
			desktopManualSyncSafeResponse("cursor-200"),
			desktopManualSyncSafeResponse("cursor-205"),
		},
		ManualSyncClicked: true,
	})

	want := []string{"cursor-100", "cursor-200", "cursor-205"}
	if !reflect.DeepEqual(outcome.WatermarkAdvancements, want) {
		t.Fatalf("WatermarkAdvancements = %#v, want %#v", outcome.WatermarkAdvancements, want)
	}
	if outcome.FinalWatermark != "cursor-205" {
		t.Fatalf("FinalWatermark = %q, want cursor-205", outcome.FinalWatermark)
	}
}

func TestDesktopAppleMailManualSyncAC10UnsafeChunkPreservesRetryableWork(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	for _, response := range []desktopManualSyncCloudResponse{
		{Failed: true, Cursor: "cursor-100"},
		{TimedOut: true, Cursor: "cursor-100"},
		{Malformed: true, Cursor: "cursor-100"},
		{UnsafeItemResults: true, Cursor: "cursor-100"},
		{Status: 401, Cursor: "cursor-100"},
	} {
		t.Run(response.String(), func(t *testing.T) {
			outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
				APIURL:            "https://crm.example.test",
				PairingToken:      "raw-device-token",
				AppleMailAccess:   desktopManualSyncAccessReady,
				InitialWatermark:  "cursor-000",
				AppleMailStreams:  fixtureDesktopManualSyncStreamsWithCounts(100),
				CloudResponses:    []desktopManualSyncCloudResponse{response},
				ManualSyncClicked: true,
			})

			if outcome.FinalWatermark != "cursor-000" || len(outcome.WatermarkAdvancements) != 0 {
				t.Fatalf("FinalWatermark=%q advancements=%#v, want no unsafe advancement", outcome.FinalWatermark, outcome.WatermarkAdvancements)
			}
			if len(outcome.RetryEligibleWork) == 0 {
				t.Fatalf("RetryEligibleWork = empty, want affected messages retry-eligible")
			}
		})
	}
}

func TestDesktopAppleMailManualSyncAC11NoNewMessagesIsSuccess(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		InitialWatermark:  "cursor-777",
		AppleMailStreams:  []desktopManualSyncStream{{ID: "inbox", Eligible: true, MessageCount: 0}},
		ManualSyncClicked: true,
	})

	if outcome.Outcome != desktopManualSyncOutcomeSucceeded || outcome.VisibleStatus != "No new Apple Mail messages to sync" {
		t.Fatalf("Outcome=%q VisibleStatus=%q, want successful no-op message", outcome.Outcome, outcome.VisibleStatus)
	}
	if len(outcome.UploadRequests) != 0 || outcome.FinalWatermark != "cursor-777" {
		t.Fatalf("UploadRequests=%d FinalWatermark=%q, want no upload and no unsafe movement", len(outcome.UploadRequests), outcome.FinalWatermark)
	}
	if latest := outcome.LatestHistory(); latest.CreatedCount != 0 || latest.AttemptedCount != 0 {
		t.Fatalf("latest history = %#v, want zero-count entry", latest)
	}
}

func TestDesktopAppleMailManualSyncAC12LiveProgress(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:           "https://crm.example.test",
		PairingToken:     "raw-device-token",
		AppleMailAccess:  desktopManualSyncAccessReady,
		AppleMailStreams: fixtureDesktopManualSyncStreams("inbox"),
		ProgressScript: []desktopManualSyncProgressEvent{
			{
				Status:           "Syncing Apple Mail",
				StreamContext:    "inbox",
				AttemptedCount:   10,
				CreatedCount:     4,
				DuplicateCount:   3,
				InvalidCount:     1,
				QuarantinedCount: 1,
				ErrorCount:       1,
				LatestError:      "mailbox temporarily unavailable",
			},
		},
		ManualSyncClicked: true,
	})

	progress := outcome.LatestProgress()
	if progress.Status != "Syncing Apple Mail" || progress.StreamContext != "inbox" {
		t.Fatalf("progress = %#v, want compact Apple Mail status and stream context", progress)
	}
	if progress.AttemptedCount != 10 || progress.CreatedCount != 4 || progress.DuplicateCount != 3 ||
		progress.InvalidCount != 1 || progress.QuarantinedCount != 1 || progress.ErrorCount != 1 {
		t.Fatalf("progress counters = %#v, want attempted/created/duplicate/invalid/quarantined/error counts", progress)
	}
	assertNoDesktopManualSyncForbiddenDiagnostics(t, progress.LatestError)
}

func TestDesktopAppleMailManualSyncAC13PreventOverlappingManualRuns(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		ActiveRun:         true,
		ManualSyncClicked: true,
	})

	if outcome.RunStarted || !outcome.SecondManualRejected {
		t.Fatalf("RunStarted=%v SecondManualRejected=%v, want duplicate manual run rejected", outcome.RunStarted, outcome.SecondManualRejected)
	}
	if !outcome.ManualSyncDisabled || !outcome.ActiveRunIntact {
		t.Fatalf("ManualSyncDisabled=%v ActiveRunIntact=%v, want UI prevention and active run intact", outcome.ManualSyncDisabled, outcome.ActiveRunIntact)
	}
}

func TestDesktopAppleMailManualSyncAC14PersistedRunHistory(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	history := make([]desktopManualSyncRunSummary, 55)
	for i := range history {
		history[i] = desktopManualSyncRunSummary{
			ID:                 fmt.Sprintf("run-%03d", i),
			StartedAt:          time.Date(2026, 7, 7, 9, i%60, 0, 0, time.UTC),
			EndedAt:            time.Date(2026, 7, 7, 9, i%60, 30, 0, time.UTC),
			Outcome:            desktopManualSyncOutcomeSucceeded,
			SourceSummaries:    []desktopManualSyncStreamSummary{{ID: "inbox", AttemptedCount: i + 1}},
			AttemptedCount:     i + 1,
			CreatedCount:       i,
			DuplicateCount:     1,
			Watermark:          fmt.Sprintf("cursor-%03d", i),
			RetryEligibleCount: i % 3,
			SanitizedErrors:    []string{"temporary mailbox issue"},
		}
	}
	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		LoadPersistedHistory: true,
		ExistingHistory:      history,
	})

	if len(outcome.PersistedHistory) != 50 {
		t.Fatalf("PersistedHistory length = %d, want bounded last 50", len(outcome.PersistedHistory))
	}
	latest := outcome.LatestHistory()
	if latest.ID == "" || latest.StartedAt.IsZero() || latest.EndedAt.IsZero() ||
		len(latest.SourceSummaries) == 0 || latest.Watermark == "" {
		t.Fatalf("latest history missing required summary fields: %#v", latest)
	}
	assertNoDesktopManualSyncForbiddenDiagnostics(t, outcome.AllDiagnosticSurfaces()...)
}

func TestDesktopAppleMailManualSyncAC15BatchLimit(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		AppleMailStreams:  fixtureDesktopManualSyncStreamsWithCounts(205),
		ManualSyncClicked: true,
	})

	got := desktopManualSyncBatchSizes(outcome.UploadRequests)
	want := []int{100, 100, 5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want %#v", got, want)
	}
	for _, size := range got {
		if size > 100 {
			t.Fatalf("batch size = %d, want at most 100", size)
		}
	}
}

func TestDesktopAppleMailManualSyncAC16StreamingAndMemoryBound(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		AppleMailStreams:  fixtureDesktopManualSyncStreamsWithCounts(10000),
		ManualSyncClicked: true,
	})

	if outcome.LoadedEntireMailbox {
		t.Fatalf("LoadedEntireMailbox = true, want adapter chunking/streaming behavior")
	}
	if outcome.MaxMessagesLoadedAtOnce == 0 || outcome.MaxMessagesLoadedAtOnce > 100 {
		t.Fatalf("MaxMessagesLoadedAtOnce = %d, want observed bounded chunking", outcome.MaxMessagesLoadedAtOnce)
	}
}

func TestDesktopAppleMailManualSyncAC17ProgressAfterEachBatch(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:           "https://crm.example.test",
		PairingToken:     "raw-device-token",
		AppleMailAccess:  desktopManualSyncAccessReady,
		AppleMailStreams: fixtureDesktopManualSyncStreamsWithCounts(205),
		CloudResponses: []desktopManualSyncCloudResponse{
			desktopManualSyncSafeResponse("cursor-100"),
			{Failed: true, Cursor: "cursor-200"},
			desktopManualSyncSafeResponse("cursor-205"),
		},
		ManualSyncClicked: true,
	})

	if len(outcome.ProgressEvents) < len(outcome.UploadRequests) {
		t.Fatalf("ProgressEvents=%d UploadRequests=%d, want progress after each completed or failed batch", len(outcome.ProgressEvents), len(outcome.UploadRequests))
	}
	for _, event := range outcome.ProgressEvents {
		assertNoDesktopManualSyncForbiddenDiagnostics(t, event.LatestError, event.Status)
	}
}

func TestDesktopAppleMailManualSyncAC18SanitizedDiagnostics(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:          "https://crm.example.test",
		PairingToken:    "raw-device-token",
		AppleMailAccess: desktopManualSyncAccessReady,
		DiagnosticInputs: []string{
			"Authorization: Bearer raw-device-token",
			"pairing code PAIR-SECRET-123",
			"/Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
			"Subject: Acquisition details",
			"From: buyer@example.test",
			"Body: private message content",
			"Message-ID: <raw-header@example.test>",
		},
		ManualSyncClicked: true,
	})

	surfaces := outcome.AllDiagnosticSurfaces()
	if len(surfaces) == 0 {
		t.Fatalf("diagnostic surfaces = empty, want sanitized UI/status/history/log diagnostics")
	}
	assertNoDesktopManualSyncForbiddenDiagnostics(t, surfaces...)
}

func TestDesktopAppleMailManualSyncAC19ContextCancellationSafety(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	outcome := mustRunDesktopAppleMailManualSync(t, desktopManualSyncScenario{
		APIURL:            "https://crm.example.test",
		PairingToken:      "raw-device-token",
		AppleMailAccess:   desktopManualSyncAccessReady,
		AppleMailStreams:  fixtureDesktopManualSyncStreamsWithCounts(205),
		CancelAfterBatch:  1,
		ManualSyncClicked: true,
	})

	if outcome.Outcome != desktopManualSyncOutcomeCanceled {
		t.Fatalf("Outcome = %q, want canceled", outcome.Outcome)
	}
	if !outcome.CancellationObserved || outcome.ScansAfterCancellation > 0 || outcome.UploadsAfterCancellation > 0 {
		t.Fatalf("CancellationObserved=%v ScansAfterCancellation=%d UploadsAfterCancellation=%d, want prompt stop", outcome.CancellationObserved, outcome.ScansAfterCancellation, outcome.UploadsAfterCancellation)
	}
	if outcome.OverlappedWatermarkWork {
		t.Fatalf("OverlappedWatermarkWork = true, want no active overlapping watermark-affecting work")
	}
}

func requireDesktopAppleMailManualSyncAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE") != "1" {
		t.Skip(pendingDesktopAppleMailManualSync)
	}
}

func mustRunDesktopAppleMailManualSync(t *testing.T, scenario desktopManualSyncScenario) desktopManualSyncOutcomeRecord {
	t.Helper()
	outcome, err := newDesktopAppleMailManualSyncHarness(t).Run(context.Background(), scenario)
	if err != nil {
		expectDesktopAppleMailManualSyncGoodRed(t, err)
	}
	return outcome
}

func expectDesktopAppleMailManualSyncGoodRed(t *testing.T, err error) {
	t.Helper()
	if errors.Is(err, errDesktopAppleMailManualSyncNotImplemented) {
		t.Fatalf("desktop Apple Mail manual sync scaffold reached good red: %v", err)
	}
	t.Fatalf("desktop Apple Mail manual sync acceptance failed for the wrong reason: %v", err)
}

func newDesktopAppleMailManualSyncHarness(t *testing.T) desktopManualSyncAcceptanceHarness {
	t.Helper()
	return manualsync.NewAcceptanceHarness()
}

type desktopManualSyncAcceptanceHarness = manualsync.AcceptanceHarness
type desktopManualSyncScenario = manualsync.Scenario
type desktopManualSyncOutcomeRecord = manualsync.OutcomeRecord
type desktopManualSyncStream = manualsync.Stream
type desktopManualSyncUploadRequest = manualsync.UploadRequest
type desktopManualSyncCloudResponse = manualsync.CloudResponse
type desktopManualSyncWiring = manualsync.Wiring
type desktopManualSyncRunSummary = manualsync.RunSummary
type desktopManualSyncStreamSummary = manualsync.StreamSummary
type desktopManualSyncProgressEvent = manualsync.ProgressEvent
type desktopManualSyncAccessState = manualsync.AccessState
type desktopManualSyncBlocker = manualsync.Blocker
type desktopManualSyncTrigger = manualsync.Trigger
type desktopManualSyncOutcome = manualsync.Outcome
type desktopManualSyncFailureKind = manualsync.FailureKind

const (
	desktopManualSyncAccessReady                 = manualsync.AccessReady
	desktopManualSyncAccessMissingFullDiskAccess = manualsync.AccessMissingFullDiskAccess
	desktopManualSyncAccessUnsupportedLayout     = manualsync.AccessUnsupportedLayout

	desktopManualSyncBlockerMissingAPIURL       = manualsync.BlockerMissingAPIURL
	desktopManualSyncBlockerMissingPairingToken = manualsync.BlockerMissingPairingToken
	desktopManualSyncBlockerSourceAccess        = manualsync.BlockerSourceAccess
	desktopManualSyncBlockerActiveRun           = manualsync.BlockerActiveRun

	desktopManualSyncTriggerManual = manualsync.TriggerManual

	desktopManualSyncOutcomeSucceeded      = manualsync.OutcomeSucceeded
	desktopManualSyncOutcomePartialFailure = manualsync.OutcomePartialFailure
	desktopManualSyncOutcomeCanceled       = manualsync.OutcomeCanceled

	desktopManualSyncFailureStreamLocal = manualsync.FailureStreamLocal
	desktopManualSyncFailureNetwork     = manualsync.FailureNetwork
	desktopManualSyncFailureTimeout     = manualsync.FailureTimeout
	desktopManualSyncFailureHTTP429     = manualsync.FailureHTTP429
	desktopManualSyncFailureHTTP503     = manualsync.FailureHTTP503
)

func fixtureDesktopManualSyncStreams(ids ...string) []desktopManualSyncStream {
	streams := make([]desktopManualSyncStream, 0, len(ids))
	for _, id := range ids {
		streams = append(streams, desktopManualSyncStream{ID: id, Eligible: true, MessageCount: 1})
	}
	return streams
}

func fixtureDesktopManualSyncStreamsWithCounts(count int) []desktopManualSyncStream {
	return []desktopManualSyncStream{{ID: "inbox", Eligible: true, MessageCount: count}}
}

func desktopManualSyncSafeResponse(cursor string) desktopManualSyncCloudResponse {
	return desktopManualSyncCloudResponse{Status: 200, Cursor: cursor}
}

func desktopManualSyncBatchSizes(requests []desktopManualSyncUploadRequest) []int {
	out := make([]int, 0, len(requests))
	for _, request := range requests {
		out = append(out, request.MessageCount)
	}
	return out
}

func assertNoDesktopManualSyncForbiddenDiagnostics(t *testing.T, surfaces ...string) {
	t.Helper()
	for _, surface := range surfaces {
		for _, forbidden := range []string{
			"raw-device-token",
			"Bearer raw-device-token",
			"PAIR-SECRET",
			"/Users/",
			"Library/Mail",
			"Envelope Index.sqlite",
			"Subject:",
			"From:",
			"Body:",
			"private message content",
			"Message-ID:",
			"raw-header@example.test",
			"buyer@example.test",
		} {
			if strings.Contains(surface, forbidden) {
				t.Fatalf("diagnostic surface leaked forbidden string %q in %q", forbidden, surface)
			}
		}
	}
}
