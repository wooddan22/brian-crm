package appui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"salesdeal/client/internal/sourceaccess"
)

func TestPresenterAccessChecklistRendersProjectedSourceRows(t *testing.T) {
	app := &recordingAccessApp{diagnosticsOutcome: sourceaccess.Outcome{
		PersistedLatestStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			sourceaccess.SourceMessages:  sourceaccess.StateNeedsFullDiskAccess,
		},
	}}

	vm, err := (Presenter{AccessApp: app}).RenderAccessChecklist(context.Background())
	if err != nil {
		t.Fatalf("RenderAccessChecklist() error = %v", err)
	}

	if !slices.Contains(app.calls, "diagnostics") {
		t.Fatalf("calls = %#v, want diagnostics", app.calls)
	}
	if vm.TopLevelStatus != "Partial access" {
		t.Fatalf("TopLevelStatus = %q, want Partial access", vm.TopLevelStatus)
	}
	row := accessRow(t, vm, sourceaccess.SourceMessages)
	if !strings.Contains(strings.Join(row.Copy, "\n"), "Messages data") {
		t.Fatalf("Messages copy = %#v, want source-specific copy", row.Copy)
	}
	if !slices.Contains(row.Actions, "open_system_settings") || !slices.Contains(row.Actions, "retry_access_check") {
		t.Fatalf("Messages actions = %#v, want recovery actions", row.Actions)
	}
	if !slices.Contains(vm.AccessibilityLabels, "Open System Settings for Messages") {
		t.Fatalf("AccessibilityLabels = %#v, missing action label", vm.AccessibilityLabels)
	}
}

func TestPresenterAccessCommandsDelegateAndRenderFastFeedback(t *testing.T) {
	app := &recordingAccessApp{
		checkOutcome: sourceaccess.Outcome{
			SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
				sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			},
			VisibleUpdateLatency: 1500,
		},
		retryOutcome: sourceaccess.Outcome{
			SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
				sourceaccess.SourceAppleMail: sourceaccess.StateNeedsFullDiskAccess,
			},
			RestartGuidanceShown: true,
		},
		settingsOutcome: sourceaccess.Outcome{FallbackInstructionsShown: true},
	}
	presenter := Presenter{AccessApp: app}

	checkVM, err := presenter.CheckAccess(context.Background())
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	if !slices.Contains(app.calls, "check") {
		t.Fatalf("calls = %#v, want check", app.calls)
	}
	if checkVM.VisibleUpdateLatency != 1500 {
		t.Fatalf("VisibleUpdateLatency = %s, want delegated latency", checkVM.VisibleUpdateLatency)
	}

	retryVM, err := presenter.RetryAccessCheck(context.Background())
	if err != nil {
		t.Fatalf("RetryAccessCheck() error = %v", err)
	}
	if !retryVM.RestartGuidance {
		t.Fatalf("RestartGuidance = false, want retry guidance")
	}

	settingsVM, err := presenter.OpenFullDiskAccessSettings(context.Background())
	if err != nil {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v", err)
	}
	if !settingsVM.FallbackInstructions {
		t.Fatalf("FallbackInstructions = false, want manual settings fallback")
	}
}

func TestPresenterCopyAccessDiagnosticsReturnsSanitizedText(t *testing.T) {
	app := &recordingAccessApp{diagnosticsOutcome: sourceaccess.Outcome{
		Diagnostics: "source: Apple Mail\npath: /Users/alice/Library/Mail/V10/MailData/Envelope Index\nAuthorization: Bearer raw-device-token",
	}}

	diagnostics, err := (Presenter{AccessApp: app}).CopyAccessDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("CopyAccessDiagnostics() error = %v", err)
	}
	for _, leaked := range []string{"/Users/alice", "raw-device-token"} {
		if strings.Contains(diagnostics, leaked) {
			t.Fatalf("diagnostics leaked %q: %q", leaked, diagnostics)
		}
	}
}

func TestPresenterAccessRecoverableFailureIsVisible(t *testing.T) {
	app := &recordingAccessApp{
		checkOutcome: sourceaccess.Outcome{RecoverableErrorShown: true},
		err:          errors.New("access check failed for Bearer raw-device-token"),
	}

	vm, err := (Presenter{AccessApp: app}).CheckAccess(context.Background())
	if err == nil {
		t.Fatalf("CheckAccess() error = nil, want delegated recoverable error")
	}
	if !vm.RecoverableError {
		t.Fatalf("RecoverableError = false, want visible recoverable failure")
	}
}

func accessRow(t *testing.T, vm AccessChecklistViewModel, source sourceaccess.SourceName) AccessSourceRow {
	t.Helper()
	for _, row := range vm.Sources {
		if row.Source == source {
			return row
		}
	}
	t.Fatalf("sources = %#v, missing %s", vm.Sources, source)
	return AccessSourceRow{}
}

type recordingAccessApp struct {
	checkOutcome       sourceaccess.Outcome
	retryOutcome       sourceaccess.Outcome
	settingsOutcome    sourceaccess.Outcome
	diagnosticsOutcome sourceaccess.Outcome
	err                error
	calls              []string
}

func (a *recordingAccessApp) CheckAccess(context.Context) (sourceaccess.Outcome, error) {
	a.calls = append(a.calls, "check")
	return a.checkOutcome, a.err
}

func (a *recordingAccessApp) RetryAccessCheck(context.Context) (sourceaccess.Outcome, error) {
	a.calls = append(a.calls, "retry")
	return a.retryOutcome, a.err
}

func (a *recordingAccessApp) OpenFullDiskAccessSettings(context.Context) (sourceaccess.Outcome, error) {
	a.calls = append(a.calls, "settings")
	return a.settingsOutcome, a.err
}

func (a *recordingAccessApp) AccessDiagnostics(context.Context) (sourceaccess.Outcome, error) {
	a.calls = append(a.calls, "diagnostics")
	return a.diagnosticsOutcome, a.err
}
