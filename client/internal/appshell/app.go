package appshell

import (
	"context"
	"errors"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/auth"
)

var ErrNotImplemented = errors.New("local sync app shell settings not implemented")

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
	Clock            Clock
	Logger           Logger
	AppVersion       string
}

// App is the native utility facade. Its methods are the contract Wails bindings
// and acceptance tests depend on.
type App struct {
	deps Dependencies
}

// NewApp constructs the app facade around injected stores and cloud clients.
func NewApp(deps Dependencies) *App {
	return &App{deps: deps}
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
	return ViewModel{}, ErrNotImplemented
}

// SaveAPIURL persists a valid cloud API URL as non-secret config and refreshes
// the view model used by future pair/check commands.
func (a *App) SaveAPIURL(ctx context.Context, rawURL string) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// PairDevice exchanges a web-generated pairing code, stores the resulting
// device token only through Keychain, and records sanitized status.
func (a *App) PairDevice(ctx context.Context, code string) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// CheckConnection performs a reachability/authentication check and records
// status without scanning, extracting, scheduling, or uploading messages.
func (a *App) CheckConnection(ctx context.Context) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// CheckConnectionWithin performs Check Connection and exposes a deterministic
// app-side completion boundary for responsiveness tests.
func (a *App) CheckConnectionWithin(ctx context.Context, maxAppLatency time.Duration) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// StartBackgroundSync saves ready/enabled background intent without starting a
// real scheduler or local extraction.
func (a *App) StartBackgroundSync(ctx context.Context) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// StopBackgroundSync saves paused background intent without clearing API URL,
// deleting the device token, or revoking the cloud device.
func (a *App) StopBackgroundSync(ctx context.Context) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// Disconnect attempts device self-revocation when reachable, deletes the local
// Keychain token regardless of revocation success, and records sanitized status.
func (a *App) Disconnect(ctx context.Context) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// Diagnostics returns the compact support view without exposing token material.
func (a *App) Diagnostics(ctx context.Context) (Diagnostics, error) {
	return Diagnostics{}, ErrNotImplemented
}

// InspectHumanCredentialSurfaces reports all native UI, storage, and outbound
// request fields that could contain credentials.
func (a *App) InspectHumanCredentialSurfaces(ctx context.Context) (CredentialSurfaceReport, error) {
	return CredentialSurfaceReport{}, ErrNotImplemented
}

// InspectLocalStorageBoundaries reports the storage placement of config,
// Keychain-only secrets, SQLite status, and future sync bookkeeping.
func (a *App) InspectLocalStorageBoundaries(ctx context.Context) (StorageBoundaryReport, error) {
	return StorageBoundaryReport{}, ErrNotImplemented
}

// InspectSecretSurfaces returns every app-visible or persisted diagnostic
// surface after submitted secret-bearing actions.
func (a *App) InspectSecretSurfaces(ctx context.Context, submitted SecretMaterial) (SecretSurfaceReport, error) {
	return SecretSurfaceReport{}, ErrNotImplemented
}

// RecoverFromLocalFailure converts dependency failures into a recoverable view
// model instead of panicking or exiting.
func (a *App) RecoverFromLocalFailure(ctx context.Context, failure FailureMode) (ViewModel, error) {
	return ViewModel{}, ErrNotImplemented
}

// DeriveConnectionState maps config, token, check, and preference facts to the
// exact user-visible connection state label.
func DeriveConnectionState(input ConnectionInputs) (appstate.ConnectionState, error) {
	return "", ErrNotImplemented
}

// SanitizeText removes raw submitted secrets from app-visible status, logs, and
// persisted diagnostic strings.
func SanitizeText(input string, submitted SecretMaterial) (string, error) {
	return "", ErrNotImplemented
}
