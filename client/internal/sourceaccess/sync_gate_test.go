package sourceaccess

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDefaultSyncGateFiltersReadySourcesAndSourceSpecificSkips(t *testing.T) {
	blockedStates := []AccessState{
		StateNeedsFullDiskAccess,
		StateUnsupportedSourceLayout,
		StateTemporarilyUnavailable,
		StateError,
	}

	for _, blockedState := range blockedStates {
		t.Run(string(blockedState), func(t *testing.T) {
			result, err := DefaultSyncGate{}.GateSync(context.Background(), SyncGateRequest{
				Action:      ActionBeforeManualSync,
				SourceOrder: []SourceName{SourceAppleMail, SourceMessages},
				SourceStates: map[SourceName]AccessState{
					SourceAppleMail: StateReady,
					SourceMessages:  blockedState,
				},
			})
			if err != nil {
				t.Fatalf("GateSync() error = %v", err)
			}
			if !slices.Equal(result.ReadySources, []SourceName{SourceAppleMail}) {
				t.Fatalf("ReadySources = %#v, want Apple Mail only", result.ReadySources)
			}
			if result.TopLevelStatus != "Partial access" {
				t.Fatalf("TopLevelStatus = %q, want Partial access", result.TopLevelStatus)
			}
			reason := result.SkippedSources[SourceMessages]
			if !strings.Contains(reason, string(SourceMessages)) || !strings.Contains(reason, string(blockedState)) {
				t.Fatalf("Messages skip reason = %q, want source-specific %q reason", reason, blockedState)
			}
		})
	}
}

func TestDefaultSyncGatePreservesReadySourceOrder(t *testing.T) {
	result, err := DefaultSyncGate{}.GateSync(context.Background(), SyncGateRequest{
		Action:      ActionBeforeScheduled,
		SourceOrder: []SourceName{SourceMessages, SourceAppleMail},
		SourceStates: map[SourceName]AccessState{
			SourceAppleMail: StateReady,
			SourceMessages:  StateReady,
		},
	})
	if err != nil {
		t.Fatalf("GateSync() error = %v", err)
	}
	if !slices.Equal(result.ReadySources, []SourceName{SourceMessages, SourceAppleMail}) {
		t.Fatalf("ReadySources = %#v, want requested source order", result.ReadySources)
	}
}

func TestDefaultSyncGateAllSourcesBlocked(t *testing.T) {
	result, err := DefaultSyncGate{}.GateSync(context.Background(), SyncGateRequest{
		Action:      ActionBeforeManualSync,
		SourceOrder: []SourceName{SourceAppleMail, SourceMessages},
		SourceStates: map[SourceName]AccessState{
			SourceAppleMail: StateNeedsFullDiskAccess,
			SourceMessages:  StateUnsupportedSourceLayout,
		},
	})
	if err != nil {
		t.Fatalf("GateSync() error = %v", err)
	}
	if len(result.ReadySources) != 0 {
		t.Fatalf("ReadySources = %#v, want none", result.ReadySources)
	}
	if len(result.SkippedSources) != 2 {
		t.Fatalf("SkippedSources = %#v, want both sources skipped", result.SkippedSources)
	}
	if result.TopLevelStatus != "Access needed" {
		t.Fatalf("TopLevelStatus = %q, want Access needed", result.TopLevelStatus)
	}
}

func TestServiceRunSyncWithAccessGateRefreshesStaleStateBeforeManualAndScheduledSync(t *testing.T) {
	for _, action := range []Action{ActionBeforeManualSync, ActionBeforeScheduled} {
		t.Run(string(action), func(t *testing.T) {
			checkedAt := time.Date(2026, 6, 25, 12, 30, 0, 0, time.UTC)
			checker := &recordingSyncChecker{result: CheckResult{
				States: map[SourceName]AccessState{
					SourceAppleMail: StateReady,
					SourceMessages:  StateNeedsFullDiskAccess,
				},
				CheckedAt: checkedAt,
			}}
			service := Service{Checker: checker}

			outcome, err := service.RunSyncWithAccessGate(context.Background(), SyncGateRequest{
				Action: action,
				Stale:  true,
				SourceStates: map[SourceName]AccessState{
					SourceAppleMail: StateNeedsFullDiskAccess,
					SourceMessages:  StateNeedsFullDiskAccess,
				},
			})
			if err != nil {
				t.Fatalf("RunSyncWithAccessGate() error = %v", err)
			}
			if len(checker.requests) != 1 || checker.requests[0].Reason != action {
				t.Fatalf("checker requests = %#v, want one %s refresh", checker.requests, action)
			}
			if !outcome.CheckBeforeSync {
				t.Fatalf("CheckBeforeSync = false, want refresh before sync admission")
			}
			if !slices.Equal(outcome.SyncedSources, []SourceName{SourceAppleMail}) {
				t.Fatalf("SyncedSources = %#v, want Apple Mail only", outcome.SyncedSources)
			}
			if outcome.SkippedSources[SourceMessages] == "" {
				t.Fatalf("Messages skip reason missing: %#v", outcome.SkippedSources)
			}
			if outcome.ExtractionWork != 1 || outcome.UploadWork != 1 {
				t.Fatalf("work extraction=%d upload=%d, want ready source work only", outcome.ExtractionWork, outcome.UploadWork)
			}
		})
	}
}

func TestServiceRunSyncWithAccessGateAllBlockedDoesNoExtractionOrUpload(t *testing.T) {
	service := Service{}

	outcome, err := service.RunSyncWithAccessGate(context.Background(), SyncGateRequest{
		Action: ActionBeforeManualSync,
		SourceStates: map[SourceName]AccessState{
			SourceAppleMail: StateNeedsFullDiskAccess,
			SourceMessages:  StateError,
		},
	})
	if err != nil {
		t.Fatalf("RunSyncWithAccessGate() error = %v", err)
	}
	if outcome.TopLevelStatus != "Access needed" {
		t.Fatalf("TopLevelStatus = %q, want Access needed", outcome.TopLevelStatus)
	}
	if outcome.ExtractionWork != 0 || outcome.UploadWork != 0 {
		t.Fatalf("work extraction=%d upload=%d, want none", outcome.ExtractionWork, outcome.UploadWork)
	}
}

func TestServiceRunSyncWithAccessGateReturnsRecoverableRefreshFailure(t *testing.T) {
	service := Service{Checker: &recordingSyncChecker{err: errors.New("probe failed")}}

	outcome, err := service.RunSyncWithAccessGate(context.Background(), SyncGateRequest{
		Action: ActionBeforeManualSync,
		Stale:  true,
	})
	if err == nil {
		t.Fatalf("RunSyncWithAccessGate() error = nil, want refresh error")
	}
	if !outcome.RecoverableErrorShown || outcome.Crashed {
		t.Fatalf("recoverable=%v crashed=%v, want recoverable non-crashing sync preflight", outcome.RecoverableErrorShown, outcome.Crashed)
	}
}

type recordingSyncChecker struct {
	requests []CheckRequest
	result   CheckResult
	err      error
}

func (c *recordingSyncChecker) CheckAccess(_ context.Context, req CheckRequest) (CheckResult, error) {
	c.requests = append(c.requests, req)
	return c.result, c.err
}
