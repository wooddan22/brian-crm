package appshell

import (
	"context"
	"time"

	"salesdeal/client/internal/sourceaccess"
)

// SourceAccessService is the local source-access lifecycle seam used by the
// native app facade.
type SourceAccessService interface {
	CheckAccess(context.Context, sourceaccess.CheckRequest) (sourceaccess.Outcome, error)
	OpenSystemSettings(context.Context) (sourceaccess.Outcome, error)
	RunSyncWithAccessGate(context.Context, sourceaccess.SyncGateRequest) (sourceaccess.Outcome, error)
}

type sourceAccessDiagnosticsService interface {
	Diagnostics(context.Context) (sourceaccess.Outcome, error)
}

// CheckAccess performs a local source access refresh without requiring cloud
// pairing or network configuration.
func (a *App) CheckAccess(ctx context.Context) (sourceaccess.Outcome, error) {
	return a.runAccessRefresh(ctx, sourceaccess.ActionCheckAccess)
}

// HandleAccessStartup refreshes Apple Mail and Messages access state during
// native app startup.
func (a *App) HandleAccessStartup(ctx context.Context) (sourceaccess.Outcome, error) {
	return a.runAccessRefresh(ctx, sourceaccess.ActionStartup)
}

// RefreshAccessOnForeground refreshes visible source access state after the app
// returns to the foreground.
func (a *App) RefreshAccessOnForeground(ctx context.Context) (sourceaccess.Outcome, error) {
	return a.runAccessRefresh(ctx, sourceaccess.ActionForeground)
}

// RetryAccessCheck reruns local probes after a user indicates access was
// granted in System Settings.
func (a *App) RetryAccessCheck(ctx context.Context) (sourceaccess.Outcome, error) {
	return a.runAccessRefresh(ctx, sourceaccess.ActionRetry)
}

// OpenFullDiskAccessSettings attempts to open the macOS Full Disk Access pane
// and exposes fallback instructions when direct opening is unavailable.
func (a *App) OpenFullDiskAccessSettings(ctx context.Context) (sourceaccess.Outcome, error) {
	outcome, err := a.sourceAccessService().OpenSystemSettings(ctx)
	if err != nil {
		outcome.RecoverableErrorShown = true
		outcome.Crashed = false
		if !outcome.FallbackInstructionsShown {
			outcome.FallbackInstructionsShown = true
		}
	}
	return outcome, err
}

// AccessDiagnostics returns sanitized source-access support details.
func (a *App) AccessDiagnostics(ctx context.Context) (sourceaccess.Outcome, error) {
	diagnosticsService, ok := a.sourceAccessService().(sourceAccessDiagnosticsService)
	if !ok {
		return sourceaccess.Outcome{RecoverableErrorShown: true, Crashed: false}, sourceaccess.ErrNotImplemented
	}
	outcome, err := diagnosticsService.Diagnostics(ctx)
	if err != nil {
		outcome.RecoverableErrorShown = true
		outcome.Crashed = false
	}
	return outcome, err
}

// RunSyncWithAccessGate performs the access preflight used before manual or
// scheduled sync admission.
func (a *App) RunSyncWithAccessGate(ctx context.Context, action sourceaccess.Action) (sourceaccess.Outcome, error) {
	outcome, err := a.sourceAccessService().RunSyncWithAccessGate(ctx, sourceaccess.SyncGateRequest{
		Action: action,
		Stale:  true,
	})
	if !outcome.CheckBeforeSync {
		outcome.CheckBeforeSync = true
	}
	if err != nil {
		outcome.RecoverableErrorShown = true
		outcome.Crashed = false
	}
	return outcome, err
}

func (a *App) runAccessRefresh(ctx context.Context, action sourceaccess.Action) (sourceaccess.Outcome, error) {
	startedAt := a.now()
	outcome, err := a.sourceAccessService().CheckAccess(ctx, sourceaccess.CheckRequest{
		Reason: action,
		Now:    startedAt,
	})
	finishedAt := a.now()
	outcome.CheckStarted = true
	outcome.CheckFinished = true
	if outcome.VisibleStatusUpdatedAt.IsZero() {
		outcome.VisibleStatusUpdatedAt = finishedAt
	}
	if outcome.VisibleUpdateLatency == 0 {
		outcome.VisibleUpdateLatency = nonNegativeDuration(finishedAt.Sub(startedAt))
	}
	if action == sourceaccess.ActionCheckAccess {
		outcome.CheckBeforePairing = true
		outcome.CloudConfigRequired = false
	}
	if action == sourceaccess.ActionRetry && hasAccessDeniedState(outcome.SourceStates) {
		outcome.RestartGuidanceShown = true
	}
	if err != nil {
		outcome.RecoverableErrorShown = true
		outcome.Crashed = false
	}
	return outcome, err
}

func (a *App) sourceAccessService() SourceAccessService {
	if a.deps.SourceAccess != nil {
		return a.deps.SourceAccess
	}
	return sourceaccess.Service{SettingsOpener: sourceaccess.NewDefaultSettingsOpener()}
}

func hasAccessDeniedState(states map[sourceaccess.SourceName]sourceaccess.AccessState) bool {
	for _, state := range states {
		if state == sourceaccess.StateNeedsFullDiskAccess {
			return true
		}
	}
	return false
}

func nonNegativeDuration(value time.Duration) time.Duration {
	if value < 0 {
		return 0
	}
	return value
}
