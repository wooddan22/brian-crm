package sourceaccess

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBuildDiagnosticsIncludesRequiredAccessAndIdentityFields(t *testing.T) {
	checkedAt := time.Date(2026, 6, 25, 9, 30, 0, 0, time.UTC)
	lastSuccess := checkedAt.Add(-time.Hour)
	snapshot := Snapshot{
		LatestStates: map[SourceName]AccessState{
			SourceAppleMail: StateNeedsFullDiskAccess,
		},
		LastSuccessfulCheck: map[SourceName]time.Time{
			SourceAppleMail: lastSuccess,
		},
		Summaries: []Summary{{
			Source:               SourceAppleMail,
			State:                StateNeedsFullDiskAccess,
			CheckedAt:            checkedAt,
			FailureCategory:      "permission_denied",
			ExpectedPathCategory: "apple_mail_store",
		}},
	}

	diagnostics := BuildDiagnostics(snapshot, DiagnosticIdentity{
		MacOSVersion: "macOS 15.5",
		AppName:      "Brian CRM",
		BundleID:     "com.example.brian-crm",
	})

	for _, want := range []string{
		"Apple Mail",
		"Needs Full Disk Access",
		"last checked",
		checkedAt.Format(time.RFC3339),
		"last successful access check",
		lastSuccess.Format(time.RFC3339),
		"failure category: permission_denied",
		"macOS 15.5",
		"app: Brian CRM",
		"bundle: com.example.brian-crm",
		"expected path category: apple_mail_store",
	} {
		if !strings.Contains(diagnostics, want) {
			t.Fatalf("diagnostics missing %q in:\n%s", want, diagnostics)
		}
	}
}

func TestRedactDiagnosticsTextRemovesSensitiveCategories(t *testing.T) {
	sensitive := []string{
		"private message body",
		"raw SQL row",
		"/Users/alice/Library/Mail/V10/MailData/Envelope Index",
		"/Users/alice/Library/Messages/Attachments/photo.jpg",
		"Bearer raw-device-token",
		"PAIR-123456",
		"Message-ID: <secret@example.test>",
		"Authorization: Bearer raw-device-token",
		"unrelated database content",
	}
	input := strings.Join(sensitive, "\n") + "\nexpected /Users/alice/Library/Messages/chat.db"

	redacted := RedactDiagnosticsText(input, sensitive)

	for _, value := range sensitive {
		if strings.Contains(redacted, value) {
			t.Fatalf("redacted diagnostics leaked %q in %q", value, redacted)
		}
	}
	if strings.Contains(redacted, "/Users/alice") || strings.Contains(redacted, "chat.db") {
		t.Fatalf("redacted diagnostics leaked full local path in %q", redacted)
	}
	if !strings.Contains(redacted, "[REDACTED]") {
		t.Fatalf("redacted diagnostics = %q, want redaction marker", redacted)
	}
}

func TestServiceDiagnosticsLoadsSnapshotSummariesAndHandlesPersistenceFailure(t *testing.T) {
	checkedAt := time.Date(2026, 6, 25, 9, 30, 0, 0, time.UTC)
	store := &memoryDiagnosticsStore{
		snapshot: Snapshot{
			LatestStates: map[SourceName]AccessState{
				SourceAppleMail: StateReady,
				SourceMessages:  StateNeedsFullDiskAccess,
			},
			LastSuccessfulCheck: map[SourceName]time.Time{SourceAppleMail: checkedAt},
		},
		summaries: []Summary{
			{Source: SourceMessages, State: StateNeedsFullDiskAccess, CheckedAt: checkedAt, FailureCategory: "permission_denied", ExpectedPathCategory: "messages_database"},
		},
	}

	outcome, err := Service{Store: store}.Diagnostics(context.Background())
	if err != nil {
		t.Fatalf("Diagnostics() error = %v", err)
	}
	if outcome.PersistedLatestStates[SourceMessages] != StateNeedsFullDiskAccess {
		t.Fatalf("PersistedLatestStates = %#v, want Messages permission state", outcome.PersistedLatestStates)
	}
	if len(outcome.PersistedAccessCheckSummaries) != 1 {
		t.Fatalf("summaries length = %d, want 1", len(outcome.PersistedAccessCheckSummaries))
	}
	if !outcome.LastSuccessfulAccessCheckTime[SourceAppleMail].Equal(checkedAt) {
		t.Fatalf("last success = %v, want %v", outcome.LastSuccessfulAccessCheckTime[SourceAppleMail], checkedAt)
	}

	store.loadErr = errors.New("sqlite unavailable")
	outcome, err = Service{Store: store}.Diagnostics(context.Background())
	if err == nil {
		t.Fatalf("Diagnostics() error = nil, want persistence error")
	}
	if outcome.Crashed || !outcome.RecoverableErrorShown {
		t.Fatalf("failure outcome = %#v, want recoverable non-crashing error", outcome)
	}
}

type memoryDiagnosticsStore struct {
	snapshot  Snapshot
	summaries []Summary
	loadErr   error
	saveErr   error
}

func (s *memoryDiagnosticsStore) SaveAccessResult(context.Context, CheckResult) error {
	return s.saveErr
}

func (s *memoryDiagnosticsStore) LoadAccessSnapshot(context.Context) (Snapshot, error) {
	if s.loadErr != nil {
		return Snapshot{}, s.loadErr
	}
	return s.snapshot, nil
}

func (s *memoryDiagnosticsStore) LoadAccessSummaries(context.Context, int) ([]Summary, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	return s.summaries, nil
}
