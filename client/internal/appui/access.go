package appui

import (
	"context"

	"salesdeal/client/internal/sourceaccess"
)

// AccessShellApp is the source-access surface consumed by Wails-facing access
// checklist controls.
type AccessShellApp interface {
	CheckAccess(context.Context) (sourceaccess.Outcome, error)
	RetryAccessCheck(context.Context) (sourceaccess.Outcome, error)
	OpenFullDiskAccessSettings(context.Context) (sourceaccess.Outcome, error)
	AccessDiagnostics(context.Context) (sourceaccess.Outcome, error)
}

// AccessChecklistViewModel is the presenter contract for per-source access
// state, actions, diagnostics, and accessibility labels.
type AccessChecklistViewModel struct {
	TopLevelStatus       string
	Sources              []AccessSourceRow
	Diagnostics          string
	FallbackInstructions bool
	RecoverableError     bool
}

// AccessSourceRow is the Wails-facing view for one local source row.
type AccessSourceRow struct {
	Source             sourceaccess.SourceName
	State              sourceaccess.AccessState
	Copy               []string
	Actions            []string
	AccessibilityLabel string
}

// RenderAccessChecklist renders the proactive access checklist when the app is
// paired/configured before first sync or when access status is otherwise shown.
func (p Presenter) RenderAccessChecklist(ctx context.Context) (AccessChecklistViewModel, error) {
	return AccessChecklistViewModel{}, sourceaccess.ErrNotImplemented
}

// CheckAccess is the Wails-facing binding for an explicit local access check.
func (p Presenter) CheckAccess(ctx context.Context) (AccessChecklistViewModel, error) {
	return AccessChecklistViewModel{}, sourceaccess.ErrNotImplemented
}

// RetryAccessCheck is the Wails-facing binding used after a user grants access
// outside the app.
func (p Presenter) RetryAccessCheck(ctx context.Context) (AccessChecklistViewModel, error) {
	return AccessChecklistViewModel{}, sourceaccess.ErrNotImplemented
}

// OpenFullDiskAccessSettings is the Wails-facing binding for recovery guidance.
func (p Presenter) OpenFullDiskAccessSettings(ctx context.Context) (AccessChecklistViewModel, error) {
	return AccessChecklistViewModel{}, sourceaccess.ErrNotImplemented
}

// CopyAccessDiagnostics returns sanitized diagnostics suitable for clipboard
// copy and support review.
func (p Presenter) CopyAccessDiagnostics(ctx context.Context) (string, error) {
	return "", sourceaccess.ErrNotImplemented
}
