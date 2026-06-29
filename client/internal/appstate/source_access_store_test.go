package appstate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"salesdeal/client/internal/sourceaccess"
)

func TestSQLiteStoreSavesAndLoadsLatestSourceAccessSnapshot(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))
	checkedAt := time.Date(2026, 6, 25, 9, 30, 0, 0, time.UTC)

	err := store.SaveAccessResult(ctx, sourceaccess.CheckResult{
		States: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			sourceaccess.SourceMessages:  sourceaccess.StateNeedsFullDiskAccess,
		},
		Probes: map[sourceaccess.SourceName]sourceaccess.ProbeResult{
			sourceaccess.SourceAppleMail: {
				State:                sourceaccess.StateReady,
				FailureCategory:      "",
				ExpectedPathCategory: "apple_mail_store",
			},
			sourceaccess.SourceMessages: {
				State:                sourceaccess.StateNeedsFullDiskAccess,
				FailureCategory:      "permission_denied",
				ExpectedPathCategory: "messages_database",
			},
		},
		CheckedAt: checkedAt,
	})
	if err != nil {
		t.Fatalf("SaveAccessResult() error = %v", err)
	}

	snapshot, err := store.LoadAccessSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadAccessSnapshot() error = %v", err)
	}
	if snapshot.LatestStates[sourceaccess.SourceAppleMail] != sourceaccess.StateReady {
		t.Fatalf("Apple Mail latest state = %q, want %q", snapshot.LatestStates[sourceaccess.SourceAppleMail], sourceaccess.StateReady)
	}
	if snapshot.LatestStates[sourceaccess.SourceMessages] != sourceaccess.StateNeedsFullDiskAccess {
		t.Fatalf("Messages latest state = %q, want %q", snapshot.LatestStates[sourceaccess.SourceMessages], sourceaccess.StateNeedsFullDiskAccess)
	}
	if !snapshot.LastSuccessfulCheck[sourceaccess.SourceAppleMail].Equal(checkedAt) {
		t.Fatalf("Apple Mail last success = %v, want %v", snapshot.LastSuccessfulCheck[sourceaccess.SourceAppleMail], checkedAt)
	}
	if got := snapshot.LastSuccessfulCheck[sourceaccess.SourceMessages]; !got.IsZero() {
		t.Fatalf("Messages last success = %v, want zero because latest result was blocked", got)
	}

	summaries, err := store.LoadAccessSummaries(ctx, 50)
	if err != nil {
		t.Fatalf("LoadAccessSummaries() error = %v", err)
	}
	if len(summaries) != 2 {
		t.Fatalf("summaries length = %d, want 2", len(summaries))
	}
	assertSummaryHas(t, summaries, sourceaccess.SourceMessages, sourceaccess.StateNeedsFullDiskAccess, "permission_denied", "messages_database")
	assertSummaryHas(t, summaries, sourceaccess.SourceAppleMail, sourceaccess.StateReady, "", "apple_mail_store")
}

func TestSQLiteStorePreservesLastSuccessfulCheckAfterLaterBlockedState(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))
	first := time.Date(2026, 6, 25, 9, 30, 0, 0, time.UTC)
	second := first.Add(10 * time.Minute)

	if err := store.SaveAccessResult(ctx, sourceaccess.CheckResult{
		States:    map[sourceaccess.SourceName]sourceaccess.AccessState{sourceaccess.SourceAppleMail: sourceaccess.StateReady},
		Probes:    map[sourceaccess.SourceName]sourceaccess.ProbeResult{sourceaccess.SourceAppleMail: {State: sourceaccess.StateReady}},
		CheckedAt: first,
	}); err != nil {
		t.Fatalf("SaveAccessResult(ready) error = %v", err)
	}
	if err := store.SaveAccessResult(ctx, sourceaccess.CheckResult{
		States:    map[sourceaccess.SourceName]sourceaccess.AccessState{sourceaccess.SourceAppleMail: sourceaccess.StateNeedsFullDiskAccess},
		Probes:    map[sourceaccess.SourceName]sourceaccess.ProbeResult{sourceaccess.SourceAppleMail: {State: sourceaccess.StateNeedsFullDiskAccess, FailureCategory: "permission_denied"}},
		CheckedAt: second,
	}); err != nil {
		t.Fatalf("SaveAccessResult(blocked) error = %v", err)
	}

	snapshot, err := store.LoadAccessSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadAccessSnapshot() error = %v", err)
	}
	if snapshot.LatestStates[sourceaccess.SourceAppleMail] != sourceaccess.StateNeedsFullDiskAccess {
		t.Fatalf("latest state = %q, want %q", snapshot.LatestStates[sourceaccess.SourceAppleMail], sourceaccess.StateNeedsFullDiskAccess)
	}
	if !snapshot.LastSuccessfulCheck[sourceaccess.SourceAppleMail].Equal(first) {
		t.Fatalf("last successful check = %v, want %v", snapshot.LastSuccessfulCheck[sourceaccess.SourceAppleMail], first)
	}
}

func TestSQLiteStoreBoundsAccessSummariesToLastFifty(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))
	base := time.Date(2026, 6, 25, 8, 0, 0, 0, time.UTC)

	for i := 0; i < 75; i++ {
		checkedAt := base.Add(time.Duration(i) * time.Minute)
		if err := store.SaveAccessResult(ctx, sourceaccess.CheckResult{
			States:    map[sourceaccess.SourceName]sourceaccess.AccessState{sourceaccess.SourceAppleMail: sourceaccess.StateReady},
			Probes:    map[sourceaccess.SourceName]sourceaccess.ProbeResult{sourceaccess.SourceAppleMail: {State: sourceaccess.StateReady}},
			CheckedAt: checkedAt,
		}); err != nil {
			t.Fatalf("SaveAccessResult(%d) error = %v", i, err)
		}
	}

	summaries, err := store.LoadAccessSummaries(ctx, 100)
	if err != nil {
		t.Fatalf("LoadAccessSummaries() error = %v", err)
	}
	if len(summaries) != 50 {
		t.Fatalf("summaries length = %d, want 50", len(summaries))
	}
	if !summaries[0].CheckedAt.Equal(base.Add(74 * time.Minute)) {
		t.Fatalf("newest summary time = %v, want entry 74", summaries[0].CheckedAt)
	}
	if !summaries[49].CheckedAt.Equal(base.Add(25 * time.Minute)) {
		t.Fatalf("oldest retained summary time = %v, want entry 25", summaries[49].CheckedAt)
	}
}

func TestSQLiteStoreAccessPersistenceFailureIsRecoverableError(t *testing.T) {
	ctx := context.Background()
	blockingFile := filepath.Join(t.TempDir(), "not-a-directory")
	if err := writeBlockingFile(blockingFile); err != nil {
		t.Fatalf("write blocking file: %v", err)
	}
	store := NewSQLiteStore(filepath.Join(blockingFile, "app-state.sqlite"))

	err := store.SaveAccessResult(ctx, sourceaccess.CheckResult{
		States:    map[sourceaccess.SourceName]sourceaccess.AccessState{sourceaccess.SourceAppleMail: sourceaccess.StateReady},
		CheckedAt: time.Date(2026, 6, 25, 9, 30, 0, 0, time.UTC),
	})
	if err == nil {
		t.Fatalf("SaveAccessResult() error = nil, want recoverable persistence error")
	}
}

func assertSummaryHas(t *testing.T, summaries []sourceaccess.Summary, source sourceaccess.SourceName, state sourceaccess.AccessState, failureCategory, expectedPathCategory string) {
	t.Helper()

	for _, summary := range summaries {
		if summary.Source == source {
			if summary.State != state || summary.FailureCategory != failureCategory || summary.ExpectedPathCategory != expectedPathCategory {
				t.Fatalf("%s summary = %#v, want state=%q failure=%q path=%q", source, summary, state, failureCategory, expectedPathCategory)
			}
			return
		}
	}
	t.Fatalf("missing summary for %s in %#v", source, summaries)
}

func writeBlockingFile(path string) error {
	return os.WriteFile(path, []byte("not a directory"), 0o600)
}
