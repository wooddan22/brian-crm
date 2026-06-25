package appshell

import (
	"context"
	"errors"
	"testing"

	"salesdeal/client/internal/sourceaccess"
)

func TestOpenFullDiskAccessSettingsUsesOnlySettingsOpenerBoundary(t *testing.T) {
	sourceAccess := &recordingRecoverySourceAccessService{
		openOutcome: sourceaccess.Outcome{SettingsPaneOpened: true},
	}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.OpenFullDiskAccessSettings(context.Background())
	if err != nil {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v", err)
	}
	if !outcome.SettingsPaneOpened {
		t.Fatalf("SettingsPaneOpened = false, want opened pane")
	}
	if sourceAccess.openCalls != 1 {
		t.Fatalf("open calls = %d, want 1", sourceAccess.openCalls)
	}
	if len(sourceAccess.calls) != 0 || len(sourceAccess.syncRequests) != 0 {
		t.Fatalf("unexpected recovery side effects check=%d sync=%d, want only settings opener",
			len(sourceAccess.calls), len(sourceAccess.syncRequests))
	}
}

func TestOpenFullDiskAccessSettingsFailureIsRecoverable(t *testing.T) {
	openErr := errors.New("settings unavailable")
	sourceAccess := &recordingRecoverySourceAccessService{
		openOutcome: sourceaccess.Outcome{FallbackInstructionsShown: true},
		openErr:     openErr,
	}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.OpenFullDiskAccessSettings(context.Background())
	if !errors.Is(err, openErr) {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v, want %v", err, openErr)
	}
	if !outcome.RecoverableErrorShown || outcome.Crashed {
		t.Fatalf("recoverable=%v crashed=%v, want recoverable non-crashing state", outcome.RecoverableErrorShown, outcome.Crashed)
	}
	if !outcome.FallbackInstructionsShown {
		t.Fatalf("FallbackInstructionsShown = false, want fallback after opener failure")
	}
}

func TestPermissionRecoveryActionsCallOnlyOpenerOrRetryBoundary(t *testing.T) {
	sourceAccess := &recordingRecoverySourceAccessService{
		openOutcome: sourceaccess.Outcome{SettingsPaneOpened: true},
		checkOutcome: sourceaccess.Outcome{
			SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
				sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			},
		},
	}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	if _, err := app.OpenFullDiskAccessSettings(context.Background()); err != nil {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v", err)
	}
	if _, err := app.RetryAccessCheck(context.Background()); err != nil {
		t.Fatalf("RetryAccessCheck() error = %v", err)
	}

	if sourceAccess.openCalls != 1 {
		t.Fatalf("open calls = %d, want 1", sourceAccess.openCalls)
	}
	if len(sourceAccess.calls) != 1 || sourceAccess.calls[0].Reason != sourceaccess.ActionRetry {
		t.Fatalf("check calls = %#v, want one retry check", sourceAccess.calls)
	}
	if len(sourceAccess.syncRequests) != 0 {
		t.Fatalf("sync requests = %d, want none for permission recovery actions", len(sourceAccess.syncRequests))
	}
}

type recordingRecoverySourceAccessService struct {
	recordingSyncSourceAccessService
	openCalls    int
	openOutcome  sourceaccess.Outcome
	openErr      error
	checkOutcome sourceaccess.Outcome
	checkErr     error
}

func (s *recordingRecoverySourceAccessService) OpenSystemSettings(context.Context) (sourceaccess.Outcome, error) {
	s.openCalls++
	return s.openOutcome, s.openErr
}

func (s *recordingRecoverySourceAccessService) CheckAccess(_ context.Context, req sourceaccess.CheckRequest) (sourceaccess.Outcome, error) {
	s.calls = append(s.calls, req)
	return s.checkOutcome, s.checkErr
}
