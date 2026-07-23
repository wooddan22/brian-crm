package manualsync

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
)

func TestAppleMailSourceRunnerRecordsProgressAfterEachBatch(t *testing.T) {
	recorder := &MemoryStatusStore{}
	cloud := &phase4CloudSync{results: []phase4CloudResult{
		{result: cloudProgressResult("cursor-100", 100, 80, 10, 5, 3, 2, "")},
		{result: cloudProgressResult("cursor-200", 100, 10, 20, 30, 10, 30, "Body: private customer note at /Users/daniel/Library/Mail/V10/message.emlx")},
		{result: cloudProgressResult("cursor-205", 5, 5, 0, 0, 0, 0, "")},
	}}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:          phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 205}})},
		CloudSync:        cloud,
		APIURLProvider:   phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:    phase3TokenProvider("raw-device-token"),
		WatermarkStore:   &phase3WatermarkStore{},
		ProgressReporter: recorder,
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}
	if result.Attempted != 205 || result.Created != 95 || result.Duplicate != 30 ||
		result.Invalid != 35 || result.Quarantined != 13 || result.Errors != 32 {
		t.Fatalf("result counters = %#v, want aggregate cloud counters", result)
	}

	progress := recorder.ProgressEvents()
	if len(progress) != 3 {
		t.Fatalf("progress events = %d, want one event after each batch", len(progress))
	}
	latest := progress[len(progress)-1]
	if latest.Status != "Syncing Apple Mail" || latest.StreamContext != "inbox" {
		t.Fatalf("latest progress = %#v, want compact Apple Mail status and stream context", latest)
	}
	if latest.AttemptedCount != 205 || latest.CreatedCount != 95 || latest.DuplicateCount != 30 ||
		latest.InvalidCount != 35 || latest.QuarantinedCount != 13 || latest.ErrorCount != 32 {
		t.Fatalf("latest counters = %#v, want aggregate per-batch counters", latest)
	}
	for _, event := range progress {
		assertManualSyncRedacted(t, event.Status, event.LatestError)
	}
}

func TestAppleMailSourceRunnerRecordsFailedBatchProgress(t *testing.T) {
	recorder := &MemoryStatusStore{}
	cloud := &phase4CloudSync{results: []phase4CloudResult{{
		result: cloudsync.RunResult{
			Progress:                cloudsync.Progress{Attempted: 1, Error: 1, LastError: "Authorization: Bearer raw-device-token; Subject: Acquisition details"},
			PendingSourceMessageIDs: []string{"inbox-message-001"},
		},
		err: errors.New("Authorization: Bearer raw-device-token; Subject: Acquisition details"),
	}}}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:          phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 1}})},
		CloudSync:        cloud,
		APIURLProvider:   phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:    phase3TokenProvider("raw-device-token"),
		WatermarkStore:   &phase3WatermarkStore{},
		ProgressReporter: recorder,
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v, want source-local failure result", err)
	}
	if result.Summary.Status != syncengine.SourceFailed {
		t.Fatalf("summary status = %q, want failed", result.Summary.Status)
	}
	progress := recorder.ProgressEvents()
	if len(progress) != 1 {
		t.Fatalf("progress events = %d, want failed batch progress", len(progress))
	}
	if progress[0].ErrorCount != 1 || progress[0].LatestError == "" {
		t.Fatalf("failed progress = %#v, want error counter and sanitized latest error", progress[0])
	}
	assertManualSyncRedacted(t, progress[0].LatestError)
}

func TestMemoryStatusStoreKeepsLatestSummaryAndLast50History(t *testing.T) {
	ctx := context.Background()
	store := &MemoryStatusStore{}
	for i := 0; i < 55; i++ {
		if err := store.RecordRunSummary(ctx, RunSummary{
			ID:                 "run-" + strconv.Itoa(i),
			StartedAt:          time.Date(2026, 7, 7, 9, i%60, 0, 0, time.UTC),
			EndedAt:            time.Date(2026, 7, 7, 9, i%60, 30, 0, time.UTC),
			Outcome:            OutcomeSucceeded,
			SourceSummaries:    []StreamSummary{{ID: "inbox", AttemptedCount: i + 1}},
			AttemptedCount:     i + 1,
			CreatedCount:       i,
			Watermark:          "cursor-" + strconv.Itoa(i),
			RetryEligibleCount: i % 3,
			SanitizedErrors:    []string{"Body: private customer note"},
		}); err != nil {
			t.Fatalf("RecordRunSummary(%d) error = %v", i, err)
		}
	}

	history := store.PersistedHistory()
	if len(history) != 50 {
		t.Fatalf("history length = %d, want bounded last 50", len(history))
	}
	if history[0].ID != "run-5" || history[len(history)-1].ID != "run-54" {
		t.Fatalf("history bounds = %q/%q, want oldest retained run-5 and latest run-54", history[0].ID, history[len(history)-1].ID)
	}
	latest := store.LatestRunSummary()
	if latest.ID != "run-54" || latest.StartedAt.IsZero() || latest.EndedAt.IsZero() || latest.Watermark == "" ||
		latest.RetryEligibleCount != 0 || len(latest.SourceSummaries) == 0 {
		t.Fatalf("latest summary = %#v, want required persisted fields", latest)
	}
	assertManualSyncRedacted(t, latest.SanitizedErrors...)

	history[0].SanitizedErrors[0] = "mutated Body: private customer note"
	reloaded := store.PersistedHistory()
	if reflect.DeepEqual(history, reloaded) {
		t.Fatalf("PersistedHistory exposed mutable slices: %#v", reloaded)
	}
	assertManualSyncRedacted(t, reloaded[0].SanitizedErrors...)
}

func TestMemoryStatusStoreSanitizesAllManualSyncDiagnosticSurfaces(t *testing.T) {
	ctx := context.Background()
	store := &MemoryStatusStore{}
	for _, input := range []string{
		"Authorization: Bearer raw-device-token",
		"pairing code PAIR-SECRET-123",
		"/Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
		"Subject: Acquisition details",
		"From: buyer@example.test",
		"Body: private message content",
		"Message-ID: <raw-header@example.test>",
	} {
		if err := store.RecordDiagnostic(ctx, input); err != nil {
			t.Fatalf("RecordDiagnostic(%q) error = %v", input, err)
		}
	}
	if err := store.RecordProgress(ctx, ProgressEvent{
		Status:      "Syncing Apple Mail",
		LatestError: "Body: private message content; Authorization: Bearer raw-device-token",
	}); err != nil {
		t.Fatalf("RecordProgress error = %v", err)
	}
	if err := store.RecordRunSummary(ctx, RunSummary{
		ID:              "run-1",
		Outcome:         OutcomePartialFailure,
		SanitizedErrors: []string{"Subject: Acquisition details", "/Users/daniel/Library/Mail/private.emlx"},
	}); err != nil {
		t.Fatalf("RecordRunSummary error = %v", err)
	}

	assertManualSyncRedacted(t, store.AllDiagnostics()...)
	for _, event := range store.ProgressEvents() {
		assertManualSyncRedacted(t, event.Status, event.LatestError)
	}
	for _, summary := range store.PersistedHistory() {
		assertManualSyncRedacted(t, summary.SanitizedErrors...)
	}
}

func TestCommandRecordsSourceAccessRecoveryDiagnostics(t *testing.T) {
	recorder := &MemoryStatusStore{}
	command := NewCommand(CommandDependencies{StatusRecorder: recorder})

	result, err := command.Run(context.Background(), Request{
		APIURL:       "https://crm.example.test",
		DeviceToken:  "raw-device-token",
		SourceAccess: AccessMissingFullDiskAccess,
		DiagnosticInputs: []string{
			"/Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
			"Authorization: Bearer raw-device-token",
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != StatusSourceAccessRecovery || !result.SourceAccessRecoverable {
		t.Fatalf("result = %#v, want source access recovery", result)
	}
	diagnostics := recorder.AllDiagnostics()
	if len(diagnostics) == 0 {
		t.Fatal("recorded diagnostics = empty, want source-access recovery diagnostics persisted")
	}
	assertManualSyncRedacted(t, diagnostics...)
}

func cloudProgressResult(label string, attempted, created, duplicate, invalid, quarantined, errors int, latestError string) cloudsync.RunResult {
	return cloudsync.RunResult{
		Watermark: phase3Cursor("inbox", attempted, label),
		Progress: cloudsync.Progress{
			State:       cloudsync.RunStateSucceeded,
			Attempted:   attempted,
			Created:     created,
			Duplicate:   duplicate,
			Invalid:     invalid,
			Quarantined: quarantined,
			Error:       errors,
			LastError:   latestError,
		},
	}
}

func assertManualSyncRedacted(t *testing.T, values ...string) {
	t.Helper()
	for _, value := range values {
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
			if strings.Contains(value, forbidden) {
				t.Fatalf("diagnostic surface leaked forbidden string %q in %q", forbidden, value)
			}
		}
	}
}
