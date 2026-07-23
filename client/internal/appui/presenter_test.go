package appui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/manualsync"
)

func TestPresenterRenderShowsCompactUtilitySurface(t *testing.T) {
	checkedAt := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	app := &recordingShellApp{
		vm: appshell.ViewModel{
			APIURL:               "https://crm.example.test",
			ConnectionState:      appstate.ConnectionStateConnected,
			BackgroundPreference: appstate.BackgroundPreferenceEnabled,
			Diagnostics: appshell.Diagnostics{
				APIURL:               "https://crm.example.test",
				DeviceName:           "Daniels Mac",
				AppVersion:           "2.0.0",
				ConnectionState:      appstate.ConnectionStateConnected,
				LastSuccessfulCheck:  &checkedAt,
				LastCheckResult:      appstate.CheckResultSuccess,
				LastSanitizedError:   "",
				BackgroundPreference: appstate.BackgroundPreferenceEnabled,
			},
			Actions: []appshell.Action{
				{ID: "check_connection", Label: "Check Connection"},
				{ID: "stop_background_sync", Label: "Stop Background Sync"},
			},
		},
	}

	shell, err := (Presenter{App: app}).Render(context.Background())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	if shell.Title != "Local Sync Utility" {
		t.Fatalf("Title = %q, want utility title", shell.Title)
	}
	assertField(t, shell.Fields, "api_url", "Cloud API URL", "https://crm.example.test", true, false)
	assertField(t, shell.Fields, "pairing_code", "Pairing Code", "", true, true)
	assertField(t, shell.Fields, "connection_state", "Connection State", string(appstate.ConnectionStateConnected), false, false)
	assertField(t, shell.Fields, "background_preference", "Background Sync", string(appstate.BackgroundPreferenceEnabled), false, false)
	assertAction(t, shell.Actions, "save_api_url", "Save API URL")
	assertAction(t, shell.Actions, "pair_device", "Pair Device")
	assertAction(t, shell.Actions, "check_connection", "Check Connection")
	assertAction(t, shell.Actions, "disconnect", "Disconnect")
	assertAction(t, shell.Actions, "stop_background_sync", "Stop Background Sync")
	if shell.Diagnostics.DeviceName != "Daniels Mac" {
		t.Fatalf("Diagnostics.DeviceName = %q, want facade diagnostics", shell.Diagnostics.DeviceName)
	}
	assertNoUtilityShellForbiddenText(t, shell)
}

func TestPresenterCommandBindingsDelegateAndRenderUpdatedState(t *testing.T) {
	tests := []struct {
		name string
		run  func(context.Context, Presenter) (ShellViewModel, error)
		want string
	}{
		{name: "save api url", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.SaveAPIURL(ctx, "https://crm.example.test")
		}, want: "save:https://crm.example.test"},
		{name: "pair", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.PairDevice(ctx, "PAIR-123")
		}, want: "pair:PAIR-123"},
		{name: "check connection", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.CheckConnection(ctx)
		}, want: "check"},
		{name: "start", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.StartBackgroundSync(ctx)
		}, want: "start"},
		{name: "stop", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.StopBackgroundSync(ctx)
		}, want: "stop"},
		{name: "disconnect", run: func(ctx context.Context, p Presenter) (ShellViewModel, error) {
			return p.Disconnect(ctx)
		}, want: "disconnect"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &recordingShellApp{vm: appshell.ViewModel{
				APIURL:               "https://crm.example.test",
				ConnectionState:      appstate.ConnectionStateSyncPaused,
				BackgroundPreference: appstate.BackgroundPreferencePaused,
				Actions:              []appshell.Action{{ID: "start_background_sync", Label: "Start Background Sync"}},
			}}

			shell, err := tt.run(context.Background(), Presenter{App: app})
			if err != nil {
				t.Fatalf("command error = %v", err)
			}
			if !slices.Contains(app.calls, tt.want) {
				t.Fatalf("calls = %#v, want %q", app.calls, tt.want)
			}
			if shell.Diagnostics.ConnectionState != appstate.ConnectionStateSyncPaused {
				t.Fatalf("rendered state = %q, want updated facade state", shell.Diagnostics.ConnectionState)
			}
			assertNoUtilityShellForbiddenText(t, shell)
		})
	}
}

func TestPresenterManualSyncDelegatesToAppFacade(t *testing.T) {
	app := &recordingShellApp{
		manualSync: manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: "Manual Sync blocked",
			Blockers:      []manualsync.Blocker{manualsync.BlockerMissingAPIURL},
		},
	}

	result, err := (Presenter{App: app}).ManualSync(context.Background())
	if err != nil {
		t.Fatalf("ManualSync() error = %v", err)
	}

	if !slices.Contains(app.calls, "manual_sync") {
		t.Fatalf("calls = %#v, missing manual_sync", app.calls)
	}
	if result.Status != manualsync.StatusBlocked || !slices.Contains(result.Blockers, manualsync.BlockerMissingAPIURL) {
		t.Fatalf("result = %#v, want blocked app facade result", result)
	}
}

func TestPresenterKeepsRecoverableFailureVisibleAndSanitized(t *testing.T) {
	app := &recordingShellApp{
		vm: appshell.ViewModel{
			ConnectionState: appstate.ConnectionStateRecoverableFailure,
			Diagnostics: appshell.Diagnostics{
				ConnectionState:    appstate.ConnectionStateRecoverableFailure,
				LastSanitizedError: "keychain read failed",
			},
		},
		err: errors.New("keychain read failed for raw-device-token"),
	}

	shell, err := (Presenter{App: app}).Render(context.Background())
	if err == nil {
		t.Fatalf("Render() error = nil, want recoverable facade error")
	}
	if shell.Diagnostics.ConnectionState != appstate.ConnectionStateRecoverableFailure {
		t.Fatalf("ConnectionState = %q, want recoverable failure", shell.Diagnostics.ConnectionState)
	}
	if strings.Contains(strings.Join(shellStrings(shell), " "), "raw-device-token") {
		t.Fatalf("shell leaked token: %#v", shell)
	}
}

func TestPresenterHasNoHumanCredentialOrCRMSurfaces(t *testing.T) {
	shell, err := (Presenter{App: &recordingShellApp{vm: appshell.ViewModel{
		APIURL:               "https://crm.example.test",
		ConnectionState:      appstate.ConnectionStateNotPaired,
		BackgroundPreference: appstate.BackgroundPreferencePaused,
		Actions:              []appshell.Action{{ID: "check_connection", Label: "Check Connection"}},
	}}}).Render(context.Background())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	assertNoUtilityShellForbiddenText(t, shell)
}

func assertField(t *testing.T, fields []Field, id, label, value string, editable, secret bool) {
	t.Helper()
	for _, field := range fields {
		if field.ID == id {
			if field.Label != label || field.Value != value || field.Editable != editable || field.Secret != secret {
				t.Fatalf("field %q = %#v, want label=%q value=%q editable=%v secret=%v", id, field, label, value, editable, secret)
			}
			return
		}
	}
	t.Fatalf("fields = %#v, missing %q", fields, id)
}

func assertAction(t *testing.T, actions []appshell.Action, id, label string) {
	t.Helper()
	for _, action := range actions {
		if action.ID == id && action.Label == label {
			return
		}
	}
	t.Fatalf("actions = %#v, missing %s/%s", actions, id, label)
}

func assertNoUtilityShellForbiddenText(t *testing.T, shell ShellViewModel) {
	t.Helper()
	joined := strings.ToLower(strings.Join(shellStrings(shell), " "))
	for _, forbidden := range []string{
		"username",
		"password",
		"cognito",
		"sync now",
		"dashboard",
		"deal",
		"customer",
		"conversation",
		"pipeline",
		"classification",
		"review",
	} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("shell contains forbidden surface %q: %#v", forbidden, shell)
		}
	}
	if len(shell.ForbiddenViews) != 0 {
		t.Fatalf("ForbiddenViews = %#v, want none rendered", shell.ForbiddenViews)
	}
}

func shellStrings(shell ShellViewModel) []string {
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

type recordingShellApp struct {
	vm         appshell.ViewModel
	err        error
	manualSync manualsync.Result
	calls      []string
}

func (a *recordingShellApp) LoadStartupView(ctx context.Context) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "render")
	return a.vm, a.err
}

func (a *recordingShellApp) SaveAPIURL(ctx context.Context, rawURL string) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "save:"+rawURL)
	return a.vm, a.err
}

func (a *recordingShellApp) PairDevice(ctx context.Context, code string) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "pair:"+code)
	return a.vm, a.err
}

func (a *recordingShellApp) CheckConnection(ctx context.Context) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "check")
	return a.vm, a.err
}

func (a *recordingShellApp) StartBackgroundSync(ctx context.Context) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "start")
	return a.vm, a.err
}

func (a *recordingShellApp) StopBackgroundSync(ctx context.Context) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "stop")
	return a.vm, a.err
}

func (a *recordingShellApp) ManualSync(ctx context.Context) (manualsync.Result, error) {
	a.calls = append(a.calls, "manual_sync")
	return a.manualSync, a.err
}

func (a *recordingShellApp) Disconnect(ctx context.Context) (appshell.ViewModel, error) {
	a.calls = append(a.calls, "disconnect")
	return a.vm, a.err
}
