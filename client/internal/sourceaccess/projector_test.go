package sourceaccess

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestDefaultProjectorShowsChecklistStatusCopyActionsAndLabels(t *testing.T) {
	outcome, err := DefaultProjector{}.Project(context.Background(), ProjectRequest{
		Configured: true,
		Paired:     true,
		FirstSync:  true,
		States: map[SourceName]AccessState{
			SourceAppleMail: StateReady,
			SourceMessages:  StateNeedsFullDiskAccess,
		},
	})
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}

	if !outcome.ChecklistShown {
		t.Fatalf("ChecklistShown = false, want proactive checklist")
	}
	if outcome.TopLevelStatus != "Partial access" {
		t.Fatalf("TopLevelStatus = %q, want Partial access", outcome.TopLevelStatus)
	}
	assertProjectedCopyContains(t, outcome, SourceMessages, "Messages data")
	assertProjectedCopyContains(t, outcome, SourceMessages, "Full Disk Access")
	assertProjectedAction(t, outcome, SourceMessages, "open_system_settings")
	assertProjectedAction(t, outcome, SourceMessages, "retry_access_check")
	assertProjectedLabel(t, outcome, "Messages access state")
	assertProjectedLabel(t, outcome, "Open System Settings for Messages")
	assertProjectedLabel(t, outcome, "Retry Messages access check")
}

func TestDefaultProjectorDistinguishesSourceSpecificPermissionCopy(t *testing.T) {
	tests := []struct {
		source SourceName
		want   []string
	}{
		{source: SourceAppleMail, want: []string{"Apple Mail", "Mail data", "Full Disk Access"}},
		{source: SourceMessages, want: []string{"Messages", "Messages data", "Full Disk Access"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.source), func(t *testing.T) {
			outcome, err := DefaultProjector{}.Project(context.Background(), ProjectRequest{
				States: map[SourceName]AccessState{tt.source: StateNeedsFullDiskAccess},
			})
			if err != nil {
				t.Fatalf("Project() error = %v", err)
			}
			for _, want := range tt.want {
				assertProjectedCopyContains(t, outcome, tt.source, want)
			}
			assertProjectedAction(t, outcome, tt.source, "open_system_settings")
			assertProjectedAction(t, outcome, tt.source, "retry_access_check")
		})
	}
}

func TestDefaultProjectorStateSpecificCopyAndActions(t *testing.T) {
	tests := []struct {
		name       string
		state      AccessState
		wantCopy   string
		wantAction string
	}{
		{name: "neutral unavailable", state: StateSourceDataUnavailable, wantCopy: "not set up"},
		{name: "unsupported", state: StateUnsupportedSourceLayout, wantCopy: "not supported yet", wantAction: "copy_diagnostics"},
		{name: "temporary", state: StateTemporarilyUnavailable, wantCopy: "retry later", wantAction: "retry_access_check"},
		{name: "error", state: StateError, wantCopy: "access check hit an error", wantAction: "copy_diagnostics"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome, err := DefaultProjector{}.Project(context.Background(), ProjectRequest{
				States: map[SourceName]AccessState{SourceAppleMail: tt.state},
			})
			if err != nil {
				t.Fatalf("Project() error = %v", err)
			}
			assertProjectedCopyContains(t, outcome, SourceAppleMail, tt.wantCopy)
			if tt.wantAction != "" {
				assertProjectedAction(t, outcome, SourceAppleMail, tt.wantAction)
			}
			if tt.state == StateSourceDataUnavailable && strings.Contains(strings.ToLower(strings.Join(outcome.VisibleCopy[SourceAppleMail], " ")), "error") {
				t.Fatalf("unavailable copy framed as error: %#v", outcome.VisibleCopy[SourceAppleMail])
			}
		})
	}
}

func TestDefaultProjectorSanitizesDiagnosticsAndShowsRecoverableFallbacks(t *testing.T) {
	outcome, err := DefaultProjector{}.Project(context.Background(), ProjectRequest{
		States: map[SourceName]AccessState{SourceMessages: StateError},
		Diagnostics: strings.Join([]string{
			"source: Messages",
			"state: Error",
			"path: /Users/alice/Library/Messages/chat.db",
			"token: Bearer raw-device-token",
		}, "\n"),
		SettingsOpen: SettingsOpenResult{FallbackInstructionsShown: true},
		Recoverable:  true,
	})
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	if !outcome.FallbackInstructionsShown {
		t.Fatalf("FallbackInstructionsShown = false, want manual settings guidance")
	}
	if !outcome.RecoverableErrorShown {
		t.Fatalf("RecoverableErrorShown = false, want recoverable error surface")
	}
	for _, leaked := range []string{"/Users/alice", "raw-device-token"} {
		if strings.Contains(outcome.Diagnostics, leaked) {
			t.Fatalf("diagnostics leaked %q: %q", leaked, outcome.Diagnostics)
		}
	}
	assertProjectedLabel(t, outcome, "Copy Messages diagnostics")
}

func assertProjectedCopyContains(t *testing.T, outcome Outcome, source SourceName, want string) {
	t.Helper()
	if !strings.Contains(strings.Join(outcome.VisibleCopy[source], "\n"), want) {
		t.Fatalf("%s copy = %#v, missing %q", source, outcome.VisibleCopy[source], want)
	}
}

func assertProjectedAction(t *testing.T, outcome Outcome, source SourceName, want string) {
	t.Helper()
	if !slices.Contains(outcome.SourceActions[source], want) {
		t.Fatalf("%s actions = %#v, missing %q", source, outcome.SourceActions[source], want)
	}
}

func assertProjectedLabel(t *testing.T, outcome Outcome, want string) {
	t.Helper()
	if !slices.Contains(outcome.AccessibilityLabels, want) {
		t.Fatalf("AccessibilityLabels = %#v, missing %q", outcome.AccessibilityLabels, want)
	}
}
