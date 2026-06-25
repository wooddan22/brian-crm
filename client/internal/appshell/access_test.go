package appshell

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/client/internal/sourceaccess"
)

func TestAccessStartupRunsLocalRefreshWithoutMessageWork(t *testing.T) {
	now := time.Date(2026, 6, 25, 9, 0, 0, 0, time.UTC)
	sourceAccess := &recordingSourceAccessService{outcome: sourceaccess.Outcome{
		SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			sourceaccess.SourceMessages:  sourceaccess.StateNeedsFullDiskAccess,
		},
		ProbeResults: map[sourceaccess.SourceName]sourceaccess.ProbeResult{
			sourceaccess.SourceAppleMail: {State: sourceaccess.StateReady, ReadOnlyOpenAttempted: true},
			sourceaccess.SourceMessages:  {State: sourceaccess.StateNeedsFullDiskAccess, ReadOnlyOpenAttempted: true},
		},
	}}
	app := NewApp(Dependencies{SourceAccess: sourceAccess, Clock: fixedClock{at: now}})

	outcome, err := app.HandleAccessStartup(context.Background())
	if err != nil {
		t.Fatalf("HandleAccessStartup() error = %v", err)
	}
	assertSourceAccessReason(t, sourceAccess, sourceaccess.ActionStartup)
	if !outcome.CheckStarted || !outcome.CheckFinished {
		t.Fatalf("startup check started=%v finished=%v, want completed refresh", outcome.CheckStarted, outcome.CheckFinished)
	}
	if outcome.ExtractionWork != 0 || outcome.UploadWork != 0 {
		t.Fatalf("startup did message work extraction=%d upload=%d, want none", outcome.ExtractionWork, outcome.UploadWork)
	}
	if !outcome.VisibleStatusUpdatedAt.Equal(now) {
		t.Fatalf("VisibleStatusUpdatedAt = %s, want %s", outcome.VisibleStatusUpdatedAt, now)
	}
}

func TestCheckAccessBeforePairingUsesNoCloudDependency(t *testing.T) {
	sourceAccess := &recordingSourceAccessService{outcome: sourceaccess.Outcome{
		SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: sourceaccess.StateReady,
			sourceaccess.SourceMessages:  sourceaccess.StateReady,
		},
	}}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.CheckAccess(context.Background())
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	assertSourceAccessReason(t, sourceAccess, sourceaccess.ActionCheckAccess)
	if !outcome.CheckBeforePairing {
		t.Fatalf("CheckBeforePairing = false, want local check before cloud pairing")
	}
	if outcome.CloudConfigRequired || outcome.NetworkCalls != 0 {
		t.Fatalf("cloud required=%v network calls=%d, want no cloud dependency", outcome.CloudConfigRequired, outcome.NetworkCalls)
	}
	if outcome.ExtractionWork != 0 || outcome.UploadWork != 0 {
		t.Fatalf("message work extraction=%d upload=%d, want none", outcome.ExtractionWork, outcome.UploadWork)
	}
}

func TestForegroundAndRetryRefreshProjectFinishedVisibleState(t *testing.T) {
	now := time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name   string
		action sourceaccess.Action
		run    func(context.Context, *App) (sourceaccess.Outcome, error)
	}{
		{name: "foreground", action: sourceaccess.ActionForeground, run: func(ctx context.Context, app *App) (sourceaccess.Outcome, error) {
			return app.RefreshAccessOnForeground(ctx)
		}},
		{name: "retry", action: sourceaccess.ActionRetry, run: func(ctx context.Context, app *App) (sourceaccess.Outcome, error) {
			return app.RetryAccessCheck(ctx)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sourceAccess := &recordingSourceAccessService{outcome: sourceaccess.Outcome{
				SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
					sourceaccess.SourceAppleMail: sourceaccess.StateReady,
					sourceaccess.SourceMessages:  sourceaccess.StateReady,
				},
			}}
			app := NewApp(Dependencies{SourceAccess: sourceAccess, Clock: fixedClock{at: now}})

			outcome, err := tt.run(context.Background(), app)
			if err != nil {
				t.Fatalf("%s refresh error = %v", tt.name, err)
			}
			assertSourceAccessReason(t, sourceAccess, tt.action)
			if !outcome.CheckStarted || !outcome.CheckFinished {
				t.Fatalf("refresh check started=%v finished=%v, want completed refresh", outcome.CheckStarted, outcome.CheckFinished)
			}
			if outcome.SourceStates[sourceaccess.SourceAppleMail] != sourceaccess.StateReady {
				t.Fatalf("Apple Mail state = %q, want Ready", outcome.SourceStates[sourceaccess.SourceAppleMail])
			}
			if outcome.VisibleStatusUpdatedAt.Before(now) {
				t.Fatalf("VisibleStatusUpdatedAt = %s, want at or after %s", outcome.VisibleStatusUpdatedAt, now)
			}
		})
	}
}

func TestRetryFailedPermissionDeniedSetsRestartGuidance(t *testing.T) {
	sourceAccess := &recordingSourceAccessService{outcome: sourceaccess.Outcome{
		SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: sourceaccess.StateNeedsFullDiskAccess,
		},
	}}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.RetryAccessCheck(context.Background())
	if err != nil {
		t.Fatalf("RetryAccessCheck() error = %v", err)
	}
	if outcome.SourceStates[sourceaccess.SourceAppleMail] != sourceaccess.StateNeedsFullDiskAccess {
		t.Fatalf("Apple Mail state = %q, want Needs Full Disk Access", outcome.SourceStates[sourceaccess.SourceAppleMail])
	}
	if !outcome.RestartGuidanceShown {
		t.Fatalf("RestartGuidanceShown = false, want guidance after failed retry")
	}
}

func TestAccessCheckLatencyUsesAppObservedClock(t *testing.T) {
	start := time.Date(2026, 6, 25, 11, 0, 0, 0, time.UTC)
	clock := &sequenceClock{times: []time.Time{start, start.Add(1500 * time.Millisecond)}}
	sourceAccess := &recordingSourceAccessService{outcome: sourceaccess.Outcome{
		SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{sourceaccess.SourceAppleMail: sourceaccess.StateReady},
	}}
	app := NewApp(Dependencies{SourceAccess: sourceAccess, Clock: clock})

	outcome, err := app.CheckAccess(context.Background())
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	if outcome.VisibleUpdateLatency != 1500*time.Millisecond {
		t.Fatalf("VisibleUpdateLatency = %s, want 1.5s", outcome.VisibleUpdateLatency)
	}
	if outcome.VisibleUpdateLatency > 2*time.Second {
		t.Fatalf("VisibleUpdateLatency = %s, want <= 2s", outcome.VisibleUpdateLatency)
	}
}

func TestAccessCheckFailureReturnsRecoverableState(t *testing.T) {
	sourceAccess := &recordingSourceAccessService{err: errors.New("access checker failed")}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.CheckAccess(context.Background())
	if err == nil {
		t.Fatalf("CheckAccess() error = nil, want recoverable access-check error")
	}
	if !outcome.RecoverableErrorShown || outcome.Crashed {
		t.Fatalf("recoverable=%v crashed=%v, want recoverable non-crashing state", outcome.RecoverableErrorShown, outcome.Crashed)
	}
	if !outcome.CheckStarted || !outcome.CheckFinished {
		t.Fatalf("failure check started=%v finished=%v, want completed recoverable state", outcome.CheckStarted, outcome.CheckFinished)
	}
}

type recordingSourceAccessService struct {
	calls   []sourceaccess.CheckRequest
	outcome sourceaccess.Outcome
	err     error
}

func (s *recordingSourceAccessService) CheckAccess(_ context.Context, req sourceaccess.CheckRequest) (sourceaccess.Outcome, error) {
	s.calls = append(s.calls, req)
	return s.outcome, s.err
}

func (s *recordingSourceAccessService) RunSyncWithAccessGate(context.Context, sourceaccess.SyncGateRequest) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

func (s *recordingSourceAccessService) OpenSystemSettings(context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

func assertSourceAccessReason(t *testing.T, service *recordingSourceAccessService, want sourceaccess.Action) {
	t.Helper()
	if len(service.calls) != 1 {
		t.Fatalf("source access calls = %d, want 1", len(service.calls))
	}
	if service.calls[0].Reason != want {
		t.Fatalf("source access reason = %q, want %q", service.calls[0].Reason, want)
	}
}

type sequenceClock struct {
	times []time.Time
}

func (c *sequenceClock) Now() time.Time {
	if len(c.times) == 0 {
		return time.Time{}
	}
	next := c.times[0]
	c.times = c.times[1:]
	return next
}
