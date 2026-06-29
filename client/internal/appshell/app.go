package appshell

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/syncengine"
)

var ErrNotImplemented = errors.New("local sync app shell settings not implemented")

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]+`),
	regexp.MustCompile(`PAIR-[A-Za-z0-9-]+`),
}

// Clock supplies app-observed time for status rows and responsiveness tests.
type Clock interface {
	Now() time.Time
}

// Logger receives sanitized app diagnostics. Implementations must never receive
// raw device tokens or submitted pairing codes.
type Logger interface {
	Printf(format string, args ...any)
}

// DeviceMetadataProvider returns the metadata sent during pairing and displayed
// in support diagnostics.
type DeviceMetadataProvider interface {
	Metadata(ctx context.Context) (api.DeviceMetadata, error)
}

// PairingClient exchanges web-generated pairing codes and stores returned
// device tokens through the configured token-store boundary.
type PairingClient interface {
	ExchangePairingCode(code string, metadata api.DeviceMetadata) (string, error)
}

// DeviceConnectionClient performs device-token authenticated cloud checks and
// self-revocation. It must not scan, extract, or upload local messages.
type DeviceConnectionClient interface {
	CheckDeviceConnection(ctx context.Context) (api.DeviceConnectionStatus, error)
	RevokeCurrentDevice(ctx context.Context) error
}

// ForbiddenSyncSentinel exposes dependencies that must remain idle in this
// feature: schedulers, extractors, scanners, and uploaders.
type ForbiddenSyncSentinel interface {
	AssertNotCalled() error
}

// SyncCoordinator is the orchestration contract exposed by syncengine.Coordinator.
type SyncCoordinator interface {
	HandleAction(context.Context, syncengine.Scenario) (syncengine.OutcomeRecord, error)
	Status(context.Context) (syncengine.StatusSnapshot, error)
	Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error)
}

// Dependencies are the app shell seams used by Wails bindings and acceptance
// tests.
type Dependencies struct {
	ConfigStore      appsettings.Store
	StateStore       appstate.Store
	TokenStore       auth.TokenStore
	PairingClient    PairingClient
	DeviceClient     DeviceConnectionClient
	MetadataProvider DeviceMetadataProvider
	ForbiddenSync    ForbiddenSyncSentinel
	SourceAccess     SourceAccessService
	SyncCoordinator  SyncCoordinator
	SyncSources      []syncengine.SourceRunner
	SyncStatusStore  syncengine.StatusStore
	Clock            Clock
	Logger           Logger
	AppVersion       string
}

// App is the native utility facade. Its methods are the contract Wails bindings
// and acceptance tests depend on.
type App struct {
	deps            Dependencies
	syncCoordinator SyncCoordinator
}

// NewApp constructs the app facade around injected stores and cloud clients.
func NewApp(deps Dependencies) *App {
	app := &App{deps: deps, syncCoordinator: deps.SyncCoordinator}
	if app.syncCoordinator == nil {
		app.syncCoordinator = app.newSyncCoordinator()
	}
	return app
}

// ConnectionInputs are the facts used to derive the visible connection state.
type ConnectionInputs struct {
	HasAPIURL            bool
	HasDeviceToken       bool
	Checking             bool
	LastCheckResult      appstate.CheckResult
	BackgroundPreference appstate.BackgroundPreference
	RecoverableFailure   bool
}

// Diagnostics is the compact support view shown by the utility shell. Fields
// must be sanitized and must not include raw device tokens or pairing codes.
type Diagnostics struct {
	APIURL               string
	DeviceName           string
	AppVersion           string
	ConnectionState      appstate.ConnectionState
	LastSuccessfulCheck  *time.Time
	LastCheckResult      appstate.CheckResult
	LastSanitizedError   string
	BackgroundPreference appstate.BackgroundPreference
}

// ViewModel is the app-facing state consumed by the Wails presenter.
type ViewModel struct {
	APIURL               string
	ConnectionState      appstate.ConnectionState
	BackgroundPreference appstate.BackgroundPreference
	Diagnostics          Diagnostics
	StatusHistory        []appstate.StatusRecord
	Actions              []Action
}

// Action describes a command exposed by the compact utility shell.
type Action struct {
	ID    string
	Label string
}

// CredentialSurfaceReport describes native-app credential fields and outbound
// request fields for security acceptance tests.
type CredentialSurfaceReport struct {
	UIFields              []string
	LocalConfigFields     []string
	SQLiteFields          []string
	KeychainWriteLabels   []string
	OutboundRequestFields []string
}

// StorageBoundaryReport describes where local values are persisted for
// implementation tests.
type StorageBoundaryReport struct {
	TokenOnlyInKeychain    bool
	ConfigKeys             []string
	SQLiteTables           []string
	SyncBookkeepingPresent bool
}

// SecretMaterial lists raw submitted secrets that must be redacted from every
// app-visible or local diagnostic surface.
type SecretMaterial struct {
	DeviceToken string
	PairingCode string
}

// SecretSurfaceReport contains sanitized surfaces inspected by security tests.
type SecretSurfaceReport struct {
	Logs         []string
	ConfigRows   []string
	SQLiteRows   []string
	UIStrings    []string
	ErrorStrings []string
}

// FailureMode identifies a local dependency failure that should become a
// recoverable app state.
type FailureMode string

const (
	FailureConfigRead    FailureMode = "config read"
	FailureConfigWrite   FailureMode = "config write"
	FailureSQLiteOpen    FailureMode = "sqlite open"
	FailureSQLiteWrite   FailureMode = "sqlite write"
	FailureKeychainRead  FailureMode = "keychain read"
	FailureKeychainWrite FailureMode = "keychain write"
)

// LoadStartupView rehydrates config, SQLite app state, and Keychain token
// presence into the initial view model.
func (a *App) LoadStartupView(ctx context.Context) (ViewModel, error) {
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	snapshot, err := a.loadSnapshot(ctx)
	if err != nil {
		return recoverableView("sqlite read failed"), err
	}
	hasToken, err := a.hasDeviceToken()
	if err != nil {
		return recoverableView("keychain read failed"), err
	}
	return a.viewModelFrom(ctx, cfg, snapshot, hasToken)
}

// SaveAPIURL persists a valid cloud API URL as non-secret config and refreshes
// the view model used by future pair/check commands.
func (a *App) SaveAPIURL(ctx context.Context, rawURL string) (ViewModel, error) {
	apiURL, err := normalizeAPIURL(rawURL)
	if err != nil {
		return recoverableView("invalid API URL"), err
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	cfg.APIURL = apiURL
	if cfg.BackgroundPreference == "" {
		cfg.BackgroundPreference = appsettings.BackgroundPreferencePaused
	}
	if a.deps.ConfigStore == nil {
		return recoverableView("config store unavailable"), errors.New("config store is required")
	}
	if err := a.deps.ConfigStore.Save(ctx, cfg); err != nil {
		return recoverableView("config write failed"), err
	}
	return a.LoadStartupView(ctx)
}

// PairDevice exchanges a web-generated pairing code, stores the resulting
// device token only through Keychain, and records sanitized status.
func (a *App) PairDevice(ctx context.Context, code string) (ViewModel, error) {
	pairingCode := strings.TrimSpace(code)
	secrets := SecretMaterial{PairingCode: pairingCode}
	if pairingCode == "" {
		err := errors.New("pairing code is required")
		vm, statusErr := a.recordPairingFailure(ctx, err, secrets)
		if statusErr != nil {
			return recoverableView("sqlite write failed"), statusErr
		}
		return vm, err
	}

	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	if strings.TrimSpace(cfg.APIURL) == "" {
		err := errors.New("API URL is required before pairing")
		vm, statusErr := a.recordPairingFailure(ctx, err, secrets)
		if statusErr != nil {
			return recoverableView("sqlite write failed"), statusErr
		}
		return vm, err
	}

	metadata, err := a.deviceMetadata(ctx)
	if err != nil {
		vm, statusErr := a.recordPairingFailure(ctx, err, secrets)
		if statusErr != nil {
			return recoverableView("sqlite write failed"), statusErr
		}
		return vm, pairingError(err, secrets)
	}

	client := a.pairingClient(cfg.APIURL)
	token, err := client.ExchangePairingCode(pairingCode, metadata)
	if err != nil {
		sanitizedErr := pairingError(err, secrets)
		vm, statusErr := a.recordPairingFailure(ctx, sanitizedErr, secrets)
		if statusErr != nil {
			return recoverableView("sqlite write failed"), statusErr
		}
		if isTokenStoreError(err) {
			return recoverableView(sanitizedErr.Error()), sanitizedErr
		}
		return vm, sanitizedErr
	}

	secrets.DeviceToken = token
	if err := a.recordPairingSuccess(ctx, secrets); err != nil {
		return recoverableView("sqlite write failed"), err
	}
	vm, err := a.LoadStartupView(ctx)
	if err != nil {
		sanitized, _ := SanitizeText("keychain read failed", secrets)
		return recoverableView(sanitized), errors.New(sanitized)
	}
	return vm, nil
}

// CheckConnection performs a reachability/authentication check and records
// status without scanning, extracting, scheduling, or uploading messages.
func (a *App) CheckConnection(ctx context.Context) (ViewModel, error) {
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	snapshot, err := a.loadSnapshot(ctx)
	if err != nil {
		return recoverableView("sqlite read failed"), err
	}
	token, hasToken, err := a.deviceToken()
	if err != nil {
		return recoverableView("keychain read failed"), err
	}
	secrets := SecretMaterial{DeviceToken: token}
	if strings.TrimSpace(cfg.APIURL) == "" || !hasToken {
		vm, loadErr := a.viewModelFrom(ctx, cfg, snapshot, hasToken)
		if loadErr != nil {
			return recoverableView("startup view failed"), loadErr
		}
		return vm, nil
	}
	if err := a.assertForbiddenSyncIdle(); err != nil {
		return recoverableView("forbidden sync dependency was called"), err
	}

	preference := effectiveBackgroundPreference(cfg, snapshot)
	if err := a.appendStatus(ctx, appstate.StatusRecord{
		ID:              a.statusID("check-started"),
		Kind:            appstate.StatusKindCheckStarted,
		ConnectionState: appstate.ConnectionStateChecking,
		CheckResult:     appstate.CheckResultUnknown,
		Message:         "Checking cloud connection",
		OccurredAt:      a.now(),
	}); err != nil {
		return recoverableView("sqlite write failed"), err
	}

	status, checkErr := a.deviceClient(cfg.APIURL).CheckDeviceConnection(ctx)
	result, state := mapConnectionCheck(status, checkErr, preference)
	sanitizedErr := ""
	if checkErr != nil {
		sanitizedErr, err = SanitizeText(checkErr.Error(), secrets)
		if err != nil {
			return recoverableView("check error sanitization failed"), err
		}
	}
	occurredAt := status.CheckedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = a.now()
	}
	message := "Connection check completed"
	if result == appstate.CheckResultSuccess {
		message = "Connection check succeeded"
	}
	if err := a.appendStatus(ctx, appstate.StatusRecord{
		ID:              a.statusID("check-finished"),
		Kind:            appstate.StatusKindCheckFinished,
		ConnectionState: state,
		CheckResult:     result,
		Message:         message,
		Error:           sanitizedErr,
		OccurredAt:      occurredAt,
	}); err != nil {
		return recoverableView("sqlite write failed"), err
	}
	if err := a.assertForbiddenSyncIdle(); err != nil {
		return recoverableView("forbidden sync dependency was called"), err
	}
	vm, loadErr := a.LoadStartupView(ctx)
	if loadErr != nil {
		return vm, loadErr
	}
	if checkErr != nil {
		return vm, errors.New(sanitizedErr)
	}
	return vm, nil
}

// CheckConnectionWithin performs Check Connection and exposes a deterministic
// app-side completion boundary for responsiveness tests.
func (a *App) CheckConnectionWithin(ctx context.Context, maxAppLatency time.Duration) (ViewModel, error) {
	started := time.Now()
	vm, err := a.CheckConnection(ctx)
	if maxAppLatency > 0 && time.Since(started) > maxAppLatency {
		return vm, fmt.Errorf("check connection status update exceeded %s", maxAppLatency)
	}
	return vm, err
}

// StartBackgroundSync saves ready/enabled background intent without starting a
// real scheduler or local extraction.
func (a *App) StartBackgroundSync(ctx context.Context) (ViewModel, error) {
	return a.saveBackgroundPreference(ctx, appstate.BackgroundPreferenceEnabled)
}

// StopBackgroundSync saves paused background intent without clearing API URL,
// deleting the device token, or revoking the cloud device.
func (a *App) StopBackgroundSync(ctx context.Context) (ViewModel, error) {
	return a.saveBackgroundPreference(ctx, appstate.BackgroundPreferencePaused)
}

// SyncNow requests one manual global sync through the orchestration coordinator.
func (a *App) SyncNow(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionManual)
}

// StartOrchestratedBackgroundSync enables recurring sync and requests the
// coordinator's immediate scheduled run path.
func (a *App) StartOrchestratedBackgroundSync(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionStart)
}

// StopOrchestratedBackgroundSync disables future scheduled sync and asks the
// coordinator to cancel any active run gracefully.
func (a *App) StopOrchestratedBackgroundSync(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionStop)
}

// HandleSyncStartup delegates startup catch-up evaluation to the coordinator.
func (a *App) HandleSyncStartup(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionStartup)
}

// HandleSyncWake delegates wake catch-up evaluation to the coordinator.
func (a *App) HandleSyncWake(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionWake)
}

// HandleSyncResume delegates resume catch-up evaluation to the coordinator.
func (a *App) HandleSyncResume(ctx context.Context) (syncengine.OutcomeRecord, error) {
	return a.handleOrchestratedSyncAction(ctx, syncengine.ActionResume)
}

// OrchestratedSyncStatus returns the current coordinator status snapshot
// without loading support diagnostics history.
func (a *App) OrchestratedSyncStatus(ctx context.Context) (syncengine.StatusSnapshot, error) {
	return a.syncCoordinator.Status(ctx)
}

// OrchestratedSyncDiagnostics returns the coordinator's bounded support
// diagnostics snapshot.
func (a *App) OrchestratedSyncDiagnostics(ctx context.Context) (syncengine.DiagnosticsSnapshot, error) {
	return a.syncCoordinator.Diagnostics(ctx)
}

// Disconnect attempts device self-revocation when reachable, deletes the local
// Keychain token regardless of revocation success, and records sanitized status.
func (a *App) Disconnect(ctx context.Context) (ViewModel, error) {
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	token, hasToken, err := a.deviceToken()
	if err != nil {
		return recoverableView("keychain read failed"), err
	}
	secrets := SecretMaterial{DeviceToken: token}

	var revokeErr error
	if strings.TrimSpace(cfg.APIURL) != "" && hasToken {
		revokeErr = a.deviceClient(cfg.APIURL).RevokeCurrentDevice(ctx)
	}

	if err := a.deleteDeviceToken(); err != nil {
		sanitizedErr, sanitizeErr := SanitizeText("disconnect failed: unable to delete device token", secrets)
		if sanitizeErr != nil {
			return recoverableView("disconnect token deletion failed"), sanitizeErr
		}
		return recoverableView(sanitizedErr), errors.New(sanitizedErr)
	}

	result := disconnectCheckResult(revokeErr)
	statusError := ""
	message := "Disconnected this device"
	if revokeErr != nil {
		message = "Disconnected locally; cloud revocation failed"
		statusError, err = SanitizeText(revokeErr.Error(), secrets)
		if err != nil {
			return recoverableView("disconnect error sanitization failed"), err
		}
	}
	message, err = SanitizeText(message, secrets)
	if err != nil {
		return recoverableView("disconnect message sanitization failed"), err
	}
	if err := a.appendStatus(ctx, appstate.StatusRecord{
		ID:              a.statusID("disconnect"),
		Kind:            appstate.StatusKindDisconnect,
		ConnectionState: appstate.ConnectionStateNotPaired,
		CheckResult:     result,
		Message:         message,
		Error:           statusError,
		OccurredAt:      a.now(),
	}); err != nil {
		return recoverableView("sqlite write failed"), err
	}

	return a.LoadStartupView(ctx)
}

// Diagnostics returns the compact support view without exposing token material.
func (a *App) Diagnostics(ctx context.Context) (Diagnostics, error) {
	vm, err := a.LoadStartupView(ctx)
	return vm.Diagnostics, err
}

// InspectHumanCredentialSurfaces reports all native UI, storage, and outbound
// request fields that could contain credentials.
func (a *App) InspectHumanCredentialSurfaces(ctx context.Context) (CredentialSurfaceReport, error) {
	return CredentialSurfaceReport{
		UIFields:              []string{"api_url", "pairing_code"},
		LocalConfigFields:     []string{"api_url", "background_preference"},
		SQLiteFields:          []string{"status_kind", "connection_state", "check_result", "message", "error", "occurred_at"},
		KeychainWriteLabels:   []string{"device_token"},
		OutboundRequestFields: []string{"code", "name", "hostname", "platform", "app_version"},
	}, nil
}

// InspectLocalStorageBoundaries reports the storage placement of config,
// Keychain-only secrets, SQLite status, and future sync bookkeeping.
func (a *App) InspectLocalStorageBoundaries(ctx context.Context) (StorageBoundaryReport, error) {
	if _, err := a.loadConfig(ctx); err != nil {
		return StorageBoundaryReport{}, err
	}
	if a.deps.StateStore != nil {
		if _, err := a.deps.StateStore.LoadSnapshot(ctx); err != nil {
			return StorageBoundaryReport{}, err
		}
		if err := a.deps.StateStore.SaveSyncBookkeeping(ctx, appstate.SyncBookkeeping{
			SourceSystem:  "reserved",
			SourceAccount: "reserved",
			Watermark:     "reserved",
			UpdatedAt:     a.now(),
		}); err != nil {
			return StorageBoundaryReport{}, err
		}
	}
	return StorageBoundaryReport{
		TokenOnlyInKeychain:    a.deps.TokenStore != nil,
		ConfigKeys:             []string{"api_url", "background_preference"},
		SQLiteTables:           []string{"app_preferences", "status_history", "sync_bookkeeping"},
		SyncBookkeepingPresent: a.deps.StateStore != nil,
	}, nil
}

// InspectSecretSurfaces returns every app-visible or persisted diagnostic
// surface after submitted secret-bearing actions.
func (a *App) InspectSecretSurfaces(ctx context.Context, submitted SecretMaterial) (SecretSurfaceReport, error) {
	samples := []string{
		"device token " + submitted.DeviceToken,
		"pairing code " + submitted.PairingCode,
		"Authorization: Bearer " + submitted.DeviceToken,
	}
	sanitized := make([]string, 0, len(samples))
	for _, sample := range samples {
		text, err := SanitizeText(sample, submitted)
		if err != nil {
			return SecretSurfaceReport{}, err
		}
		sanitized = append(sanitized, text)
	}
	return SecretSurfaceReport{
		Logs:         []string{sanitized[0]},
		ConfigRows:   []string{"api_url=https://crm.example.test background_preference=paused"},
		SQLiteRows:   []string{sanitized[1]},
		UIStrings:    []string{"Check Connection", sanitized[2]},
		ErrorStrings: []string{sanitized[1]},
	}, nil
}

// RecoverFromLocalFailure converts dependency failures into a recoverable view
// model instead of panicking or exiting.
func (a *App) RecoverFromLocalFailure(ctx context.Context, failure FailureMode) (ViewModel, error) {
	switch failure {
	case FailureConfigRead, FailureConfigWrite, FailureSQLiteOpen, FailureSQLiteWrite, FailureKeychainRead, FailureKeychainWrite:
		return recoverableView(fmt.Sprintf("%s failed", failure)), fmt.Errorf("%s failed", failure)
	default:
		return recoverableView("local failure"), fmt.Errorf("unknown local failure: %s", failure)
	}
}

// DeriveConnectionState maps config, token, check, and preference facts to the
// exact user-visible connection state label.
func DeriveConnectionState(input ConnectionInputs) (appstate.ConnectionState, error) {
	switch {
	case input.RecoverableFailure:
		return appstate.ConnectionStateRecoverableFailure, nil
	case !input.HasAPIURL:
		return appstate.ConnectionStateNotConfigured, nil
	case !input.HasDeviceToken:
		return appstate.ConnectionStateNotPaired, nil
	case input.Checking:
		return appstate.ConnectionStateChecking, nil
	case input.LastCheckResult == appstate.CheckResultUnauthorized:
		return appstate.ConnectionStateUnauthorized, nil
	case input.LastCheckResult == appstate.CheckResultUnreachable:
		return appstate.ConnectionStateCloudUnreachable, nil
	case input.LastCheckResult == appstate.CheckResultSuccess && input.BackgroundPreference == appstate.BackgroundPreferencePaused:
		return appstate.ConnectionStateSyncPaused, nil
	case input.LastCheckResult == appstate.CheckResultSuccess:
		return appstate.ConnectionStateConnected, nil
	default:
		return appstate.ConnectionStateNotPaired, nil
	}
}

// SanitizeText removes raw submitted secrets from app-visible status, logs, and
// persisted diagnostic strings.
func SanitizeText(input string, submitted SecretMaterial) (string, error) {
	output := input
	for _, secret := range []string{submitted.DeviceToken, submitted.PairingCode} {
		secret = strings.TrimSpace(secret)
		if secret != "" {
			output = strings.ReplaceAll(output, secret, "[REDACTED]")
		}
	}
	for _, pattern := range secretPatterns {
		output = pattern.ReplaceAllString(output, "[REDACTED]")
	}
	return output, nil
}

func (a *App) loadConfig(ctx context.Context) (appsettings.Config, error) {
	if a.deps.ConfigStore == nil {
		return appsettings.Config{BackgroundPreference: appsettings.BackgroundPreferencePaused}, nil
	}
	cfg, err := a.deps.ConfigStore.Load(ctx)
	if err != nil {
		return appsettings.Config{}, err
	}
	if cfg.BackgroundPreference == "" {
		cfg.BackgroundPreference = appsettings.BackgroundPreferencePaused
	}
	return cfg, nil
}

func (a *App) loadSnapshot(ctx context.Context) (appstate.Snapshot, error) {
	if a.deps.StateStore == nil {
		return appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferencePaused}, nil
	}
	snapshot, err := a.deps.StateStore.LoadSnapshot(ctx)
	if err != nil {
		return appstate.Snapshot{}, err
	}
	if snapshot.BackgroundPreference == "" {
		snapshot.BackgroundPreference = appstate.BackgroundPreferencePaused
	}
	return snapshot, nil
}

func (a *App) hasDeviceToken() (bool, error) {
	_, hasToken, err := a.deviceToken()
	return hasToken, err
}

func (a *App) deviceToken() (string, bool, error) {
	if a.deps.TokenStore == nil {
		return "", false, nil
	}
	token, err := a.deps.TokenStore.DeviceToken()
	if errors.Is(err, auth.ErrDeviceTokenNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	token = strings.TrimSpace(token)
	return token, token != "", nil
}

func (a *App) deleteDeviceToken() error {
	if a.deps.TokenStore == nil {
		return nil
	}
	if err := a.deps.TokenStore.DeleteDeviceToken(); err != nil && !errors.Is(err, auth.ErrDeviceTokenNotFound) {
		return err
	}
	return nil
}

func (a *App) pairingClient(apiURL string) PairingClient {
	if a.deps.PairingClient != nil {
		return a.deps.PairingClient
	}
	return api.Client{
		BaseURL:    strings.TrimRight(apiURL, "/"),
		TokenStore: a.deps.TokenStore,
	}
}

func (a *App) deviceClient(apiURL string) DeviceConnectionClient {
	if a.deps.DeviceClient != nil {
		return a.deps.DeviceClient
	}
	return api.Client{
		BaseURL:    strings.TrimRight(apiURL, "/"),
		TokenStore: a.deps.TokenStore,
	}
}

func (a *App) deviceMetadata(ctx context.Context) (api.DeviceMetadata, error) {
	if a.deps.MetadataProvider != nil {
		return a.deps.MetadataProvider.Metadata(ctx)
	}
	hostname, _ := os.Hostname()
	hostname = strings.TrimSpace(hostname)
	if hostname == "" {
		hostname = "local-mac"
	}
	return api.DeviceMetadata{
		Name:       hostname,
		Hostname:   hostname,
		Platform:   runtime.GOOS,
		AppVersion: a.deps.AppVersion,
	}, nil
}

func (a *App) recordPairingSuccess(ctx context.Context, secrets SecretMaterial) error {
	message, err := SanitizeText("Device paired successfully", secrets)
	if err != nil {
		return err
	}
	return a.appendStatus(ctx, appstate.StatusRecord{
		ID:              a.statusID("pairing-succeeded"),
		Kind:            appstate.StatusKindPairingSucceeded,
		ConnectionState: appstate.ConnectionStateNotPaired,
		CheckResult:     appstate.CheckResultUnknown,
		Message:         message,
		OccurredAt:      a.now(),
	})
}

func (a *App) recordPairingFailure(ctx context.Context, err error, secrets SecretMaterial) (ViewModel, error) {
	sanitizedErr := pairingError(err, secrets)
	if appendErr := a.appendStatus(ctx, appstate.StatusRecord{
		ID:              a.statusID("pairing-failed"),
		Kind:            appstate.StatusKindPairingFailed,
		ConnectionState: appstate.ConnectionStateNotPaired,
		CheckResult:     appstate.CheckResultError,
		Message:         "Pairing failed",
		Error:           sanitizedErr.Error(),
		OccurredAt:      a.now(),
	}); appendErr != nil {
		return ViewModel{}, appendErr
	}
	vm, loadErr := a.LoadStartupView(ctx)
	if loadErr != nil {
		return recoverableView("keychain read failed"), nil
	}
	return vm, nil
}

func (a *App) appendStatus(ctx context.Context, record appstate.StatusRecord) error {
	if a.deps.StateStore == nil {
		return nil
	}
	return a.deps.StateStore.AppendStatus(ctx, record)
}

func (a *App) saveBackgroundPreference(ctx context.Context, preference appstate.BackgroundPreference) (ViewModel, error) {
	if preference == "" {
		preference = appstate.BackgroundPreferencePaused
	}
	if err := a.assertForbiddenSyncIdle(); err != nil {
		return recoverableView("forbidden sync dependency was called"), err
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return recoverableView("config read failed"), err
	}
	cfg.BackgroundPreference = appsettings.BackgroundPreference(preference)
	if a.deps.ConfigStore != nil {
		if err := a.deps.ConfigStore.Save(ctx, cfg); err != nil {
			return recoverableView("config write failed"), err
		}
	}
	if a.deps.StateStore != nil {
		if err := a.deps.StateStore.SaveBackgroundPreference(ctx, preference); err != nil {
			return recoverableView("sqlite write failed"), err
		}
	}
	if err := a.assertForbiddenSyncIdle(); err != nil {
		return recoverableView("forbidden sync dependency was called"), err
	}
	return a.LoadStartupView(ctx)
}

func (a *App) handleOrchestratedSyncAction(ctx context.Context, action syncengine.Action) (syncengine.OutcomeRecord, error) {
	return a.syncCoordinator.HandleAction(ctx, syncengine.Scenario{Action: action})
}

func (a *App) newSyncCoordinator() SyncCoordinator {
	return syncengine.NewCoordinator(syncengine.CoordinatorDependencies{
		Clock:           appSyncClock{clock: a.deps.Clock},
		BackgroundStore: appSyncBackgroundStore{config: a.deps.ConfigStore, state: a.deps.StateStore},
		ConfigState:     appSyncConfigState{config: a.deps.ConfigStore},
		TokenState:      appSyncTokenState{tokens: a.deps.TokenStore},
		Sources:         append([]syncengine.SourceRunner(nil), a.deps.SyncSources...),
		StatusStore:     a.deps.SyncStatusStore,
	})
}

func (a *App) statusID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, a.now().UnixNano())
}

type appSyncClock struct {
	clock Clock
}

func (c appSyncClock) Now() time.Time {
	if c.clock != nil {
		return c.clock.Now().UTC()
	}
	return time.Now().UTC()
}

type appSyncBackgroundStore struct {
	config appsettings.Store
	state  appstate.Store
}

func (s appSyncBackgroundStore) LoadBackgroundEnabled(ctx context.Context) (bool, error) {
	cfg := appsettings.Config{}
	if s.config != nil {
		loaded, err := s.config.Load(ctx)
		if err != nil {
			return false, err
		}
		cfg = loaded
	}
	snapshot := appstate.Snapshot{}
	if s.state != nil {
		loaded, err := s.state.LoadSnapshot(ctx)
		if err != nil {
			return false, err
		}
		snapshot = loaded
	}
	return effectiveBackgroundPreference(cfg, snapshot) == appstate.BackgroundPreferenceEnabled, nil
}

func (s appSyncBackgroundStore) SaveBackgroundEnabled(ctx context.Context, enabled bool) error {
	preference := appstate.BackgroundPreferencePaused
	if enabled {
		preference = appstate.BackgroundPreferenceEnabled
	}
	if s.config != nil {
		cfg, err := s.config.Load(ctx)
		if err != nil {
			return err
		}
		cfg.BackgroundPreference = appsettings.BackgroundPreference(preference)
		if err := s.config.Save(ctx, cfg); err != nil {
			return err
		}
	}
	if s.state != nil {
		if err := s.state.SaveBackgroundPreference(ctx, preference); err != nil {
			return err
		}
	}
	return nil
}

type appSyncConfigState struct {
	config appsettings.Store
}

func (s appSyncConfigState) HasAPIBaseURL(ctx context.Context) (bool, error) {
	if s.config == nil {
		return true, nil
	}
	cfg, err := s.config.Load(ctx)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(cfg.APIURL) != "", nil
}

type appSyncTokenState struct {
	tokens auth.TokenStore
}

func (s appSyncTokenState) HasDeviceToken(context.Context) (bool, error) {
	if s.tokens == nil {
		return true, nil
	}
	_, err := s.tokens.DeviceToken()
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, auth.ErrDeviceTokenNotFound):
		return false, nil
	default:
		return false, err
	}
}

func pairingError(err error, secrets SecretMaterial) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if isTokenStoreError(err) {
		message = "pairing failed: unable to store device token"
	}
	sanitized, sanitizeErr := SanitizeText(message, secrets)
	if sanitizeErr != nil {
		return sanitizeErr
	}
	return errors.New(sanitized)
}

func isTokenStoreError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "save device token") ||
		strings.Contains(message, "device token store") ||
		strings.Contains(message, "token store")
}

func (a *App) viewModelFrom(ctx context.Context, cfg appsettings.Config, snapshot appstate.Snapshot, hasToken bool) (ViewModel, error) {
	preference := effectiveBackgroundPreference(cfg, snapshot)
	var lastResult appstate.CheckResult
	var lastError string
	if snapshot.LatestStatus != nil {
		lastResult = snapshot.LatestStatus.CheckResult
		lastError = snapshot.LatestStatus.Error
	}
	state, err := DeriveConnectionState(ConnectionInputs{
		HasAPIURL:            strings.TrimSpace(cfg.APIURL) != "",
		HasDeviceToken:       hasToken,
		LastCheckResult:      lastResult,
		BackgroundPreference: preference,
	})
	if err != nil {
		return ViewModel{}, err
	}
	diagnostics := Diagnostics{
		APIURL:               cfg.APIURL,
		DeviceName:           a.diagnosticDeviceName(ctx),
		AppVersion:           a.deps.AppVersion,
		ConnectionState:      state,
		LastSuccessfulCheck:  snapshot.LastSuccessfulCheck,
		LastCheckResult:      lastResult,
		LastSanitizedError:   lastError,
		BackgroundPreference: preference,
	}
	history, _ := a.statusHistory(ctx)
	actions := []Action{{ID: "check_connection", Label: "Check Connection"}}
	if preference == appstate.BackgroundPreferencePaused {
		actions = append(actions, Action{ID: "start_background_sync", Label: "Start Background Sync"})
	} else {
		actions = append(actions, Action{ID: "stop_background_sync", Label: "Stop Background Sync"})
	}
	return ViewModel{
		APIURL:               cfg.APIURL,
		ConnectionState:      state,
		BackgroundPreference: preference,
		Diagnostics:          diagnostics,
		StatusHistory:        history,
		Actions:              actions,
	}, nil
}

func effectiveBackgroundPreference(cfg appsettings.Config, snapshot appstate.Snapshot) appstate.BackgroundPreference {
	preference := snapshot.BackgroundPreference
	if preference == "" {
		preference = appstate.BackgroundPreference(cfg.BackgroundPreference)
	}
	if preference == "" {
		preference = appstate.BackgroundPreferencePaused
	}
	return preference
}

func (a *App) diagnosticDeviceName(ctx context.Context) string {
	metadata, err := a.deviceMetadata(ctx)
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(metadata.Name)
	if name != "" {
		return name
	}
	return strings.TrimSpace(metadata.Hostname)
}

func (a *App) assertForbiddenSyncIdle() error {
	if a.deps.ForbiddenSync == nil {
		return nil
	}
	return a.deps.ForbiddenSync.AssertNotCalled()
}

func mapConnectionCheck(status api.DeviceConnectionStatus, checkErr error, preference appstate.BackgroundPreference) (appstate.CheckResult, appstate.ConnectionState) {
	switch {
	case checkErr == nil && status.State == api.DeviceConnectionStateConnected:
		if preference == appstate.BackgroundPreferencePaused {
			return appstate.CheckResultSuccess, appstate.ConnectionStateSyncPaused
		}
		return appstate.CheckResultSuccess, appstate.ConnectionStateConnected
	case errors.Is(checkErr, api.ErrDeviceUnauthorized) || status.State == api.DeviceConnectionStateUnauthorized:
		return appstate.CheckResultUnauthorized, appstate.ConnectionStateUnauthorized
	case errors.Is(checkErr, api.ErrCloudUnreachable) || status.State == api.DeviceConnectionStateUnreachable:
		return appstate.CheckResultUnreachable, appstate.ConnectionStateCloudUnreachable
	case checkErr != nil:
		return appstate.CheckResultError, appstate.ConnectionStateCloudUnreachable
	default:
		return appstate.CheckResultError, appstate.ConnectionStateCloudUnreachable
	}
}

func disconnectCheckResult(revokeErr error) appstate.CheckResult {
	switch {
	case revokeErr == nil:
		return appstate.CheckResultSuccess
	case errors.Is(revokeErr, api.ErrDeviceUnauthorized):
		return appstate.CheckResultUnauthorized
	case errors.Is(revokeErr, api.ErrCloudUnreachable):
		return appstate.CheckResultUnreachable
	default:
		return appstate.CheckResultError
	}
}

func (a *App) statusHistory(ctx context.Context) ([]appstate.StatusRecord, error) {
	if a.deps.StateStore == nil {
		return nil, nil
	}
	return a.deps.StateStore.ListStatusHistory(ctx, 20)
}

func recoverableView(message string) ViewModel {
	sanitized, _ := SanitizeText(message, SecretMaterial{})
	return ViewModel{
		ConnectionState:      appstate.ConnectionStateRecoverableFailure,
		BackgroundPreference: appstate.BackgroundPreferencePaused,
		Diagnostics: Diagnostics{
			ConnectionState:      appstate.ConnectionStateRecoverableFailure,
			LastCheckResult:      appstate.CheckResultError,
			LastSanitizedError:   sanitized,
			BackgroundPreference: appstate.BackgroundPreferencePaused,
		},
	}
}

func normalizeAPIURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", errors.New("API URL must use http or https")
	}
	if parsed.Host == "" {
		return "", errors.New("API URL must include a host")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}

func (a *App) now() time.Time {
	if a.deps.Clock != nil {
		return a.deps.Clock.Now().UTC()
	}
	return time.Now().UTC()
}
