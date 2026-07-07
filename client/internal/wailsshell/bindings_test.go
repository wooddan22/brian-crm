package wailsshell

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
)

func TestBoundAppPresenterActionsDelegate(t *testing.T) {
	tests := []struct {
		name           string
		run            func(*BoundApp) error
		wantShellCall  string
		wantAccessCall string
		wantDelegation string
	}{
		{
			name: "startup",
			run: func(app *BoundApp) error {
				_, err := app.Startup()
				return err
			},
			wantShellCall:  "render",
			wantDelegation: "appui.Presenter.Render",
		},
		{
			name: "save api url",
			run: func(app *BoundApp) error {
				_, err := app.SaveAPIURL("https://crm.example.test")
				return err
			},
			wantShellCall:  "save:https://crm.example.test",
			wantDelegation: "appui.Presenter.SaveAPIURL",
		},
		{
			name: "pair device",
			run: func(app *BoundApp) error {
				_, err := app.PairDevice("PAIR-123456")
				return err
			},
			wantShellCall:  "pair:PAIR-123456",
			wantDelegation: "appui.Presenter.PairDevice",
		},
		{
			name: "check connection",
			run: func(app *BoundApp) error {
				_, err := app.CheckConnection()
				return err
			},
			wantShellCall:  "check",
			wantDelegation: "appui.Presenter.CheckConnection",
		},
		{
			name: "start background sync",
			run: func(app *BoundApp) error {
				_, err := app.StartBackgroundSync()
				return err
			},
			wantShellCall:  "start",
			wantDelegation: "appui.Presenter.StartBackgroundSync",
		},
		{
			name: "stop background sync",
			run: func(app *BoundApp) error {
				_, err := app.StopBackgroundSync()
				return err
			},
			wantShellCall:  "stop",
			wantDelegation: "appui.Presenter.StopBackgroundSync",
		},
		{
			name: "manual sync",
			run: func(app *BoundApp) error {
				_, err := app.ManualSync()
				return err
			},
			wantShellCall:  "manual_sync",
			wantDelegation: "appui.Presenter.ManualSync",
		},
		{
			name: "check access",
			run: func(app *BoundApp) error {
				_, err := app.CheckAccess()
				return err
			},
			wantAccessCall: "check",
			wantDelegation: "appui.AccessPresenter.CheckAccess",
		},
		{
			name: "open full disk access settings",
			run: func(app *BoundApp) error {
				_, err := app.OpenFullDiskAccessSettings()
				return err
			},
			wantAccessCall: "settings",
			wantDelegation: "appui.AccessPresenter.OpenFullDiskAccessSettings",
		},
		{
			name: "copy diagnostics",
			run: func(app *BoundApp) error {
				_, err := app.CopyDiagnostics()
				return err
			},
			wantAccessCall: "diagnostics",
			wantDelegation: "appui.Presenter.Diagnostics",
		},
		{
			name: "disconnect",
			run: func(app *BoundApp) error {
				_, err := app.Disconnect()
				return err
			},
			wantShellCall:  "disconnect",
			wantDelegation: "appui.Presenter.Disconnect",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := &bindingShellPresenter{vm: shellVM("ready")}
			access := &bindingAccessPresenter{vm: accessVM("ready"), diagnostics: "source access diagnostics"}
			observer := &recordingBindingObserver{}
			app, err := NewBoundApp(BindingOptions{
				ShellPresenter:  shell,
				AccessPresenter: access,
				Observer:        observer,
			})
			if err != nil {
				t.Fatalf("NewBoundApp() error = %v", err)
			}

			if err := tt.run(app); err != nil {
				t.Fatalf("bound action error = %v", err)
			}

			if tt.wantShellCall != "" && !slices.Contains(shell.calls, tt.wantShellCall) {
				t.Fatalf("shell calls = %#v, missing %q", shell.calls, tt.wantShellCall)
			}
			if tt.wantAccessCall != "" && !slices.Contains(access.calls, tt.wantAccessCall) {
				t.Fatalf("access calls = %#v, missing %q", access.calls, tt.wantAccessCall)
			}
			if !slices.Contains(observer.presenterDelegations, tt.wantDelegation) {
				t.Fatalf("delegations = %#v, missing %q", observer.presenterDelegations, tt.wantDelegation)
			}
			if len(observer.directUtilityActions) != 0 {
				t.Fatalf("direct utility actions = %#v, want none", observer.directUtilityActions)
			}
		})
	}
}

func TestBoundAppWailsPublicMethodsDoNotExposeContextArguments(t *testing.T) {
	stringType := reflect.TypeOf("")
	tests := []struct {
		method string
		args   []reflect.Type
	}{
		{method: "Startup"},
		{method: "SaveAPIURL", args: []reflect.Type{stringType}},
		{method: "PairDevice", args: []reflect.Type{stringType}},
		{method: "CheckConnection"},
		{method: "StartBackgroundSync"},
		{method: "StopBackgroundSync"},
		{method: "CheckAccess"},
		{method: "OpenFullDiskAccessSettings"},
		{method: "CopyDiagnostics"},
		{method: "Disconnect"},
		{method: "ManualSync"},
	}

	boundType := reflect.TypeOf((*BoundApp)(nil))
	contextType := reflect.TypeOf((*context.Context)(nil)).Elem()
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			method, ok := boundType.MethodByName(tt.method)
			if !ok {
				t.Fatalf("method %q is missing", tt.method)
			}
			gotArgs := method.Type.NumIn() - 1
			if gotArgs != len(tt.args) {
				t.Fatalf("%s has %d Wails arguments, want %d", tt.method, gotArgs, len(tt.args))
			}
			for i, want := range tt.args {
				got := method.Type.In(i + 1)
				if got == contextType {
					t.Fatalf("%s argument %d exposes context.Context to Wails", tt.method, i)
				}
				if got != want {
					t.Fatalf("%s argument %d = %v, want %v", tt.method, i, got, want)
				}
			}
		})
	}
}

func TestBoundAppManualSyncDelegatesThroughPresenter(t *testing.T) {
	observer := &recordingBindingObserver{}
	presenter := &bindingShellPresenter{
		vm: shellVM("ready"),
		manualSync: manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: "Manual Sync blocked",
			Blockers:      []manualsync.Blocker{manualsync.BlockerMissingAPIURL},
		},
	}
	app, err := NewBoundApp(BindingOptions{
		ShellPresenter:  presenter,
		AccessPresenter: &bindingAccessPresenter{vm: accessVM("ready")},
		Observer:        observer,
	})
	if err != nil {
		t.Fatalf("NewBoundApp() error = %v", err)
	}

	result, err := app.ManualSync()
	if err != nil {
		t.Fatalf("ManualSync() error = %v", err)
	}

	if result.Status != manualsync.StatusBlocked || !slices.Contains(result.Blockers, manualsync.BlockerMissingAPIURL) {
		t.Fatalf("ManualSync() = %#v, want presenter result", result)
	}
	if !slices.Contains(presenter.calls, "manual_sync") {
		t.Fatalf("presenter calls = %#v, missing manual_sync", presenter.calls)
	}
	if !slices.Contains(observer.presenterDelegations, "appui.Presenter.ManualSync") || len(observer.directUtilityActions) != 0 {
		t.Fatalf("observer = %#v/%#v, want presenter delegation only", observer.presenterDelegations, observer.directUtilityActions)
	}
}

func TestBoundAppManualSyncReturnsRealStatusProgressAndHistory(t *testing.T) {
	presenter := &bindingShellPresenter{
		vm: shellVM("ready"),
		manualSync: manualsync.Result{
			Status:        manualsync.StatusAccepted,
			Outcome:       manualsync.OutcomePartialFailure,
			VisibleStatus: "Manual Sync accepted with Bearer raw-device-token",
			Progress: manualsync.ProgressEvent{
				Status:         "Syncing Apple Mail",
				StreamContext:  "apple_mail",
				AttemptedCount: 12,
				CreatedCount:   10,
				ErrorCount:     2,
				LatestError:    "network failed for Bearer raw-device-token",
			},
			History: manualsync.RunSummary{
				Outcome:            manualsync.OutcomePartialFailure,
				AttemptedCount:     12,
				CreatedCount:       10,
				ErrorCount:         2,
				Watermark:          "cursor-123",
				RetryEligibleCount: 2,
				SanitizedErrors:    []string{"retry Bearer raw-device-token"},
			},
			CurrentWatermark:  "cursor-123",
			RunStarted:        true,
			RetryEligibleWork: []string{"message-1", "message-2"},
		},
	}
	app, err := NewBoundApp(BindingOptions{
		ShellPresenter:  presenter,
		AccessPresenter: &bindingAccessPresenter{vm: accessVM("ready")},
	})
	if err != nil {
		t.Fatalf("NewBoundApp() error = %v", err)
	}

	result, err := app.ManualSync()
	if err != nil {
		t.Fatalf("ManualSync() error = %v", err)
	}

	if result.Status != manualsync.StatusAccepted || result.Outcome != manualsync.OutcomePartialFailure || !result.RunStarted {
		t.Fatalf("ManualSync() status result = %#v, want accepted partial-failure run", result)
	}
	if result.Progress.AttemptedCount != 12 || result.Progress.CreatedCount != 10 || result.Progress.ErrorCount != 2 {
		t.Fatalf("ManualSync() progress = %#v, want real counters", result.Progress)
	}
	if result.History.Watermark != "cursor-123" || result.History.RetryEligibleCount != 2 {
		t.Fatalf("ManualSync() history = %#v, want real latest history", result.History)
	}
	assertNoBindingLeak(t, strings.Join([]string{
		result.VisibleStatus,
		result.Progress.LatestError,
		strings.Join(result.History.SanitizedErrors, "\n"),
	}, "\n"), "raw-device-token", "Bearer raw-device-token")
}

func TestBoundAppNilPresentersReturnRecoverableModels(t *testing.T) {
	app, err := NewBoundApp(BindingOptions{})
	if err != nil {
		t.Fatalf("NewBoundApp() error = %v", err)
	}

	shell, err := app.Startup()
	if err == nil {
		t.Fatalf("Startup() error = nil, want recoverable unavailable error")
	}
	if shell.Diagnostics.ConnectionState != appstate.ConnectionStateRecoverableFailure {
		t.Fatalf("Startup() state = %q, want recoverable failure", shell.Diagnostics.ConnectionState)
	}

	access, err := app.CheckAccess()
	if err == nil {
		t.Fatalf("CheckAccess() error = nil, want recoverable unavailable error")
	}
	if !access.RecoverableError {
		t.Fatalf("CheckAccess() RecoverableError = false, want true")
	}
}

func TestBoundAppFailingPresentersReturnSanitizedRecoverableModels(t *testing.T) {
	rawErr := errors.New("keychain failed for Bearer raw-device-token and PAIR-123456")
	app, err := NewBoundApp(BindingOptions{
		ShellPresenter: &bindingShellPresenter{
			vm:  shellVM("Bearer raw-device-token PAIR-123456"),
			err: rawErr,
		},
		AccessPresenter: &bindingAccessPresenter{
			vm:  accessVM("Authorization: Bearer raw-device-token\nPAIR-123456"),
			err: rawErr,
		},
	})
	if err != nil {
		t.Fatalf("NewBoundApp() error = %v", err)
	}

	shell, shellErr := app.PairDevice("PAIR-123456")
	if shellErr == nil {
		t.Fatalf("PairDevice() error = nil, want sanitized recoverable error")
	}
	assertNoBindingLeak(t, shellErr.Error(), "raw-device-token", "PAIR-123456")
	if shell.Diagnostics.ConnectionState != appstate.ConnectionStateRecoverableFailure {
		t.Fatalf("PairDevice() state = %q, want recoverable failure", shell.Diagnostics.ConnectionState)
	}
	assertNoBindingLeak(t, strings.Join(shellSurface(shell), "\n"), "raw-device-token", "PAIR-123456")

	access, accessErr := app.CheckAccess()
	if accessErr == nil {
		t.Fatalf("CheckAccess() error = nil, want sanitized recoverable error")
	}
	assertNoBindingLeak(t, accessErr.Error(), "raw-device-token", "PAIR-123456")
	if !access.RecoverableError {
		t.Fatalf("CheckAccess() RecoverableError = false, want true")
	}
	assertNoBindingLeak(t, access.Diagnostics, "raw-device-token", "PAIR-123456")
}

func TestBoundAppResultsRedactSubmittedPairingCodesAndRawTokens(t *testing.T) {
	app, err := NewBoundApp(BindingOptions{
		ShellPresenter: &bindingShellPresenter{vm: appui.ShellViewModel{
			Title: "Local Sync Utility PAIR-123456",
			Fields: []appui.Field{
				{ID: "pairing_code", Label: "Pairing Code", Value: "PAIR-123456", Secret: true, Editable: true},
				{ID: "token", Label: "Device Token", Value: "device-token-from-keychain"},
			},
			Actions: []appshell.Action{{ID: "pair_device", Label: "Pair Device PAIR-123456"}},
			Diagnostics: appshell.Diagnostics{
				APIURL:             "https://crm.example.test",
				DeviceName:         "raw-device-token",
				LastSanitizedError: "failed with Bearer raw-device-token and PAIR-123456",
			},
			ForbiddenViews: []string{"PAIR-123456 raw-device-token"},
		}},
		AccessPresenter: &bindingAccessPresenter{
			vm:          accessVM("source diagnostics PAIR-123456 raw-device-token device-token-from-keychain"),
			diagnostics: "copy diagnostics PAIR-123456 Bearer raw-device-token device-token-from-keychain",
		},
	})
	if err != nil {
		t.Fatalf("NewBoundApp() error = %v", err)
	}

	shell, err := app.PairDevice("PAIR-123456")
	if err != nil {
		t.Fatalf("PairDevice() error = %v", err)
	}
	assertNoBindingLeak(t, strings.Join(shellSurface(shell), "\n"), "PAIR-123456", "raw-device-token", "device-token-from-keychain")

	access, err := app.CheckAccess()
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	assertNoBindingLeak(t, access.Diagnostics, "PAIR-123456", "raw-device-token", "device-token-from-keychain")

	diagnostics, err := app.CopyDiagnostics()
	if err != nil {
		t.Fatalf("CopyDiagnostics() error = %v", err)
	}
	assertNoBindingLeak(t, diagnostics, "PAIR-123456", "raw-device-token", "device-token-from-keychain")
}

func TestBindingRedactionCoversPhase4SecretVariants(t *testing.T) {
	sensitive := []string{"PAIR-123456", "raw-device-token", "Bearer raw-device-token", "device-token-from-keychain"}
	surface := redactBindingText(
		"pairing PAIR-123456 bearer Bearer raw-device-token raw raw-device-token keychain device-token-from-keychain",
		sensitive,
	)
	assertNoBindingLeak(t, surface, sensitive...)
	if !strings.Contains(surface, "[REDACTED]") {
		t.Fatalf("surface = %q, want redaction marker", surface)
	}
}

func shellVM(marker string) appui.ShellViewModel {
	return appui.ShellViewModel{
		Title: "Local Sync Utility",
		Fields: []appui.Field{
			{ID: "api_url", Label: "Cloud API URL", Value: "https://crm.example.test", Editable: true},
			{ID: "pairing_code", Label: "Pairing Code", Secret: true, Editable: true},
		},
		Actions: []appshell.Action{
			{ID: "save_api_url", Label: "Save API URL"},
			{ID: "pair_device", Label: "Pair Device"},
		},
		Diagnostics: appshell.Diagnostics{
			DeviceName:           marker,
			ConnectionState:      appstate.ConnectionStateConnected,
			LastCheckResult:      appstate.CheckResultSuccess,
			BackgroundPreference: appstate.BackgroundPreferencePaused,
		},
	}
}

func accessVM(diagnostics string) appui.AccessChecklistViewModel {
	return appui.AccessChecklistViewModel{
		TopLevelStatus:  "Ready",
		Diagnostics:     diagnostics,
		ChecklistShown:  true,
		RestartGuidance: false,
		Sources: []appui.AccessSourceRow{
			{Source: sourceaccess.SourceAppleMail, State: sourceaccess.StateReady, AccessibilityLabel: "Apple Mail access state"},
		},
		VisibleUpdateLatency: time.Millisecond,
	}
}

type bindingShellPresenter struct {
	vm         appui.ShellViewModel
	err        error
	manualSync manualsync.Result
	calls      []string
}

func (p *bindingShellPresenter) Render(context.Context) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "render")
	return p.vm, p.err
}

func (p *bindingShellPresenter) SaveAPIURL(_ context.Context, rawURL string) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "save:"+rawURL)
	return p.vm, p.err
}

func (p *bindingShellPresenter) PairDevice(_ context.Context, code string) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "pair:"+code)
	return p.vm, p.err
}

func (p *bindingShellPresenter) CheckConnection(context.Context) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "check")
	return p.vm, p.err
}

func (p *bindingShellPresenter) StartBackgroundSync(context.Context) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "start")
	return p.vm, p.err
}

func (p *bindingShellPresenter) StopBackgroundSync(context.Context) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "stop")
	return p.vm, p.err
}

func (p *bindingShellPresenter) ManualSync(context.Context) (manualsync.Result, error) {
	p.calls = append(p.calls, "manual_sync")
	return p.manualSync, p.err
}

func (p *bindingShellPresenter) Disconnect(context.Context) (appui.ShellViewModel, error) {
	p.calls = append(p.calls, "disconnect")
	return p.vm, p.err
}

type bindingAccessPresenter struct {
	vm          appui.AccessChecklistViewModel
	diagnostics string
	err         error
	calls       []string
}

func (p *bindingAccessPresenter) CheckAccess(context.Context) (appui.AccessChecklistViewModel, error) {
	p.calls = append(p.calls, "check")
	return p.vm, p.err
}

func (p *bindingAccessPresenter) OpenFullDiskAccessSettings(context.Context) (appui.AccessChecklistViewModel, error) {
	p.calls = append(p.calls, "settings")
	return p.vm, p.err
}

func (p *bindingAccessPresenter) CopyAccessDiagnostics(context.Context) (string, error) {
	p.calls = append(p.calls, "diagnostics")
	return p.diagnostics, p.err
}

type recordingBindingObserver struct {
	presenterDelegations []string
	directUtilityActions []string
}

func (o *recordingBindingObserver) RecordPresenterDelegation(action string, target string) {
	o.presenterDelegations = append(o.presenterDelegations, target)
}

func (o *recordingBindingObserver) RecordDirectUtilityAction(action string) {
	o.directUtilityActions = append(o.directUtilityActions, action)
}

func shellSurface(shell appui.ShellViewModel) []string {
	values := []string{shell.Title}
	for _, field := range shell.Fields {
		values = append(values, field.ID, field.Label, field.Value)
	}
	for _, action := range shell.Actions {
		values = append(values, action.ID, action.Label)
	}
	values = append(values,
		shell.Diagnostics.APIURL,
		shell.Diagnostics.DeviceName,
		shell.Diagnostics.AppVersion,
		string(shell.Diagnostics.ConnectionState),
		string(shell.Diagnostics.LastCheckResult),
		shell.Diagnostics.LastSanitizedError,
		string(shell.Diagnostics.BackgroundPreference),
	)
	values = append(values, shell.ForbiddenViews...)
	return values
}

func assertNoBindingLeak(t *testing.T, surface string, sensitive ...string) {
	t.Helper()
	for _, value := range sensitive {
		if value != "" && strings.Contains(surface, value) {
			t.Fatalf("surface leaked %q in %q", value, surface)
		}
	}
}
