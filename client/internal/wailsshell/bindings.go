package wailsshell

import (
	"context"
	"errors"
	"regexp"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
)

var bindingTokenPattern = regexp.MustCompile(`(?i)\b(?:[A-Za-z0-9._~+/=]+-[A-Za-z0-9._~+/=-]*token[A-Za-z0-9._~+/=-]*|[A-Za-z0-9._~+/=-]*token[A-Za-z0-9._~+/=]*-[A-Za-z0-9._~+/=-]+)\b`)

// ShellPresenter is the appui presenter surface consumed by the Wails binding.
type ShellPresenter interface {
	Render(context.Context) (appui.ShellViewModel, error)
	SaveAPIURL(context.Context, string) (appui.ShellViewModel, error)
	PairDevice(context.Context, string) (appui.ShellViewModel, error)
	CheckConnection(context.Context) (appui.ShellViewModel, error)
	StartBackgroundSync(context.Context) (appui.ShellViewModel, error)
	StopBackgroundSync(context.Context) (appui.ShellViewModel, error)
	ManualSync(context.Context) (manualsync.Result, error)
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
	return &BoundApp{
		shellPresenter:  options.ShellPresenter,
		accessPresenter: options.AccessPresenter,
		observer:        options.Observer,
	}, nil
}

// Startup renders the initial compact local sync utility state.
func (a *BoundApp) Startup() (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "startup", "appui.Presenter.Render", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.Render(ctx)
	})
}

// SaveAPIURL delegates cloud API URL persistence to the shell presenter.
func (a *BoundApp) SaveAPIURL(rawURL string) (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "save_api_url", "appui.Presenter.SaveAPIURL", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.SaveAPIURL(ctx, rawURL)
	})
}

// PairDevice delegates pairing-code exchange to the shell presenter.
func (a *BoundApp) PairDevice(code string) (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "pair_device", "appui.Presenter.PairDevice", []string{code}, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.PairDevice(ctx, code)
	})
}

// CheckConnection delegates cloud connection checking to the shell presenter.
func (a *BoundApp) CheckConnection() (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "check_connection", "appui.Presenter.CheckConnection", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.CheckConnection(ctx)
	})
}

// StartBackgroundSync delegates background preference enablement.
func (a *BoundApp) StartBackgroundSync() (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "start_background_sync", "appui.Presenter.StartBackgroundSync", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.StartBackgroundSync(ctx)
	})
}

// StopBackgroundSync delegates background preference pausing.
func (a *BoundApp) StopBackgroundSync() (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "stop_background_sync", "appui.Presenter.StopBackgroundSync", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.StopBackgroundSync(ctx)
	})
}

// CheckAccess delegates source-access checks to the access presenter.
func (a *BoundApp) CheckAccess() (appui.AccessChecklistViewModel, error) {
	return a.withAccessPresenter(context.Background(), "check_access", "appui.AccessPresenter.CheckAccess", nil, func(ctx context.Context, presenter AccessPresenter) (appui.AccessChecklistViewModel, error) {
		return presenter.CheckAccess(ctx)
	})
}

// OpenFullDiskAccessSettings delegates recovery guidance to the access presenter.
func (a *BoundApp) OpenFullDiskAccessSettings() (appui.AccessChecklistViewModel, error) {
	return a.withAccessPresenter(context.Background(), "open_full_disk_access_settings", "appui.AccessPresenter.OpenFullDiskAccessSettings", nil, func(ctx context.Context, presenter AccessPresenter) (appui.AccessChecklistViewModel, error) {
		return presenter.OpenFullDiskAccessSettings(ctx)
	})
}

// CopyDiagnostics returns sanitized diagnostics suitable for clipboard copy.
func (a *BoundApp) CopyDiagnostics() (string, error) {
	presenter, err := a.access()
	if err != nil {
		return "", sanitizeBindingError(err, nil)
	}
	a.recordPresenterDelegation("copy_diagnostics", "appui.Presenter.Diagnostics")
	diagnostics, err := presenter.CopyAccessDiagnostics(context.Background())
	return redactBindingText(diagnostics, nil), sanitizeBindingError(err, nil)
}

// Disconnect delegates device disconnect to the shell presenter.
func (a *BoundApp) Disconnect() (appui.ShellViewModel, error) {
	return a.withShellPresenter(context.Background(), "disconnect", "appui.Presenter.Disconnect", nil, func(ctx context.Context, presenter ShellPresenter) (appui.ShellViewModel, error) {
		return presenter.Disconnect(ctx)
	})
}

// ManualSync delegates user-initiated sync to the shell presenter.
func (a *BoundApp) ManualSync() (ManualSyncResult, error) {
	presenter, err := a.shell()
	if err != nil {
		return sanitizeManualSyncResult(manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: err.Error(),
			Rejected:      true,
		}, nil), sanitizeBindingError(err, nil)
	}
	a.recordPresenterDelegation("manual_sync", "appui.Presenter.ManualSync")
	result, err := presenter.ManualSync(context.Background())
	return sanitizeManualSyncResult(result, nil), sanitizeBindingError(err, nil)
}

func (a *BoundApp) withShellPresenter(ctx context.Context, action string, target string, sensitive []string, call func(context.Context, ShellPresenter) (appui.ShellViewModel, error)) (appui.ShellViewModel, error) {
	presenter, err := a.shell()
	if err != nil {
		return recoverableShellViewModel(err.Error(), sensitive), sanitizeBindingError(err, sensitive)
	}
	a.recordPresenterDelegation(action, target)
	vm, err := call(defaultContext(ctx), presenter)
	if err != nil {
		vm = ensureShellRecoverable(vm, err.Error())
	}
	return sanitizeShellViewModel(vm, sensitive), sanitizeBindingError(err, sensitive)
}

func (a *BoundApp) withAccessPresenter(ctx context.Context, action string, target string, sensitive []string, call func(context.Context, AccessPresenter) (appui.AccessChecklistViewModel, error)) (appui.AccessChecklistViewModel, error) {
	presenter, err := a.access()
	if err != nil {
		return recoverableAccessViewModel(err.Error(), sensitive), sanitizeBindingError(err, sensitive)
	}
	a.recordPresenterDelegation(action, target)
	vm, err := call(defaultContext(ctx), presenter)
	if err != nil {
		vm = ensureAccessRecoverable(vm, err.Error())
	}
	return sanitizeAccessViewModel(vm, sensitive), sanitizeBindingError(err, sensitive)
}

func (a *BoundApp) shell() (ShellPresenter, error) {
	if a == nil || a.shellPresenter == nil {
		return nil, errors.New("shell presenter unavailable")
	}
	return a.shellPresenter, nil
}

func (a *BoundApp) access() (AccessPresenter, error) {
	if a == nil || a.accessPresenter == nil {
		return nil, errors.New("access presenter unavailable")
	}
	return a.accessPresenter, nil
}

func (a *BoundApp) recordPresenterDelegation(action string, target string) {
	if a != nil && a.observer != nil {
		a.observer.RecordPresenterDelegation(action, target)
	}
}

func defaultContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func recoverableShellViewModel(message string, sensitive []string) appui.ShellViewModel {
	return sanitizeShellViewModel(appui.ShellViewModel{
		Title: "Local Sync Utility",
		Fields: []appui.Field{
			{ID: "api_url", Label: "Cloud API URL", Editable: true},
			{ID: "pairing_code", Label: "Pairing Code", Secret: true, Editable: true},
			{ID: "connection_state", Label: "Connection State", Value: string(appstate.ConnectionStateRecoverableFailure)},
			{ID: "background_preference", Label: "Background Sync", Value: string(appstate.BackgroundPreferencePaused)},
		},
		Actions: []appshell.Action{
			{ID: "save_api_url", Label: "Save API URL"},
			{ID: "pair_device", Label: "Pair Device"},
			{ID: "check_connection", Label: "Check Connection"},
			{ID: "start_background_sync", Label: "Start Background Sync"},
			{ID: "stop_background_sync", Label: "Stop Background Sync"},
			{ID: "disconnect", Label: "Disconnect"},
		},
		Diagnostics: appshell.Diagnostics{
			ConnectionState:      appstate.ConnectionStateRecoverableFailure,
			LastCheckResult:      appstate.CheckResultError,
			LastSanitizedError:   message,
			BackgroundPreference: appstate.BackgroundPreferencePaused,
		},
	}, sensitive)
}

func recoverableAccessViewModel(message string, sensitive []string) appui.AccessChecklistViewModel {
	return sanitizeAccessViewModel(appui.AccessChecklistViewModel{
		TopLevelStatus:       "Access unavailable",
		Diagnostics:          message,
		RecoverableError:     true,
		FallbackInstructions: true,
		ChecklistShown:       true,
	}, sensitive)
}

func ensureShellRecoverable(vm appui.ShellViewModel, message string) appui.ShellViewModel {
	if vm.Title == "" && len(vm.Fields) == 0 && len(vm.Actions) == 0 {
		return recoverableShellViewModel(message, nil)
	}
	vm.Diagnostics.ConnectionState = appstate.ConnectionStateRecoverableFailure
	vm.Diagnostics.LastCheckResult = appstate.CheckResultError
	if vm.Diagnostics.LastSanitizedError == "" {
		vm.Diagnostics.LastSanitizedError = message
	}
	for i := range vm.Fields {
		if vm.Fields[i].ID == "connection_state" {
			vm.Fields[i].Value = string(appstate.ConnectionStateRecoverableFailure)
		}
	}
	return vm
}

func ensureAccessRecoverable(vm appui.AccessChecklistViewModel, message string) appui.AccessChecklistViewModel {
	if vm.TopLevelStatus == "" && len(vm.Sources) == 0 && vm.Diagnostics == "" {
		return recoverableAccessViewModel(message, nil)
	}
	vm.RecoverableError = true
	if vm.Diagnostics == "" {
		vm.Diagnostics = message
	}
	return vm
}

func sanitizeManualSyncResult(result manualsync.Result, sensitive []string) manualsync.Result {
	result.VisibleStatus = redactBindingText(result.VisibleStatus, sensitive)
	for i := range result.SanitizedDiagnostics {
		result.SanitizedDiagnostics[i] = redactBindingText(result.SanitizedDiagnostics[i], sensitive)
	}
	for i := range result.RecoveryActions {
		result.RecoveryActions[i] = redactBindingText(result.RecoveryActions[i], sensitive)
	}
	result.Progress.Status = redactBindingText(result.Progress.Status, sensitive)
	result.Progress.LatestError = redactBindingText(result.Progress.LatestError, sensitive)
	for i := range result.History.SanitizedErrors {
		result.History.SanitizedErrors[i] = redactBindingText(result.History.SanitizedErrors[i], sensitive)
	}
	return result
}

func sanitizeShellViewModel(vm appui.ShellViewModel, sensitive []string) appui.ShellViewModel {
	vm.Title = redactBindingText(vm.Title, sensitive)
	for i := range vm.Fields {
		vm.Fields[i].ID = redactBindingText(vm.Fields[i].ID, sensitive)
		vm.Fields[i].Label = redactBindingText(vm.Fields[i].Label, sensitive)
		vm.Fields[i].Value = redactBindingText(vm.Fields[i].Value, sensitive)
	}
	for i := range vm.Actions {
		vm.Actions[i].ID = redactBindingText(vm.Actions[i].ID, sensitive)
		vm.Actions[i].Label = redactBindingText(vm.Actions[i].Label, sensitive)
	}
	vm.Diagnostics.APIURL = redactBindingText(vm.Diagnostics.APIURL, sensitive)
	vm.Diagnostics.DeviceName = redactBindingText(vm.Diagnostics.DeviceName, sensitive)
	vm.Diagnostics.AppVersion = redactBindingText(vm.Diagnostics.AppVersion, sensitive)
	vm.Diagnostics.LastSanitizedError = redactBindingText(vm.Diagnostics.LastSanitizedError, sensitive)
	for i := range vm.ForbiddenViews {
		vm.ForbiddenViews[i] = redactBindingText(vm.ForbiddenViews[i], sensitive)
	}
	return vm
}

func sanitizeAccessViewModel(vm appui.AccessChecklistViewModel, sensitive []string) appui.AccessChecklistViewModel {
	vm.TopLevelStatus = redactBindingText(vm.TopLevelStatus, sensitive)
	vm.Diagnostics = redactBindingText(vm.Diagnostics, sensitive)
	for i := range vm.Sources {
		vm.Sources[i].Source = sourceaccess.SourceName(redactBindingText(string(vm.Sources[i].Source), sensitive))
		vm.Sources[i].State = sourceaccess.AccessState(redactBindingText(string(vm.Sources[i].State), sensitive))
		for j := range vm.Sources[i].Copy {
			vm.Sources[i].Copy[j] = redactBindingText(vm.Sources[i].Copy[j], sensitive)
		}
		for j := range vm.Sources[i].Actions {
			vm.Sources[i].Actions[j] = redactBindingText(vm.Sources[i].Actions[j], sensitive)
		}
		vm.Sources[i].AccessibilityLabel = redactBindingText(vm.Sources[i].AccessibilityLabel, sensitive)
	}
	for i := range vm.AccessibilityLabels {
		vm.AccessibilityLabels[i] = redactBindingText(vm.AccessibilityLabels[i], sensitive)
	}
	return vm
}

func sanitizeBindingError(err error, sensitive []string) error {
	if err == nil {
		return nil
	}
	return errors.New(redactBindingText(err.Error(), sensitive))
}

func redactBindingText(text string, sensitive []string) string {
	redacted := sourceaccess.RedactDiagnosticsText(text, sensitive)
	return bindingTokenPattern.ReplaceAllString(redacted, "[REDACTED]")
}
