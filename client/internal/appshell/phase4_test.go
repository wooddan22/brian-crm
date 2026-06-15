package appshell

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
)

func TestDeriveConnectionStatePhase4Cases(t *testing.T) {
	tests := []struct {
		name  string
		input ConnectionInputs
		want  appstate.ConnectionState
	}{
		{name: "not configured", input: ConnectionInputs{}, want: appstate.ConnectionStateNotConfigured},
		{name: "not paired", input: ConnectionInputs{HasAPIURL: true}, want: appstate.ConnectionStateNotPaired},
		{name: "checking", input: ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, Checking: true}, want: appstate.ConnectionStateChecking},
		{name: "connected", input: ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultSuccess, BackgroundPreference: appstate.BackgroundPreferenceEnabled}, want: appstate.ConnectionStateConnected},
		{name: "unauthorized", input: ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultUnauthorized}, want: appstate.ConnectionStateUnauthorized},
		{name: "cloud unreachable", input: ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultUnreachable}, want: appstate.ConnectionStateCloudUnreachable},
		{name: "sync paused", input: ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultSuccess, BackgroundPreference: appstate.BackgroundPreferencePaused}, want: appstate.ConnectionStateSyncPaused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DeriveConnectionState(tt.input)
			if err != nil {
				t.Fatalf("DeriveConnectionState() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("DeriveConnectionState() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDiagnosticsIncludeRequiredFieldsAndRedactSecrets(t *testing.T) {
	checkedAt := time.Date(2026, 6, 15, 14, 0, 0, 0, time.UTC)
	state := &memoryStateStore{
		snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled},
		history: []appstate.StatusRecord{{
			ID:              "status-1",
			Kind:            appstate.StatusKindCheckFinished,
			ConnectionState: appstate.ConnectionStateUnauthorized,
			CheckResult:     appstate.CheckResultUnauthorized,
			Error:           "cloud rejected [REDACTED]",
			OccurredAt:      checkedAt,
		}},
	}
	state.snapshot.LatestStatus = &state.history[0]
	state.snapshot.LastSuccessfulCheck = &checkedAt
	app := NewApp(Dependencies{
		ConfigStore: &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:  state,
		TokenStore:  &memoryTokenStore{token: "raw-device-token"},
		MetadataProvider: staticMetadataProvider{metadata: api.DeviceMetadata{
			Name:       "Daniels Mac",
			Hostname:   "daniels-mac",
			Platform:   "darwin",
			AppVersion: "2.0.0",
		}},
		AppVersion: "2.0.0",
	})

	diagnostics, err := app.Diagnostics(context.Background())
	if err != nil {
		t.Fatalf("Diagnostics() error = %v", err)
	}
	if diagnostics.APIURL != "https://crm.example.test" {
		t.Fatalf("APIURL = %q, want configured URL", diagnostics.APIURL)
	}
	if diagnostics.DeviceName != "Daniels Mac" {
		t.Fatalf("DeviceName = %q, want metadata device name", diagnostics.DeviceName)
	}
	if diagnostics.AppVersion != "2.0.0" {
		t.Fatalf("AppVersion = %q, want 2.0.0", diagnostics.AppVersion)
	}
	if diagnostics.ConnectionState != appstate.ConnectionStateUnauthorized {
		t.Fatalf("ConnectionState = %q, want unauthorized", diagnostics.ConnectionState)
	}
	if diagnostics.LastSuccessfulCheck == nil || !diagnostics.LastSuccessfulCheck.Equal(checkedAt) {
		t.Fatalf("LastSuccessfulCheck = %v, want %v", diagnostics.LastSuccessfulCheck, checkedAt)
	}
	if diagnostics.LastCheckResult != appstate.CheckResultUnauthorized {
		t.Fatalf("LastCheckResult = %q, want unauthorized", diagnostics.LastCheckResult)
	}
	if diagnostics.LastSanitizedError != "cloud rejected [REDACTED]" {
		t.Fatalf("LastSanitizedError = %q, want sanitized error", diagnostics.LastSanitizedError)
	}
	if diagnostics.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("BackgroundPreference = %q, want enabled", diagnostics.BackgroundPreference)
	}
	for _, surface := range []string{diagnostics.LastSanitizedError, diagnostics.DeviceName, diagnostics.APIURL} {
		if strings.Contains(surface, "raw-device-token") {
			t.Fatalf("diagnostic surface leaked token: %q", surface)
		}
	}
}

func TestCheckConnectionRecordsStatusHistoryAndDoesNotSync(t *testing.T) {
	tests := []struct {
		name      string
		status    api.DeviceConnectionStatus
		err       error
		wantState appstate.ConnectionState
		wantCheck appstate.CheckResult
		wantErr   bool
	}{
		{
			name:      "success",
			status:    api.DeviceConnectionStatus{State: api.DeviceConnectionStateConnected, CheckedAt: time.Date(2026, 6, 15, 15, 0, 0, 0, time.UTC)},
			wantState: appstate.ConnectionStateConnected,
			wantCheck: appstate.CheckResultSuccess,
		},
		{
			name:      "unauthorized",
			status:    api.DeviceConnectionStatus{State: api.DeviceConnectionStateUnauthorized, CheckedAt: time.Date(2026, 6, 15, 15, 1, 0, 0, time.UTC)},
			err:       api.ErrDeviceUnauthorized,
			wantState: appstate.ConnectionStateUnauthorized,
			wantCheck: appstate.CheckResultUnauthorized,
			wantErr:   true,
		},
		{
			name:      "unreachable",
			status:    api.DeviceConnectionStatus{State: api.DeviceConnectionStateUnreachable, CheckedAt: time.Date(2026, 6, 15, 15, 2, 0, 0, time.UTC)},
			err:       api.ErrCloudUnreachable,
			wantState: appstate.ConnectionStateCloudUnreachable,
			wantCheck: appstate.CheckResultUnreachable,
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
			sentinel := &recordingForbiddenSyncSentinel{}
			app := NewApp(Dependencies{
				ConfigStore:   &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
				StateStore:    state,
				TokenStore:    &memoryTokenStore{token: "raw-device-token"},
				DeviceClient:  &fakeDeviceConnectionClient{status: tt.status, err: tt.err},
				ForbiddenSync: sentinel,
				Clock:         fixedClock{at: time.Date(2026, 6, 15, 15, 3, 0, 0, time.UTC)},
			})

			vm, err := app.CheckConnection(context.Background())
			if tt.wantErr && err == nil {
				t.Fatalf("CheckConnection() error = nil, want error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("CheckConnection() error = %v", err)
			}
			if vm.ConnectionState != tt.wantState {
				t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, tt.wantState)
			}
			if len(state.history) != 2 {
				t.Fatalf("status history length = %d, want started and finished records", len(state.history))
			}
			finished := state.history[0]
			if finished.Kind != appstate.StatusKindCheckFinished {
				t.Fatalf("latest status kind = %q, want check finished", finished.Kind)
			}
			if finished.ConnectionState != tt.wantState {
				t.Fatalf("latest state = %q, want %q", finished.ConnectionState, tt.wantState)
			}
			if finished.CheckResult != tt.wantCheck {
				t.Fatalf("latest check result = %q, want %q", finished.CheckResult, tt.wantCheck)
			}
			if strings.Contains(finished.Error, "raw-device-token") {
				t.Fatalf("status error leaked token: %q", finished.Error)
			}
			if sentinel.assertCalls == 0 {
				t.Fatalf("ForbiddenSync sentinel was not checked")
			}
		})
	}
}

func TestCheckConnectionWithinEnforcesTwoSecondCompletionBoundary(t *testing.T) {
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   &memoryTokenStore{token: "raw-device-token"},
		DeviceClient: &fakeDeviceConnectionClient{status: api.DeviceConnectionStatus{State: api.DeviceConnectionStateConnected, CheckedAt: time.Date(2026, 6, 15, 16, 0, 0, 0, time.UTC)}},
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 16, 0, 1, 0, time.UTC)},
	})

	vm, err := app.CheckConnectionWithin(context.Background(), 2*time.Second)
	if err != nil {
		t.Fatalf("CheckConnectionWithin() error = %v", err)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("ConnectionState = %q, want connected", vm.ConnectionState)
	}
}

func TestCheckConnectionSanitizesCloudErrors(t *testing.T) {
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   &memoryTokenStore{token: "raw-device-token"},
		DeviceClient: &fakeDeviceConnectionClient{status: api.DeviceConnectionStatus{State: api.DeviceConnectionStateUnreachable}, err: errors.New("cloud failed for Bearer raw-device-token")},
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 17, 0, 0, 0, time.UTC)},
	})

	vm, err := app.CheckConnection(context.Background())
	if err == nil {
		t.Fatalf("CheckConnection() error = nil, want cloud error")
	}
	for _, surface := range []string{err.Error(), vm.Diagnostics.LastSanitizedError, state.history[0].Error} {
		if strings.Contains(surface, "raw-device-token") {
			t.Fatalf("surface leaked token: %q", surface)
		}
	}
}

type fakeDeviceConnectionClient struct {
	status      api.DeviceConnectionStatus
	err         error
	revokeErr   error
	calls       int
	revokeCalls int
}

func (c *fakeDeviceConnectionClient) CheckDeviceConnection(ctx context.Context) (api.DeviceConnectionStatus, error) {
	c.calls++
	return c.status, c.err
}

func (c *fakeDeviceConnectionClient) RevokeCurrentDevice(ctx context.Context) error {
	c.revokeCalls++
	return c.revokeErr
}

type recordingForbiddenSyncSentinel struct {
	assertCalls int
	err         error
}

func (s *recordingForbiddenSyncSentinel) AssertNotCalled() error {
	s.assertCalls++
	return s.err
}
