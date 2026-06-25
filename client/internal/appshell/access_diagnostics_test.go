package appshell

import (
	"context"
	"errors"
	"testing"

	"salesdeal/client/internal/sourceaccess"
)

func TestAccessDiagnosticsDelegatesToSourceAccessService(t *testing.T) {
	sourceAccess := &recordingDiagnosticsSourceAccessService{
		diagnosticsOutcome: sourceaccess.Outcome{
			Diagnostics: "source access diagnostics\nsource: Apple Mail\nstate: Ready",
		},
	}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.AccessDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("AccessDiagnostics() error = %v", err)
	}
	if !sourceAccess.diagnosticsCalled {
		t.Fatalf("diagnostics service was not called")
	}
	if outcome.Diagnostics == "" {
		t.Fatalf("Diagnostics empty, want delegated diagnostics")
	}
}

func TestAccessDiagnosticsFailureIsRecoverable(t *testing.T) {
	sourceAccess := &recordingDiagnosticsSourceAccessService{
		diagnosticsErr: errors.New("sqlite write failed"),
	}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.AccessDiagnostics(context.Background())
	if err == nil {
		t.Fatalf("AccessDiagnostics() error = nil, want delegated diagnostics error")
	}
	if !outcome.RecoverableErrorShown || outcome.Crashed {
		t.Fatalf("outcome = %#v, want recoverable non-crashing diagnostics failure", outcome)
	}
}

type recordingDiagnosticsSourceAccessService struct {
	recordingSourceAccessService
	diagnosticsOutcome sourceaccess.Outcome
	diagnosticsErr     error
	diagnosticsCalled  bool
}

func (s *recordingDiagnosticsSourceAccessService) Diagnostics(context.Context) (sourceaccess.Outcome, error) {
	s.diagnosticsCalled = true
	return s.diagnosticsOutcome, s.diagnosticsErr
}
