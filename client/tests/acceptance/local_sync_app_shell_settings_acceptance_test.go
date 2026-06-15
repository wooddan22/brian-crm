package acceptance

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/auth"
)

const pendingLocalSyncAppShellSettings = "pending: Local Sync App Shell + Settings not yet implemented"

func TestAC1SaveAPIURLPersistsNonSecretConfigAndFeedsFutureActions(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	config := appsettings.NewFileStore(filepath.Join(t.TempDir(), "config.json"))
	app := appshell.NewApp(appshell.Dependencies{
		ConfigStore: config,
		StateStore:  appstate.NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite")),
		TokenStore:  &phase1TokenStore{},
	})

	vm, err := app.SaveAPIURL(ctx, "https://crm.example.test")
	if err != nil {
		t.Fatalf("SaveAPIURL() error = %v", err)
	}
	if vm.APIURL != "https://crm.example.test" {
		t.Fatalf("view model APIURL = %q, want saved URL", vm.APIURL)
	}

	saved, err := config.Load(ctx)
	if err != nil {
		t.Fatalf("config Load() error = %v", err)
	}
	if saved.APIURL != "https://crm.example.test" {
		t.Fatalf("persisted APIURL = %q, want saved URL", saved.APIURL)
	}
	if saved.BackgroundPreference != appsettings.BackgroundPreferencePaused {
		t.Fatalf("background preference = %q, want default paused", saved.BackgroundPreference)
	}
}

func TestAC2PairWithCodeExchangesCodeStoresTokenInKeychainAndRecordsSuccess(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	var request map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/sync-devices/pairing-codes:exchange" {
			t.Fatalf("path = %s, want pairing exchange endpoint", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"raw-device-token"}`))
	}))
	defer server.Close()

	app, _, state, tokens := newPhase2PairingAcceptanceApp(t, server.URL)
	if _, err := app.SaveAPIURL(ctx, server.URL); err != nil {
		t.Fatalf("SaveAPIURL() error = %v", err)
	}
	vm, err := app.PairDevice(ctx, "PAIR-123")
	if err != nil {
		t.Fatalf("PairDevice() error = %v", err)
	}
	if tokens.token != "raw-device-token" {
		t.Fatalf("Keychain token = %q, want API token", tokens.token)
	}
	if tokens.saveCalls != 1 {
		t.Fatalf("Keychain save calls = %d, want 1", tokens.saveCalls)
	}
	if request["code"] != "PAIR-123" {
		t.Fatalf("request code = %#v, want submitted pairing code", request["code"])
	}
	for _, field := range []string{"name", "hostname", "platform", "app_version"} {
		if _, ok := request[field]; !ok {
			t.Fatalf("pairing request missing device metadata field %q: %#v", field, request)
		}
	}
	assertNoHumanCredentialFields(t, keysOf(request))
	history, err := state.ListStatusHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) == 0 || history[0].Kind != appstate.StatusKindPairingSucceeded {
		t.Fatalf("latest status = %#v, want pairing success", history)
	}
	if strings.Contains(history[0].Message, "PAIR-123") || strings.Contains(history[0].Message, "raw-device-token") {
		t.Fatalf("pairing success status leaked secret material: %#v", history[0])
	}
	if vm.Diagnostics.LastSanitizedError != "" {
		t.Fatalf("last sanitized error = %q, want empty", vm.Diagnostics.LastSanitizedError)
	}
}

func TestAC3PairingFailureDoesNotStoreTokenAndShowsSanitizedError(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, tt := range []struct {
		name   string
		code   string
		status int
		body   string
	}{
		{name: "expired", code: "PAIR-EXPIRED", status: http.StatusUnauthorized, body: "expired PAIR-EXPIRED"},
		{name: "invalid", code: "PAIR-INVALID", status: http.StatusBadRequest, body: "invalid PAIR-INVALID"},
		{name: "already-used", code: "PAIR-USED", status: http.StatusConflict, body: "already used PAIR-USED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, tt.body, tt.status)
			}))
			defer server.Close()

			app, _, state, tokens := newPhase2PairingAcceptanceApp(t, server.URL)
			if _, err := app.SaveAPIURL(ctx, server.URL); err != nil {
				t.Fatalf("SaveAPIURL() error = %v", err)
			}
			vm, pairErr := app.PairDevice(ctx, tt.code)
			if pairErr == nil {
				t.Fatalf("PairDevice() error = nil, want pairing failure")
			}
			if tokens.saveCalls != 0 || tokens.token != "" {
				t.Fatalf("Keychain saveCalls=%d token=%q, want no token saved", tokens.saveCalls, tokens.token)
			}
			history, err := state.ListStatusHistory(ctx, 10)
			if err != nil {
				t.Fatalf("ListStatusHistory() error = %v", err)
			}
			if len(history) == 0 || history[0].Kind != appstate.StatusKindPairingFailed {
				t.Fatalf("latest status = %#v, want pairing failure", history)
			}
			for _, surface := range []string{pairErr.Error(), vm.Diagnostics.LastSanitizedError, history[0].Error} {
				if strings.Contains(surface, tt.code) {
					t.Fatalf("pairing failure leaked submitted code %q: %q", tt.code, surface)
				}
			}
		})
	}
}

func TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, action := range []string{"pair", "check connection"} {
		t.Run(action, func(t *testing.T) {
			report, err := newScaffoldApp().InspectHumanCredentialSurfaces(context.Background())
			if err != nil {
				t.Fatalf("InspectHumanCredentialSurfaces() error = %v", err)
			}
			assertNoHumanCredentialFields(t, report.UIFields)
			assertNoHumanCredentialFields(t, report.LocalConfigFields)
			assertNoHumanCredentialFields(t, report.SQLiteFields)
			assertNoHumanCredentialFields(t, report.KeychainWriteLabels)
			assertNoHumanCredentialFields(t, report.OutboundRequestFields)
		})
	}
}

func TestAC5LocalStorageBoundariesSeparateSecretsConfigAndSQLiteState(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	app, _, _, tokens := newPhase1AcceptanceApp(t)
	tokens.token = "raw-device-token"

	if _, err := app.SaveAPIURL(ctx, "https://crm.example.test"); err != nil {
		t.Fatalf("SaveAPIURL() error = %v", err)
	}
	report, err := app.InspectLocalStorageBoundaries(ctx)
	if err != nil {
		t.Fatalf("InspectLocalStorageBoundaries() error = %v", err)
	}
	if !report.TokenOnlyInKeychain {
		t.Fatalf("TokenOnlyInKeychain = false")
	}
	for _, key := range []string{"api_url", "background_preference"} {
		if !slices.Contains(report.ConfigKeys, key) {
			t.Fatalf("ConfigKeys = %#v, missing %q", report.ConfigKeys, key)
		}
	}
	for _, table := range []string{"status_history", "app_preferences", "sync_bookkeeping"} {
		if !slices.Contains(report.SQLiteTables, table) {
			t.Fatalf("SQLiteTables = %#v, missing %q", report.SQLiteTables, table)
		}
	}
	if !report.SyncBookkeepingPresent {
		t.Fatalf("SyncBookkeepingPresent = false")
	}
}

func TestAC6ConnectionStatesAreDerivedFromConfigurationTokenCloudAndPreference(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	tests := []struct {
		name  string
		input appshell.ConnectionInputs
		want  appstate.ConnectionState
	}{
		{name: "missing API URL", input: appshell.ConnectionInputs{}, want: appstate.ConnectionStateNotConfigured},
		{name: "missing token", input: appshell.ConnectionInputs{HasAPIURL: true}, want: appstate.ConnectionStateNotPaired},
		{name: "check in progress", input: appshell.ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, Checking: true}, want: appstate.ConnectionStateChecking},
		{name: "successful cloud check", input: appshell.ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultSuccess}, want: appstate.ConnectionStateConnected},
		{name: "revoked token", input: appshell.ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultUnauthorized}, want: appstate.ConnectionStateUnauthorized},
		{name: "unreachable cloud", input: appshell.ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultUnreachable}, want: appstate.ConnectionStateCloudUnreachable},
		{name: "paused background preference", input: appshell.ConnectionInputs{HasAPIURL: true, HasDeviceToken: true, LastCheckResult: appstate.CheckResultSuccess, BackgroundPreference: appstate.BackgroundPreferencePaused}, want: appstate.ConnectionStateSyncPaused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := appshell.DeriveConnectionState(tt.input)
			if err != nil {
				expectGoodRed(t, err)
			}
			if got != tt.want {
				t.Fatalf("connection state = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAC7SupportDiagnosticsIncludeUsefulStateAndExcludeToken(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	app, _, state, tokens := newPhase2PairingAcceptanceApp(t, "https://crm.example.test")
	tokens.token = "raw-device-token"
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	checkedAt := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	if err := state.AppendStatus(ctx, appstate.StatusRecord{
		ID:              "check-success",
		Kind:            appstate.StatusKindCheckFinished,
		ConnectionState: appstate.ConnectionStateConnected,
		CheckResult:     appstate.CheckResultSuccess,
		Message:         "Connection check succeeded",
		OccurredAt:      checkedAt,
	}); err != nil {
		t.Fatalf("AppendStatus() error = %v", err)
	}

	diagnostics, err := app.Diagnostics(ctx)
	if err != nil {
		t.Fatalf("Diagnostics() error = %v", err)
	}
	if diagnostics.APIURL != "https://crm.example.test" {
		t.Fatalf("diagnostic APIURL = %q, want configured URL", diagnostics.APIURL)
	}
	if diagnostics.DeviceName != "Acceptance Mac" {
		t.Fatalf("diagnostic device name = %q, want metadata name", diagnostics.DeviceName)
	}
	if diagnostics.AppVersion != "test" {
		t.Fatalf("diagnostic app version = %q, want test", diagnostics.AppVersion)
	}
	if diagnostics.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("diagnostic state = %q, want connected", diagnostics.ConnectionState)
	}
	if diagnostics.LastSuccessfulCheck == nil || !diagnostics.LastSuccessfulCheck.Equal(checkedAt) {
		t.Fatalf("last successful check = %v, want %v", diagnostics.LastSuccessfulCheck, checkedAt)
	}
	if diagnostics.LastCheckResult != appstate.CheckResultSuccess {
		t.Fatalf("last check result = %q, want success", diagnostics.LastCheckResult)
	}
	if diagnostics.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("background preference = %q, want enabled", diagnostics.BackgroundPreference)
	}
	for _, surface := range []string{diagnostics.APIURL, diagnostics.DeviceName, diagnostics.LastSanitizedError} {
		if strings.Contains(surface, "raw-device-token") {
			t.Fatalf("diagnostic leaked device token: %q", surface)
		}
	}
}

func TestAC8CheckConnectionUpdatesCloudStatusHistoryWithoutScanningOrUploading(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	var sawCheck bool
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/sync-devices/current" {
			t.Fatalf("path = %s, want device connection endpoint", r.URL.Path)
		}
		sawCheck = true
		authorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device":{"id":"device-1","user_id":"user-1"}}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{token: "raw-device-token"}
	sentinel := &acceptanceForbiddenSyncSentinel{}
	app := appshell.NewApp(appshell.Dependencies{
		ConfigStore:   config,
		StateStore:    state,
		TokenStore:    tokens,
		ForbiddenSync: sentinel,
		AppVersion:    "test",
	})
	if err := config.Save(ctx, appsettings.Config{APIURL: server.URL, BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}

	vm, err := app.CheckConnection(ctx)
	if err != nil {
		t.Fatalf("CheckConnection() error = %v", err)
	}
	if !sawCheck {
		t.Fatalf("cloud check endpoint was not called")
	}
	if authorization != "Bearer raw-device-token" {
		t.Fatalf("Authorization = %q, want device bearer token", authorization)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("ConnectionState = %q, want connected", vm.ConnectionState)
	}
	history, err := state.ListStatusHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) < 2 {
		t.Fatalf("status history length = %d, want started and finished records", len(history))
	}
	if history[0].Kind != appstate.StatusKindCheckFinished || history[0].CheckResult != appstate.CheckResultSuccess {
		t.Fatalf("latest status = %#v, want successful check finish", history[0])
	}
	if strings.Contains(history[0].Message, "raw-device-token") || strings.Contains(history[0].Error, "raw-device-token") {
		t.Fatalf("status history leaked device token: %#v", history[0])
	}
	if sentinel.assertCalls == 0 {
		t.Fatalf("forbidden sync sentinel was not checked")
	}
}

func TestAC9StartSavesBackgroundPreferenceWithoutStartingSchedulerOrExtraction(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{token: "raw-device-token"}
	sentinel := &acceptanceForbiddenSyncSentinel{}
	if err := config.Save(ctx, appsettings.Config{APIURL: "https://crm.example.test", BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferencePaused); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	if err := state.AppendStatus(ctx, appstate.StatusRecord{
		ID:              "last-success",
		Kind:            appstate.StatusKindCheckFinished,
		ConnectionState: appstate.ConnectionStateSyncPaused,
		CheckResult:     appstate.CheckResultSuccess,
		OccurredAt:      time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("AppendStatus() error = %v", err)
	}
	app := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens, ForbiddenSync: sentinel})

	vm, err := app.StartBackgroundSync(ctx)
	if err != nil {
		t.Fatalf("StartBackgroundSync() error = %v", err)
	}

	saved, err := config.Load(ctx)
	if err != nil {
		t.Fatalf("config Load() error = %v", err)
	}
	if saved.BackgroundPreference != appsettings.BackgroundPreferenceEnabled {
		t.Fatalf("config background preference = %q, want enabled", saved.BackgroundPreference)
	}
	snapshot, err := state.LoadSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}
	if snapshot.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("state background preference = %q, want enabled", snapshot.BackgroundPreference)
	}
	if vm.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("view background preference = %q, want enabled", vm.BackgroundPreference)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("ConnectionState = %q, want connected", vm.ConnectionState)
	}
	if !hasAcceptanceAction(vm.Actions, "stop_background_sync", "Stop Background Sync") {
		t.Fatalf("actions = %#v, want Stop Background Sync", vm.Actions)
	}
	if sentinel.assertCalls == 0 {
		t.Fatalf("forbidden sync sentinel was not checked")
	}
}

func TestAC10StopSavesPausedPreferenceWithoutClearingURLOrToken(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{token: "raw-device-token"}
	sentinel := &acceptanceForbiddenSyncSentinel{}
	if err := config.Save(ctx, appsettings.Config{APIURL: "https://crm.example.test", BackgroundPreference: appsettings.BackgroundPreferenceEnabled}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	if err := state.AppendStatus(ctx, appstate.StatusRecord{
		ID:              "last-success",
		Kind:            appstate.StatusKindCheckFinished,
		ConnectionState: appstate.ConnectionStateConnected,
		CheckResult:     appstate.CheckResultSuccess,
		OccurredAt:      time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("AppendStatus() error = %v", err)
	}
	app := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens, ForbiddenSync: sentinel})

	vm, err := app.StopBackgroundSync(ctx)
	if err != nil {
		t.Fatalf("StopBackgroundSync() error = %v", err)
	}

	saved, err := config.Load(ctx)
	if err != nil {
		t.Fatalf("config Load() error = %v", err)
	}
	if saved.APIURL != "https://crm.example.test" {
		t.Fatalf("config API URL = %q, want unchanged URL", saved.APIURL)
	}
	if saved.BackgroundPreference != appsettings.BackgroundPreferencePaused {
		t.Fatalf("config background preference = %q, want paused", saved.BackgroundPreference)
	}
	snapshot, err := state.LoadSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}
	if snapshot.BackgroundPreference != appstate.BackgroundPreferencePaused {
		t.Fatalf("state background preference = %q, want paused", snapshot.BackgroundPreference)
	}
	if tokens.token != "raw-device-token" {
		t.Fatalf("device token = %q, want unchanged token", tokens.token)
	}
	if vm.BackgroundPreference != appstate.BackgroundPreferencePaused {
		t.Fatalf("view background preference = %q, want paused", vm.BackgroundPreference)
	}
	if vm.ConnectionState != appstate.ConnectionStateSyncPaused {
		t.Fatalf("ConnectionState = %q, want sync paused", vm.ConnectionState)
	}
	if !hasAcceptanceAction(vm.Actions, "start_background_sync", "Start Background Sync") {
		t.Fatalf("actions = %#v, want Start Background Sync", vm.Actions)
	}
	if sentinel.assertCalls == 0 {
		t.Fatalf("forbidden sync sentinel was not checked")
	}
}

func TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	var sawRevoke bool
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/sync-devices/current" {
			t.Fatalf("path = %s, want device revoke endpoint", r.URL.Path)
		}
		sawRevoke = true
		authorization = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{token: "raw-device-token"}
	if err := config.Save(ctx, appsettings.Config{APIURL: server.URL, BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	app := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens})

	vm, err := app.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if !sawRevoke {
		t.Fatalf("cloud revoke endpoint was not called")
	}
	if authorization != "Bearer raw-device-token" {
		t.Fatalf("Authorization = %q, want device bearer token", authorization)
	}
	if tokens.token != "" || tokens.deleteCalls != 1 {
		t.Fatalf("token=%q deleteCalls=%d, want deleted token", tokens.token, tokens.deleteCalls)
	}
	if vm.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want not paired", vm.ConnectionState)
	}
	history, err := state.ListStatusHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) == 0 || history[0].Kind != appstate.StatusKindDisconnect || history[0].CheckResult != appstate.CheckResultSuccess {
		t.Fatalf("latest status = %#v, want successful disconnect", history)
	}
	if strings.Contains(history[0].Message, "raw-device-token") || strings.Contains(history[0].Error, "raw-device-token") {
		t.Fatalf("disconnect status leaked token: %#v", history[0])
	}
}

func TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "offline for raw-device-token", http.StatusServiceUnavailable)
	}))
	server.Close()

	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{token: "raw-device-token"}
	if err := config.Save(ctx, appsettings.Config{APIURL: server.URL, BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	app := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens})

	vm, err := app.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if tokens.token != "" || tokens.deleteCalls != 1 {
		t.Fatalf("token=%q deleteCalls=%d, want deleted token", tokens.token, tokens.deleteCalls)
	}
	if vm.ConnectionState != appstate.ConnectionStateNotPaired {
		t.Fatalf("ConnectionState = %q, want not paired", vm.ConnectionState)
	}
	history, err := state.ListStatusHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) == 0 || history[0].Kind != appstate.StatusKindDisconnect || history[0].CheckResult != appstate.CheckResultUnreachable {
		t.Fatalf("latest status = %#v, want disconnect revocation failure", history)
	}
	if history[0].Error == "" {
		t.Fatalf("latest status error = empty, want revocation failure")
	}
	for _, surface := range []string{history[0].Message, history[0].Error, vm.Diagnostics.LastSanitizedError} {
		if strings.Contains(surface, "raw-device-token") {
			t.Fatalf("disconnect leaked token: %q", surface)
		}
	}
}

func TestAC13AppRestartReloadsLocalStateAndChecksKeychainTokenPresence(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	app, config, state, tokens := newPhase1AcceptanceApp(t)
	tokens.token = "raw-device-token"
	if _, err := app.SaveAPIURL(ctx, "https://crm.example.test"); err != nil {
		t.Fatalf("SaveAPIURL() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	checkedAt := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if err := state.AppendStatus(ctx, appstate.StatusRecord{
		ID:              "last-success",
		Kind:            appstate.StatusKindCheckFinished,
		ConnectionState: appstate.ConnectionStateConnected,
		CheckResult:     appstate.CheckResultSuccess,
		OccurredAt:      checkedAt,
	}); err != nil {
		t.Fatalf("AppendStatus() error = %v", err)
	}

	restarted := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens})
	vm, err := restarted.LoadStartupView(ctx)
	if err != nil {
		t.Fatalf("LoadStartupView() error = %v", err)
	}
	if vm.APIURL != "https://crm.example.test" {
		t.Fatalf("startup APIURL = %q, want persisted URL", vm.APIURL)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("startup state = %q, want %q", vm.ConnectionState, appstate.ConnectionStateConnected)
	}
	if vm.Diagnostics.LastSuccessfulCheck == nil || !vm.Diagnostics.LastSuccessfulCheck.Equal(checkedAt) {
		t.Fatalf("last successful check = %v, want %v", vm.Diagnostics.LastSuccessfulCheck, checkedAt)
	}
}

func TestAC14SecretHandlingRedactsTokenAndPairingCodeEverywhere(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, surface := range []string{"log", "config", "sqlite", "ui", "error"} {
		t.Run(surface, func(t *testing.T) {
			report, err := newPhase1AcceptanceAppOnly(t).InspectSecretSurfaces(context.Background(), appshell.SecretMaterial{
				DeviceToken: "raw-device-token",
				PairingCode: "PAIR-123",
			})
			if err != nil {
				t.Fatalf("InspectSecretSurfaces() error = %v", err)
			}
			assertNoSecretSurface(t, report, "raw-device-token", "PAIR-123")
		})
	}
}

func TestAC15CheckConnectionUpdatesVisibleStatusWithinTwoSecondsAfterResponse(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device":{"id":"device-1","user_id":"user-1"}}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	app := appshell.NewApp(appshell.Dependencies{
		ConfigStore: config,
		StateStore:  state,
		TokenStore:  &phase1TokenStore{token: "raw-device-token"},
		AppVersion:  "test",
	})
	if err := config.Save(ctx, appsettings.Config{APIURL: server.URL, BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
		t.Fatalf("config Save() error = %v", err)
	}
	if err := state.SaveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}

	started := time.Now()
	vm, err := app.CheckConnectionWithin(ctx, 2*time.Second)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("CheckConnectionWithin() error = %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("CheckConnectionWithin() elapsed = %v, want <= 2s", elapsed)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("ConnectionState = %q, want connected", vm.ConnectionState)
	}
}

func TestAC16StorageAndKeychainFailuresProduceRecoverableErrorsWithoutCrash(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	failures := []appshell.FailureMode{
		appshell.FailureConfigRead,
		appshell.FailureConfigWrite,
		appshell.FailureSQLiteOpen,
		appshell.FailureSQLiteWrite,
		appshell.FailureKeychainRead,
		appshell.FailureKeychainWrite,
	}
	for _, failure := range failures {
		t.Run(string(failure), func(t *testing.T) {
			if failure == appshell.FailureKeychainWrite {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"token":"raw-device-token"}`))
				}))
				defer server.Close()

				ctx := context.Background()
				app, _, _, _ := newPhase2PairingAcceptanceAppWithTokenStore(t, server.URL, &phase1TokenStore{
					saveErr: errors.New("keychain write failed for raw-device-token"),
				})
				vm, err := app.PairDevice(ctx, "PAIR-123")
				if err == nil {
					t.Fatalf("PairDevice() error = nil, want recoverable keychain write error")
				}
				if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
					t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, appstate.ConnectionStateRecoverableFailure)
				}
				if strings.Contains(vm.Diagnostics.LastSanitizedError, "raw-device-token") || strings.Contains(vm.Diagnostics.LastSanitizedError, "PAIR-123") {
					t.Fatalf("recoverable error leaked secret material: %q", vm.Diagnostics.LastSanitizedError)
				}
				return
			}
			if failure == appshell.FailureKeychainRead {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"token":"raw-device-token"}`))
				}))
				defer server.Close()

				ctx := context.Background()
				app, _, _, _ := newPhase2PairingAcceptanceAppWithTokenStore(t, server.URL, &phase1TokenStore{
					readErr: errors.New("keychain read failed for raw-device-token"),
				})
				vm, err := app.PairDevice(ctx, "PAIR-123")
				if err == nil {
					t.Fatalf("PairDevice() error = nil, want recoverable keychain read error")
				}
				if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
					t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, appstate.ConnectionStateRecoverableFailure)
				}
				if strings.Contains(vm.Diagnostics.LastSanitizedError, "raw-device-token") || strings.Contains(vm.Diagnostics.LastSanitizedError, "PAIR-123") {
					t.Fatalf("recoverable error leaked secret material: %q", vm.Diagnostics.LastSanitizedError)
				}
				return
			}
			vm, err := newPhase1AcceptanceAppOnly(t).RecoverFromLocalFailure(context.Background(), failure)
			if err == nil {
				t.Fatalf("RecoverFromLocalFailure(%q) error = nil, want recoverable error", failure)
			}
			if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
				t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, appstate.ConnectionStateRecoverableFailure)
			}
			if strings.Contains(vm.Diagnostics.LastSanitizedError, "raw-device-token") || strings.Contains(vm.Diagnostics.LastSanitizedError, "PAIR-123") {
				t.Fatalf("recoverable error leaked secret material: %q", vm.Diagnostics.LastSanitizedError)
			}
		})
	}
}

func TestAC17NativeUIRemainsCompactBackgroundUtility(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	shell, err := (appui.Presenter{App: newScaffoldApp()}).Render(context.Background())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	for _, field := range []string{"api_url", "pairing_code", "connection_state", "background_preference"} {
		if !hasAcceptanceField(shell.Fields, field) {
			t.Fatalf("fields = %#v, missing compact utility field %q", shell.Fields, field)
		}
	}
	for _, action := range []struct {
		id    string
		label string
	}{
		{id: "save_api_url", label: "Save API URL"},
		{id: "pair_device", label: "Pair Device"},
		{id: "check_connection", label: "Check Connection"},
		{id: "start_background_sync", label: "Start Background Sync"},
		{id: "disconnect", label: "Disconnect"},
	} {
		if !hasAcceptanceAction(shell.Actions, action.id, action.label) {
			t.Fatalf("actions = %#v, missing %s/%s", shell.Actions, action.id, action.label)
		}
	}
	assertNoNativeUtilityForbiddenSurface(t, shell)
}

func requireLocalSyncScaffoldAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE") != "1" {
		t.Skip(pendingLocalSyncAppShellSettings)
	}
}

func newScaffoldApp() *appshell.App {
	return appshell.NewApp(appshell.Dependencies{})
}

func newPhase1AcceptanceAppOnly(t *testing.T) *appshell.App {
	t.Helper()
	app, _, _, _ := newPhase1AcceptanceApp(t)
	return app
}

func newPhase1AcceptanceApp(t *testing.T) (*appshell.App, *appsettings.FileStore, *appstate.SQLiteStore, *phase1TokenStore) {
	t.Helper()
	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	tokens := &phase1TokenStore{}
	app := appshell.NewApp(appshell.Dependencies{ConfigStore: config, StateStore: state, TokenStore: tokens, AppVersion: "test"})
	return app, config, state, tokens
}

func newPhase2PairingAcceptanceApp(t *testing.T, apiURL string) (*appshell.App, *appsettings.FileStore, *appstate.SQLiteStore, *phase1TokenStore) {
	t.Helper()
	return newPhase2PairingAcceptanceAppWithTokenStore(t, apiURL, &phase1TokenStore{})
}

func newPhase2PairingAcceptanceAppWithTokenStore(t *testing.T, apiURL string, tokens *phase1TokenStore) (*appshell.App, *appsettings.FileStore, *appstate.SQLiteStore, *phase1TokenStore) {
	t.Helper()
	dir := t.TempDir()
	config := appsettings.NewFileStore(filepath.Join(dir, "config.json"))
	state := appstate.NewSQLiteStore(filepath.Join(dir, "app-state.sqlite"))
	app := appshell.NewApp(appshell.Dependencies{
		ConfigStore: config,
		StateStore:  state,
		TokenStore:  tokens,
		MetadataProvider: acceptanceMetadataProvider{metadata: api.DeviceMetadata{
			Name:       "Acceptance Mac",
			Hostname:   "acceptance-mac",
			Platform:   "darwin",
			AppVersion: "test",
		}},
		AppVersion: "test",
	})
	if apiURL != "" {
		if err := config.Save(context.Background(), appsettings.Config{APIURL: apiURL, BackgroundPreference: appsettings.BackgroundPreferencePaused}); err != nil {
			t.Fatalf("config Save() error = %v", err)
		}
	}
	return app, config, state, tokens
}

type phase1TokenStore struct {
	token       string
	saveErr     error
	readErr     error
	deleteErr   error
	saveCalls   int
	deleteCalls int
}

func (s *phase1TokenStore) SaveDeviceToken(token string) error {
	s.saveCalls++
	if s.saveErr != nil {
		return s.saveErr
	}
	s.token = token
	return nil
}

func (s *phase1TokenStore) DeviceToken() (string, error) {
	if s.readErr != nil {
		return "", s.readErr
	}
	if s.token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *phase1TokenStore) DeleteDeviceToken() error {
	s.deleteCalls++
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.token = ""
	return nil
}

type acceptanceMetadataProvider struct {
	metadata api.DeviceMetadata
}

func (p acceptanceMetadataProvider) Metadata(ctx context.Context) (api.DeviceMetadata, error) {
	return p.metadata, nil
}

type acceptanceForbiddenSyncSentinel struct {
	assertCalls int
}

func (s *acceptanceForbiddenSyncSentinel) AssertNotCalled() error {
	s.assertCalls++
	return nil
}

func hasAcceptanceAction(actions []appshell.Action, id, label string) bool {
	for _, action := range actions {
		if action.ID == id && action.Label == label {
			return true
		}
	}
	return false
}

func hasAcceptanceField(fields []appui.Field, id string) bool {
	for _, field := range fields {
		if field.ID == id {
			return true
		}
	}
	return false
}

func assertNoNativeUtilityForbiddenSurface(t *testing.T, shell appui.ShellViewModel) {
	t.Helper()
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
	joined := strings.ToLower(strings.Join(values, " "))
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
			t.Fatalf("native utility shell contains forbidden surface %q: %#v", forbidden, shell)
		}
	}
	if len(shell.ForbiddenViews) != 0 {
		t.Fatalf("ForbiddenViews = %#v, want none", shell.ForbiddenViews)
	}
}

func assertNoSecretSurface(t *testing.T, report appshell.SecretSurfaceReport, secrets ...string) {
	t.Helper()
	surfaces := append([]string{}, report.Logs...)
	surfaces = append(surfaces, report.ConfigRows...)
	surfaces = append(surfaces, report.SQLiteRows...)
	surfaces = append(surfaces, report.UIStrings...)
	surfaces = append(surfaces, report.ErrorStrings...)
	for _, surface := range surfaces {
		for _, secret := range secrets {
			if strings.Contains(surface, secret) {
				t.Fatalf("surface leaked %q: %q", secret, surface)
			}
		}
	}
}

func expectGoodRed(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, appshell.ErrNotImplemented) {
		t.Fatalf("acceptance test reached scaffold with error %v, want %v", err, appshell.ErrNotImplemented)
	}
	t.Fatalf("good red: %v", err)
}

func keysOf(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func assertNoHumanCredentialFields(t *testing.T, fields []string) {
	t.Helper()
	for _, field := range fields {
		normalized := strings.ToLower(strings.ReplaceAll(field, "_", ""))
		switch {
		case strings.Contains(normalized, "username"):
			t.Fatalf("human credential field present: %q", field)
		case strings.Contains(normalized, "password"):
			t.Fatalf("human credential field present: %q", field)
		case strings.Contains(normalized, "cognito"):
			t.Fatalf("human credential field present: %q", field)
		}
	}
}
