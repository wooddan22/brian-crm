package appui

import (
	"context"
	"errors"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/manualsync"
)

// ShellApp is the app facade surface consumed by native shell bindings.
type ShellApp interface {
	LoadStartupView(ctx context.Context) (appshell.ViewModel, error)
	SaveAPIURL(ctx context.Context, rawURL string) (appshell.ViewModel, error)
	PairDevice(ctx context.Context, code string) (appshell.ViewModel, error)
	CheckConnection(ctx context.Context) (appshell.ViewModel, error)
	StartBackgroundSync(ctx context.Context) (appshell.ViewModel, error)
	StopBackgroundSync(ctx context.Context) (appshell.ViewModel, error)
	ManualSync(ctx context.Context) (manualsync.Result, error)
	Disconnect(ctx context.Context) (appshell.ViewModel, error)
}

// Presenter maps app facade state to the compact utility shell. It must not
// expose CRM dashboard, deal, customer, conversation, username/password, or
// Cognito login surfaces.
type Presenter struct {
	App       ShellApp
	AccessApp AccessShellApp
}

// ShellViewModel is the native UI contract for the utility shell.
type ShellViewModel struct {
	Title          string
	Fields         []Field
	Actions        []appshell.Action
	Diagnostics    appshell.Diagnostics
	ForbiddenViews []string
}

// Field is an editable or read-only utility-shell field.
type Field struct {
	ID       string
	Label    string
	Value    string
	Secret   bool
	Editable bool
}

// Render returns the native shell view model for Wails bindings.
func (p Presenter) Render(ctx context.Context) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.LoadStartupView(ctx)
	return shellViewModelFrom(vm), err
}

// SaveAPIURL is the Wails-facing binding for the API URL setting.
func (p Presenter) SaveAPIURL(ctx context.Context, rawURL string) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.SaveAPIURL(ctx, rawURL)
	return shellViewModelFrom(vm), err
}

// PairDevice is the Wails-facing binding for web-generated pairing codes.
func (p Presenter) PairDevice(ctx context.Context, code string) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.PairDevice(ctx, code)
	return shellViewModelFrom(vm), err
}

// CheckConnection is the Wails-facing binding for the manual connection check.
func (p Presenter) CheckConnection(ctx context.Context) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.CheckConnection(ctx)
	return shellViewModelFrom(vm), err
}

// StartBackgroundSync is the Wails-facing binding for saving enabled intent.
func (p Presenter) StartBackgroundSync(ctx context.Context) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.StartBackgroundSync(ctx)
	return shellViewModelFrom(vm), err
}

// StopBackgroundSync is the Wails-facing binding for saving paused intent.
func (p Presenter) StopBackgroundSync(ctx context.Context) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.StopBackgroundSync(ctx)
	return shellViewModelFrom(vm), err
}

// ManualSync is the Wails-facing binding for user-initiated Apple Mail sync.
func (p Presenter) ManualSync(ctx context.Context) (manualsync.Result, error) {
	if p.App == nil {
		return manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: "app facade unavailable",
			Rejected:      true,
		}, errors.New("app facade unavailable")
	}
	return p.App.ManualSync(ctx)
}

// Disconnect is the Wails-facing binding for best-effort revoke and local logout.
func (p Presenter) Disconnect(ctx context.Context) (ShellViewModel, error) {
	if p.App == nil {
		return recoverableShell("app facade unavailable"), errors.New("app facade unavailable")
	}
	vm, err := p.App.Disconnect(ctx)
	return shellViewModelFrom(vm), err
}

func shellViewModelFrom(vm appshell.ViewModel) ShellViewModel {
	diagnostics := vm.Diagnostics
	if diagnostics.ConnectionState == "" {
		diagnostics.ConnectionState = vm.ConnectionState
	}
	if diagnostics.BackgroundPreference == "" {
		diagnostics.BackgroundPreference = vm.BackgroundPreference
	}
	return ShellViewModel{
		Title: "Local Sync Utility",
		Fields: []Field{
			{ID: "api_url", Label: "Cloud API URL", Value: vm.APIURL, Editable: true},
			{ID: "pairing_code", Label: "Pairing Code", Secret: true, Editable: true},
			{ID: "connection_state", Label: "Connection State", Value: string(vm.ConnectionState)},
			{ID: "background_preference", Label: "Background Sync", Value: string(vm.BackgroundPreference)},
		},
		Actions:     shellActions(vm.Actions),
		Diagnostics: diagnostics,
	}
}

func shellActions(facadeActions []appshell.Action) []appshell.Action {
	actions := []appshell.Action{
		{ID: "save_api_url", Label: "Save API URL"},
		{ID: "pair_device", Label: "Pair Device"},
		{ID: "check_connection", Label: "Check Connection"},
		{ID: "disconnect", Label: "Disconnect"},
	}
	seen := make(map[string]bool, len(actions)+len(facadeActions))
	for _, action := range actions {
		seen[action.ID] = true
	}
	for _, action := range facadeActions {
		if action.ID == "" || seen[action.ID] {
			continue
		}
		actions = append(actions, action)
		seen[action.ID] = true
	}
	return actions
}

func recoverableShell(message string) ShellViewModel {
	return shellViewModelFrom(appshell.ViewModel{
		ConnectionState:      appstate.ConnectionStateRecoverableFailure,
		BackgroundPreference: appstate.BackgroundPreferencePaused,
		Diagnostics: appshell.Diagnostics{
			ConnectionState:      appstate.ConnectionStateRecoverableFailure,
			LastCheckResult:      appstate.CheckResultError,
			LastSanitizedError:   message,
			BackgroundPreference: appstate.BackgroundPreferencePaused,
		},
	})
}
