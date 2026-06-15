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

func TestDisconnectOnlineRevokesThenDeletesTokenAndShowsNotPaired(t *testing.T) {
	ctx := context.Background()
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	tokens := &memoryTokenStore{token: "raw-device-token"}
	client := &fakeDeviceConnectionClient{}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   tokens,
		DeviceClient: client,
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 18, 0, 0, 0, time.UTC)},
	})

	vm, err := app.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if client.revokeCalls != 1 {
		t.Fatalf("revoke calls = %d, want 1", client.revokeCalls)
	}
	if tokens.deleteCalls != 1 {
		t.Fatalf("token delete calls = %d, want 1", tokens.deleteCalls)
	}
	if tokens.token != "" {
		t.Fatalf("token = %q, want deleted", tokens.token)
	}
	if vm.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, appstate.ConnectionStateNotPaired)
	}
	if len(state.history) != 1 {
		t.Fatalf("status history length = %d, want 1", len(state.history))
	}
	record := state.history[0]
	if record.Kind != appstate.StatusKindDisconnect {
		t.Fatalf("status kind = %q, want disconnect", record.Kind)
	}
	if record.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("status state = %q, want not paired", record.ConnectionState)
	}
	if record.CheckResult != appstate.CheckResultSuccess {
		t.Fatalf("status result = %q, want success", record.CheckResult)
	}
	if strings.Contains(record.Message, "raw-device-token") || strings.Contains(record.Error, "raw-device-token") {
		t.Fatalf("disconnect status leaked token: %#v", record)
	}
}

func TestDisconnectOfflineRecordsRevokeFailureAndStillDeletesToken(t *testing.T) {
	ctx := context.Background()
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	tokens := &memoryTokenStore{token: "raw-device-token"}
	client := &fakeDeviceConnectionClient{revokeErr: errors.Join(api.ErrCloudUnreachable, errors.New("offline for Bearer raw-device-token"))}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   tokens,
		DeviceClient: client,
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 18, 5, 0, 0, time.UTC)},
	})

	vm, err := app.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if client.revokeCalls != 1 {
		t.Fatalf("revoke calls = %d, want 1", client.revokeCalls)
	}
	if tokens.deleteCalls != 1 || tokens.token != "" {
		t.Fatalf("deleteCalls=%d token=%q, want deleted token", tokens.deleteCalls, tokens.token)
	}
	if vm.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want not paired", vm.ConnectionState)
	}
	if len(state.history) != 1 {
		t.Fatalf("status history length = %d, want 1", len(state.history))
	}
	record := state.history[0]
	if record.Kind != appstate.StatusKindDisconnect {
		t.Fatalf("status kind = %q, want disconnect", record.Kind)
	}
	if record.CheckResult != appstate.CheckResultUnreachable {
		t.Fatalf("status result = %q, want unreachable", record.CheckResult)
	}
	if record.Error == "" {
		t.Fatalf("status error = empty, want sanitized revoke failure")
	}
	if strings.Contains(record.Error, "raw-device-token") || strings.Contains(vm.Diagnostics.LastSanitizedError, "raw-device-token") {
		t.Fatalf("disconnect leaked token in error surfaces: record=%q vm=%q", record.Error, vm.Diagnostics.LastSanitizedError)
	}
}

func TestDisconnectTokenDeletionFailureIsRecoverableAndSanitized(t *testing.T) {
	ctx := context.Background()
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	tokens := &memoryTokenStore{
		token:     "raw-device-token",
		deleteErr: errors.New("keychain delete failed for raw-device-token"),
	}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   tokens,
		DeviceClient: &fakeDeviceConnectionClient{},
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 18, 10, 0, 0, time.UTC)},
	})

	vm, err := app.Disconnect(ctx)
	if err == nil {
		t.Fatalf("Disconnect() error = nil, want token deletion failure")
	}
	if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
		t.Fatalf("ConnectionState = %q, want recoverable failure", vm.ConnectionState)
	}
	if tokens.token != "raw-device-token" {
		t.Fatalf("token = %q, want retained after failed delete", tokens.token)
	}
	if tokens.deleteCalls != 1 {
		t.Fatalf("token delete calls = %d, want 1", tokens.deleteCalls)
	}
	for _, surface := range []string{err.Error(), vm.Diagnostics.LastSanitizedError} {
		if strings.Contains(surface, "raw-device-token") {
			t.Fatalf("delete failure leaked token: %q", surface)
		}
	}
}

func TestDisconnectFinalStateDerivationUsesMissingToken(t *testing.T) {
	got, err := DeriveConnectionState(ConnectionInputs{
		HasAPIURL:            true,
		HasDeviceToken:       false,
		LastCheckResult:      appstate.CheckResultSuccess,
		BackgroundPreference: appstate.BackgroundPreferenceEnabled,
	})
	if err != nil {
		t.Fatalf("DeriveConnectionState() error = %v", err)
	}
	if got != appstate.ConnectionStateNotPaired {
		t.Fatalf("DeriveConnectionState() = %q, want %q", got, appstate.ConnectionStateNotPaired)
	}
}

var _ DeviceConnectionClient = (*fakeDeviceConnectionClient)(nil)

func TestDisconnectMapsUnauthorizedRevokeFailureToRecordedResult(t *testing.T) {
	ctx := context.Background()
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}}
	app := NewApp(Dependencies{
		ConfigStore:  &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
		StateStore:   state,
		TokenStore:   &memoryTokenStore{token: "raw-device-token"},
		DeviceClient: &fakeDeviceConnectionClient{revokeErr: api.ErrDeviceUnauthorized},
		Clock:        fixedClock{at: time.Date(2026, 6, 15, 18, 15, 0, 0, time.UTC)},
	})

	vm, err := app.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if vm.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want not paired", vm.ConnectionState)
	}
	if state.history[0].CheckResult != appstate.CheckResultUnauthorized {
		t.Fatalf("status result = %q, want unauthorized", state.history[0].CheckResult)
	}
}
