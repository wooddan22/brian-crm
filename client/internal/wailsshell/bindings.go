package wailsshell

import (
	"context"

	"salesdeal/client/internal/appui"
)

// ShellPresenter is the appui presenter surface consumed by the Wails binding.
type ShellPresenter interface {
	Render(context.Context) (appui.ShellViewModel, error)
	SaveAPIURL(context.Context, string) (appui.ShellViewModel, error)
	PairDevice(context.Context, string) (appui.ShellViewModel, error)
	CheckConnection(context.Context) (appui.ShellViewModel, error)
	StartBackgroundSync(context.Context) (appui.ShellViewModel, error)
	StopBackgroundSync(context.Context) (appui.ShellViewModel, error)
	Disconnect(context.Context) (appui.ShellViewModel, error)
}

// AccessPresenter is the appui access surface consumed by the Wails binding.
type AccessPresenter interface {
	CheckAccess(context.Context) (appui.AccessChecklistViewModel, error)
	OpenFullDiskAccessSettings(context.Context) (appui.AccessChecklistViewModel, error)
	CopyAccessDiagnostics(context.Context) (string, error)
}

// DelegationObserver records whether a bound action delegated to a presenter
// seam or bypassed the presenter. It is only for tests and acceptance probes.
type DelegationObserver interface {
	RecordPresenterDelegation(action string, target string)
	RecordDirectUtilityAction(action string)
}

// BindingOptions injects the presenter seams and optional test observer for the
// Wails-bound desktop app object.
type BindingOptions struct {
	ShellPresenter  ShellPresenter
	AccessPresenter AccessPresenter
	Observer        DelegationObserver
}

// BoundApp is the object exported to Wails. Each public method must delegate to
// appui.Presenter or appui access presenter methods and return sanitized state.
type BoundApp struct {
	shellPresenter  ShellPresenter
	accessPresenter AccessPresenter
	observer        DelegationObserver
}

// NewBoundApp creates the Wails-bound app object from presenter seams.
func NewBoundApp(options BindingOptions) (*BoundApp, error) {
	return nil, ErrNotImplemented
}

// Startup renders the initial compact local sync utility state.
func (a *BoundApp) Startup(ctx context.Context) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// SaveAPIURL delegates cloud API URL persistence to the shell presenter.
func (a *BoundApp) SaveAPIURL(ctx context.Context, rawURL string) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// PairDevice delegates pairing-code exchange to the shell presenter.
func (a *BoundApp) PairDevice(ctx context.Context, code string) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// CheckConnection delegates cloud connection checking to the shell presenter.
func (a *BoundApp) CheckConnection(ctx context.Context) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// StartBackgroundSync delegates background preference enablement.
func (a *BoundApp) StartBackgroundSync(ctx context.Context) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// StopBackgroundSync delegates background preference pausing.
func (a *BoundApp) StopBackgroundSync(ctx context.Context) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// CheckAccess delegates source-access checks to the access presenter.
func (a *BoundApp) CheckAccess(ctx context.Context) (appui.AccessChecklistViewModel, error) {
	return appui.AccessChecklistViewModel{}, ErrNotImplemented
}

// OpenFullDiskAccessSettings delegates recovery guidance to the access presenter.
func (a *BoundApp) OpenFullDiskAccessSettings(ctx context.Context) (appui.AccessChecklistViewModel, error) {
	return appui.AccessChecklistViewModel{}, ErrNotImplemented
}

// CopyDiagnostics returns sanitized diagnostics suitable for clipboard copy.
func (a *BoundApp) CopyDiagnostics(ctx context.Context) (string, error) {
	return "", ErrNotImplemented
}

// Disconnect delegates device disconnect to the shell presenter.
func (a *BoundApp) Disconnect(ctx context.Context) (appui.ShellViewModel, error) {
	return appui.ShellViewModel{}, ErrNotImplemented
}

// ManualSync returns a visible non-executing scaffold result.
func (a *BoundApp) ManualSync(ctx context.Context) (ManualSyncResult, error) {
	return ManualSyncResult{}, ErrNotImplemented
}
