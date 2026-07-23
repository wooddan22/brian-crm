package manualsync

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"salesdeal/client/internal/syncengine"
)

func TestCommandReadinessGatesBlockBeforeRunAdmission(t *testing.T) {
	tests := []struct {
		name    string
		request Request
		blocker Blocker
	}{
		{
			name: "missing api url",
			request: Request{
				DeviceToken:      "raw-device-token",
				SourceAccess:     AccessReady,
				CurrentWatermark: "cursor-123",
			},
			blocker: BlockerMissingAPIURL,
		},
		{
			name: "missing device token",
			request: Request{
				APIURL:           "https://crm.example.test",
				SourceAccess:     AccessReady,
				CurrentWatermark: "cursor-123",
			},
			blocker: BlockerMissingPairingToken,
		},
		{
			name: "missing full disk access",
			request: Request{
				APIURL:           "https://crm.example.test",
				DeviceToken:      "raw-device-token",
				SourceAccess:     AccessMissingFullDiskAccess,
				CurrentWatermark: "cursor-123",
			},
			blocker: BlockerSourceAccess,
		},
		{
			name: "unsupported apple mail layout",
			request: Request{
				APIURL:           "https://crm.example.test",
				DeviceToken:      "raw-device-token",
				SourceAccess:     AccessUnsupportedLayout,
				CurrentWatermark: "cursor-123",
			},
			blocker: BlockerSourceAccess,
		},
		{
			name: "active run",
			request: Request{
				APIURL:           "https://crm.example.test",
				DeviceToken:      "raw-device-token",
				SourceAccess:     AccessReady,
				ActiveRun:        true,
				CurrentWatermark: "cursor-123",
			},
			blocker: BlockerActiveRun,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			coordinator := &recordingManualSyncCoordinator{}
			source := &recordingManualSyncSource{}
			command := NewCommand(CommandDependencies{
				Readiness:    DefaultReadinessChecker{},
				Coordinator:  coordinator,
				SourceRunner: source,
			})

			result, err := command.Run(context.Background(), tt.request)
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			if result.Status != StatusBlocked && result.Status != StatusSourceAccessRecovery && result.Status != StatusAlreadyRunning {
				t.Fatalf("status = %q, want blocked/readiness status", result.Status)
			}
			if !slices.Contains(result.Blockers, tt.blocker) {
				t.Fatalf("blockers = %#v, missing %q", result.Blockers, tt.blocker)
			}
			if result.CurrentWatermark != "cursor-123" {
				t.Fatalf("watermark = %q, want unchanged cursor-123", result.CurrentWatermark)
			}
			if coordinator.startCalls != 0 {
				t.Fatalf("coordinator StartRun calls = %d, want 0 before readiness passes", coordinator.startCalls)
			}
			if source.runCalls != 0 {
				t.Fatalf("source RunSource calls = %d, want 0 on blocked path", source.runCalls)
			}
		})
	}
}

func TestCommandSourceAccessRecoveryUsesSanitizedDiagnostics(t *testing.T) {
	command := NewCommand(CommandDependencies{Readiness: DefaultReadinessChecker{}})

	result, err := command.Run(context.Background(), Request{
		APIURL:           "https://crm.example.test",
		DeviceToken:      "raw-device-token",
		SourceAccess:     AccessMissingFullDiskAccess,
		CurrentWatermark: "cursor-456",
		DiagnosticInputs: []string{
			"/Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
			"Authorization: Bearer raw-device-token",
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Status != StatusSourceAccessRecovery {
		t.Fatalf("status = %q, want source-access recovery", result.Status)
	}
	if len(result.RecoveryActions) == 0 {
		t.Fatalf("recovery actions empty")
	}
	if len(result.SanitizedDiagnostics) == 0 {
		t.Fatalf("diagnostics empty")
	}
	for _, diagnostic := range result.SanitizedDiagnostics {
		for _, forbidden := range []string{"raw-device-token", "/Users/daniel", "Envelope Index.sqlite", "Authorization"} {
			if strings.Contains(diagnostic, forbidden) {
				t.Fatalf("diagnostic %q contains forbidden %q", diagnostic, forbidden)
			}
		}
	}
}

func TestCommandCoordinatorAlreadyRunningRejectsWithoutInvokingSource(t *testing.T) {
	coordinator := &recordingManualSyncCoordinator{
		result: syncengine.RunResult{
			Outcome:       syncengine.OutcomeAlreadyRunning,
			Rejected:      true,
			VisibleStatus: syncengine.VisibleAlreadyRunning,
		},
	}
	source := &recordingManualSyncSource{}
	command := NewCommand(CommandDependencies{
		Readiness:    DefaultReadinessChecker{},
		Coordinator:  coordinator,
		SourceRunner: source,
	})

	result, err := command.Run(context.Background(), Request{
		APIURL:           "https://crm.example.test",
		DeviceToken:      "raw-device-token",
		SourceAccess:     AccessReady,
		CurrentWatermark: "cursor-789",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if result.Status != StatusAlreadyRunning || !result.Rejected {
		t.Fatalf("result = %#v, want already-running rejection", result)
	}
	if source.runCalls != 0 {
		t.Fatalf("source RunSource calls = %d, want 0 for active-run rejection", source.runCalls)
	}
	if !reflect.DeepEqual(coordinator.lastRequest.Sources, []syncengine.SourceRunner{source}) {
		t.Fatalf("run sources = %#v, want injected Apple Mail source", coordinator.lastRequest.Sources)
	}
}

type recordingManualSyncCoordinator struct {
	startCalls  int
	lastRequest syncengine.RunRequest
	result      syncengine.RunResult
}

func (c *recordingManualSyncCoordinator) StartRun(_ context.Context, req syncengine.RunRequest) (syncengine.RunResult, error) {
	c.startCalls++
	c.lastRequest = req
	if c.result.Outcome != "" || c.result.Rejected {
		return c.result, nil
	}
	return syncengine.RunResult{Outcome: syncengine.OutcomeSucceeded, Trigger: req.Trigger}, nil
}

func (c *recordingManualSyncCoordinator) Status(context.Context) (syncengine.StatusSnapshot, error) {
	return syncengine.StatusSnapshot{}, nil
}

func (c *recordingManualSyncCoordinator) Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error) {
	return syncengine.DiagnosticsSnapshot{}, nil
}

type recordingManualSyncSource struct {
	runCalls int
}

func (s *recordingManualSyncSource) Name() syncengine.SourceName {
	return syncengine.SourceAppleMail
}

func (s *recordingManualSyncSource) RunSource(context.Context, syncengine.SourceRunRequest) (syncengine.SourceRunResult, error) {
	s.runCalls++
	return syncengine.SourceRunResult{}, nil
}
