package acceptance

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
)

const pendingLocalSyncAppShellSettings = "pending: Local Sync App Shell + Settings not yet implemented"

func TestAC1SaveAPIURLPersistsNonSecretConfigAndFeedsFutureActions(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().SaveAPIURL(context.Background(), "https://crm.example.test")
	expectGoodRed(t, err)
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

	_, err := newScaffoldApp().InspectLocalStorageBoundaries(context.Background())
	expectGoodRed(t, err)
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

	_, err := newScaffoldApp().StopBackgroundSync(context.Background())
	expectGoodRed(t, err)
}

func TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().Disconnect(context.Background())
	expectGoodRed(t, err)
}

func TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().Disconnect(context.Background())
	expectGoodRed(t, err)
}

func TestAC13AppRestartReloadsLocalStateAndChecksKeychainTokenPresence(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	_, err := newScaffoldApp().LoadStartupView(context.Background())
	expectGoodRed(t, err)
}

func TestAC14SecretHandlingRedactsTokenAndPairingCodeEverywhere(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

	for _, surface := range []string{"log", "config", "sqlite", "ui", "error"} {
		t.Run(surface, func(t *testing.T) {
			_, err := newScaffoldApp().InspectSecretSurfaces(context.Background(), appshell.SecretMaterial{
				DeviceToken: "raw-device-token",
				PairingCode: "PAIR-123",
			})
			expectGoodRed(t, err)
		})
	}
}

func TestAC15CheckConnectionUpdatesVisibleStatusWithinTwoSecondsAfterResponse(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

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
			_, err := newScaffoldApp().RecoverFromLocalFailure(context.Background(), failure)
			expectGoodRed(t, err)
		})
	}
}

func TestAC17NativeUIRemainsCompactBackgroundUtility(t *testing.T) {
	requireLocalSyncScaffoldAcceptance(t)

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

func expectGoodRed(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, appshell.ErrNotImplemented) {
		t.Fatalf("acceptance test reached scaffold with error %v, want %v", err, appshell.ErrNotImplemented)
	}
	t.Fatalf("good red: %v", err)
}
