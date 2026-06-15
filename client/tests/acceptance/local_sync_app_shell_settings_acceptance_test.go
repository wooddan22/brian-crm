package acceptance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

	_, err := newScaffoldApp().PairDevice(context.Background(), "PAIR-123")
	expectGoodRed(t, err)
}

func TestAC3PairingFailureDoesNotStoreTokenAndShowsSanitizedError(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, codeState := range []string{"expired", "invalid", "already-used"} {
		t.Run(codeState, func(t *testing.T) {
			_, err := newScaffoldApp().PairDevice(context.Background(), "submitted-"+codeState)
			expectGoodRed(t, err)
		})
	}
}

func TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, action := range []string{"pair", "check connection"} {
		t.Run(action, func(t *testing.T) {
			_, err := newScaffoldApp().InspectHumanCredentialSurfaces(context.Background())
			expectGoodRed(t, err)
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

	_, err := newScaffoldApp().Diagnostics(context.Background())
	expectGoodRed(t, err)
}

func TestAC8CheckConnectionUpdatesCloudStatusHistoryWithoutScanningOrUploading(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().CheckConnection(context.Background())
	expectGoodRed(t, err)
}

func TestAC9StartSavesBackgroundPreferenceWithoutStartingSchedulerOrExtraction(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().StartBackgroundSync(context.Background())
	expectGoodRed(t, err)
}

func TestAC10StopSavesPausedPreferenceWithoutClearingURLOrToken(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)
	t.Skip("pending: AC-10 background Stop command completes in Phase 5")

	_, err := newScaffoldApp().StopBackgroundSync(context.Background())
	expectGoodRed(t, err)
}

func TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)
	t.Skip("pending: AC-11 disconnect flow completes in Phase 6")

	_, err := newScaffoldApp().Disconnect(context.Background())
	expectGoodRed(t, err)
}

func TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)
	t.Skip("pending: AC-12 disconnect flow completes in Phase 6")

	_, err := newScaffoldApp().Disconnect(context.Background())
	expectGoodRed(t, err)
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
	t.Skip("pending: AC-15 Check Connection responsiveness completes in Phase 4")

	_, err := newScaffoldApp().CheckConnectionWithin(context.Background(), 2*time.Second)
	expectGoodRed(t, err)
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
			if failure == appshell.FailureKeychainRead || failure == appshell.FailureKeychainWrite {
				t.Skip("pending: AC-16 Keychain action failure recovery completes in later phases")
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
	t.Skip("pending: AC-17 native utility shell completes in Phase 7")

	_, err := (appui.Presenter{App: newScaffoldApp()}).Render(context.Background())
	expectGoodRed(t, err)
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

type phase1TokenStore struct {
	token string
}

func (s *phase1TokenStore) SaveDeviceToken(token string) error {
	s.token = token
	return nil
}

func (s *phase1TokenStore) DeviceToken() (string, error) {
	if s.token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *phase1TokenStore) DeleteDeviceToken() error {
	s.token = ""
	return nil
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
