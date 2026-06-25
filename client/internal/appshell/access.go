package appshell

import (
	"context"

	"salesdeal/client/internal/sourceaccess"
)

// CheckAccess performs a local source access refresh without requiring cloud
// pairing or network configuration.
func (a *App) CheckAccess(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// HandleAccessStartup refreshes Apple Mail and Messages access state during
// native app startup.
func (a *App) HandleAccessStartup(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// RefreshAccessOnForeground refreshes visible source access state after the app
// returns to the foreground.
func (a *App) RefreshAccessOnForeground(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// RetryAccessCheck reruns local probes after a user indicates access was
// granted in System Settings.
func (a *App) RetryAccessCheck(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// OpenFullDiskAccessSettings attempts to open the macOS Full Disk Access pane
// and exposes fallback instructions when direct opening is unavailable.
func (a *App) OpenFullDiskAccessSettings(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// AccessDiagnostics returns sanitized source-access support details.
func (a *App) AccessDiagnostics(ctx context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}

// RunSyncWithAccessGate performs the access preflight used before manual or
// scheduled sync admission.
func (a *App) RunSyncWithAccessGate(ctx context.Context, action sourceaccess.Action) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, sourceaccess.ErrNotImplemented
}
