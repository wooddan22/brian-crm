package syncengine

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCoordinatorStatusReportsActiveRunSnapshotDuringSource(t *testing.T) {
	startedAt := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	release := make(chan struct{})
	source := &countingSource{name: SourceAppleMail, release: release}
	coordinator := NewCoordinator(CoordinatorDependencies{Clock: fixedClock{now: startedAt}})
	results := make(chan RunResult, 1)
	errs := make(chan error, 1)

	go func() {
		result, err := coordinator.StartRun(context.Background(), RunRequest{
			Trigger: TriggerManual,
			Now:     startedAt,
			Sources: []SourceRunner{source},
		})
		results <- result
		errs <- err
	}()
	source.waitUntilStarted(t)

	status, err := coordinator.Status(context.Background())
	if err != nil {
		t.Fatalf("Status returned error: %v", err)
	}
	if status.State != RunStateSyncing || status.Trigger != TriggerManual || !status.StartedAt.Equal(startedAt) {
		t.Fatalf("status = %#v, want active manual syncing snapshot", status)
	}
	if status.ActiveSource != SourceAppleMail {
		t.Fatalf("ActiveSource = %q, want Apple Mail", status.ActiveSource)
	}

	close(release)
	if err := <-errs; err != nil {
		t.Fatalf("StartRun returned error: %v", err)
	}
	if result := <-results; result.Outcome != OutcomeSucceeded {
		t.Fatalf("result = %#v, want succeeded", result)
	}
}

func TestCoordinatorStatusActionSanitizesLatestError(t *testing.T) {
	coordinator := NewCoordinator(CoordinatorDependencies{})

	outcome, err := coordinator.HandleAction(context.Background(), Scenario{
		Action:        ActionStatus,
		ActiveRun:     true,
		ActiveTrigger: TriggerManual,
		StartedAt:     time.Date(2026, 6, 22, 12, 10, 0, 0, time.UTC),
		ActiveSource:  SourceAppleMail,
		ErrorDetails:  []string{"permission denied for /Users/daniel/Library/Mail/V10/private.db; Authorization: Bearer raw-device-token"},
	})
	if err != nil {
		t.Fatalf("HandleAction returned error: %v", err)
	}
	if outcome.Status.LatestError == "" {
		t.Fatal("LatestError is empty, want sanitized active diagnostic")
	}
	assertNoUnitForbiddenDiagnostics(t, outcome.Status.LatestError)
}

func TestCoordinatorNormalizesSourcePermissionDiagnostics(t *testing.T) {
	for _, source := range []SourceName{SourceAppleMail, SourceIMessage} {
		t.Run(string(source), func(t *testing.T) {
			coordinator := NewCoordinator(CoordinatorDependencies{})

			outcome, err := coordinator.HandleAction(context.Background(), Scenario{
				Action: ActionRun,
				Sources: []SourceScript{
					{Name: source, Status: SourceFailed, Failure: FailurePermission, Diagnostic: "/Users/daniel/Library/Messages/chat.db"},
				},
			})
			if err != nil {
				t.Fatalf("HandleAction returned error: %v", err)
			}

			summary := findUnitSourceSummary(outcome.SourceSummaries, source)
			if summary.Status != SourceFailed {
				t.Fatalf("summary = %#v, want failed", summary)
			}
			if !strings.Contains(strings.ToLower(summary.Diagnostic), "permission") {
				t.Fatalf("Diagnostic = %q, want generic permission diagnostic", summary.Diagnostic)
			}
			assertNoUnitForbiddenDiagnostics(t, summary.Diagnostic)
		})
	}
}

func TestRedactorSanitizeDiagnostic(t *testing.T) {
	redactor := Redactor{}
	for _, tc := range []struct {
		name      string
		input     string
		forbidden []string
	}{
		{
			name:      "message body",
			input:     "body: customer said secret terms",
			forbidden: []string{"customer said secret terms"},
		},
		{
			name:      "bearer token",
			input:     "Authorization: Bearer raw-device-token",
			forbidden: []string{"Bearer raw-device-token", "raw-device-token"},
		},
		{
			name:      "pairing code",
			input:     "pairing failed for PAIR-SECRET-123",
			forbidden: []string{"PAIR-SECRET-123"},
		},
		{
			name:      "raw header",
			input:     "Message-ID: <raw-header@example.test>",
			forbidden: []string{"Message-ID:", "raw-header@example.test"},
		},
		{
			name:      "private path",
			input:     "open /Users/daniel/Library/Messages/chat.db failed",
			forbidden: []string{"/Users/daniel", "Library/Messages", "chat.db"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := redactor.SanitizeDiagnostic(tc.input)
			if got == "" {
				t.Fatal("SanitizeDiagnostic returned empty string, want useful redacted diagnostic")
			}
			for _, forbidden := range tc.forbidden {
				if strings.Contains(got, forbidden) {
					t.Fatalf("SanitizeDiagnostic(%q) leaked %q in %q", tc.input, forbidden, got)
				}
			}
		})
	}
}

func TestMemoryStatusStoreKeepsLatestStatusAndLast50Runs(t *testing.T) {
	ctx := context.Background()
	store := &MemoryStatusStore{}
	status := StatusSnapshot{
		State:       RunStateSyncing,
		LatestError: "Authorization: Bearer raw-device-token at /Users/daniel/Library/Mail/private.db",
		Sources: []SourceSummary{{
			Name:       SourceAppleMail,
			Status:     SourceFailed,
			Diagnostic: "/Users/daniel/Library/Mail/private.db",
		}},
	}
	if err := store.SaveStatus(ctx, status); err != nil {
		t.Fatalf("SaveStatus returned error: %v", err)
	}
	for i := 0; i < 55; i++ {
		if err := store.RecordRunSummary(ctx, RunSummary{
			ID:      "run-" + strconv.Itoa(i),
			Outcome: OutcomeSucceeded,
			Sources: []SourceSummary{{Name: SourceAppleMail, Status: SourceSucceeded}},
		}); err != nil {
			t.Fatalf("RecordRunSummary(%d) returned error: %v", i, err)
		}
	}

	diagnostics, err := store.LoadDiagnostics(ctx, 50)
	if err != nil {
		t.Fatalf("LoadDiagnostics returned error: %v", err)
	}
	if diagnostics.Status.State != RunStateSyncing {
		t.Fatalf("diagnostics status = %#v, want latest saved status", diagnostics.Status)
	}
	if diagnostics.Status.LatestError == "" {
		t.Fatal("latest status diagnostic missing")
	}
	assertNoUnitForbiddenDiagnostics(t, diagnostics.Status.LatestError)
	if len(diagnostics.Runs) != 50 {
		t.Fatalf("Runs length = %d, want 50", len(diagnostics.Runs))
	}
	if diagnostics.Latest.ID == "" || diagnostics.Runs[0].ID != diagnostics.Latest.ID {
		t.Fatalf("latest/run order mismatch: latest=%#v runs[0]=%#v", diagnostics.Latest, diagnostics.Runs[0])
	}
}

func TestCoordinatorDiagnosticsLoadsHistoryAcrossRestart(t *testing.T) {
	ctx := context.Background()
	store := &MemoryStatusStore{}
	first := NewCoordinator(CoordinatorDependencies{StatusStore: store})
	if _, err := first.StartRun(ctx, RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{recordingSource{
			name:    SourceAppleMail,
			status:  SourceFailed,
			failure: FailurePermission,
		}},
	}); err != nil {
		t.Fatalf("first StartRun returned error: %v", err)
	}

	restarted := NewCoordinator(CoordinatorDependencies{StatusStore: store})
	diagnostics, err := restarted.Diagnostics(ctx)
	if err != nil {
		t.Fatalf("Diagnostics returned error: %v", err)
	}
	if diagnostics.Latest.ID == "" || len(diagnostics.Runs) != 1 {
		t.Fatalf("diagnostics = %#v, want persisted latest run after restart", diagnostics)
	}
	for _, summary := range diagnostics.Runs[0].Sources {
		assertNoUnitForbiddenDiagnostics(t, summary.Diagnostic)
	}
}

func TestHandleActionSanitizesAllDiagnosticSurfaces(t *testing.T) {
	coordinator := NewCoordinator(CoordinatorDependencies{})

	outcome, err := coordinator.HandleAction(context.Background(), Scenario{
		Action: ActionRun,
		ErrorDetails: []string{
			"body: customer said secret terms",
			"Authorization: Bearer raw-device-token",
			"PAIR-SECRET-123",
			"Message-ID: <raw-header@example.test>",
			"/Users/daniel/Library/Messages/chat.db",
		},
		Sources: []SourceScript{
			{Name: SourceAppleMail, Status: SourceFailed, Failure: FailurePermission, Diagnostic: "/Users/daniel/Library/Mail/private.db"},
		},
	})
	if err != nil {
		t.Fatalf("HandleAction returned error: %v", err)
	}
	if len(outcome.Logs) == 0 || len(outcome.UIStrings) == 0 || len(outcome.PersistedSummaries) == 0 {
		t.Fatalf("diagnostic surfaces missing: logs=%#v ui=%#v persisted=%#v", outcome.Logs, outcome.UIStrings, outcome.PersistedSummaries)
	}
	for _, surface := range outcome.AllDiagnosticSurfaces() {
		assertNoUnitForbiddenDiagnostics(t, surface)
	}
}

func TestMemoryStatusStoreLoadDiagnosticsDoesNotExposeMutableSlices(t *testing.T) {
	ctx := context.Background()
	store := &MemoryStatusStore{}
	if err := store.RecordRunSummary(ctx, RunSummary{
		ID:      "run-1",
		Outcome: OutcomeFailed,
		Sources: []SourceSummary{{Name: SourceAppleMail, Status: SourceFailed, Diagnostic: "permission failed"}},
	}); err != nil {
		t.Fatalf("RecordRunSummary returned error: %v", err)
	}

	first, err := store.LoadDiagnostics(ctx, 50)
	if err != nil {
		t.Fatalf("first LoadDiagnostics returned error: %v", err)
	}
	first.Runs[0].Sources[0].Diagnostic = "mutated /Users/daniel/Library/Messages/chat.db"

	second, err := store.LoadDiagnostics(ctx, 50)
	if err != nil {
		t.Fatalf("second LoadDiagnostics returned error: %v", err)
	}
	if reflect.DeepEqual(first.Runs, second.Runs) {
		t.Fatalf("store exposed mutable diagnostics slices: first=%#v second=%#v", first.Runs, second.Runs)
	}
	assertNoUnitForbiddenDiagnostics(t, second.Runs[0].Sources[0].Diagnostic)
}

func findUnitSourceSummary(summaries []SourceSummary, name SourceName) SourceSummary {
	for _, summary := range summaries {
		if summary.Name == name {
			return summary
		}
	}
	return SourceSummary{}
}

func assertNoUnitForbiddenDiagnostics(t *testing.T, text string) {
	t.Helper()
	for _, forbidden := range []string{
		"customer said secret terms",
		"Bearer raw-device-token",
		"raw-device-token",
		"PAIR-SECRET-123",
		"Message-ID:",
		"raw-header@example.test",
		"/Users/daniel",
		"Library/Mail",
		"Library/Messages",
		"chat.db",
		"private.db",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("diagnostic surface leaked forbidden string %q in %q", forbidden, text)
		}
	}
}
