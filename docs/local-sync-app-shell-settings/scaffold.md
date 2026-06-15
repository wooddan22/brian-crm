# Scaffold: Local Sync App Shell + Settings

## Module structure
- Phase 1 local persistence/startup:
  - `client/internal/appsettings/store.go`
  - `client/internal/appstate/store.go`
  - `client/internal/appshell/app.go`
- Phase 2 pairing/secret boundary:
  - `client/internal/appshell/app.go`
  - existing `client/internal/api.Client.ExchangePairingCode`
  - existing `client/internal/auth.TokenStore`
- Phase 3 cloud check/self-revoke contract:
  - `client/internal/api/client.go`
  - `server/internal/devices/service.go`
  - `server/internal/httpapi/device_routes.go`
- Phases 4-6 app orchestration:
  - `client/internal/appshell/app.go`
- Phase 7 native utility shell:
  - `client/internal/appui/presenter.go`
  - `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go`

## Public surface
- `appsettings.Store`
  - `Load(ctx context.Context) (Config, error)` - loads non-secret config.
  - `Save(ctx context.Context, cfg Config) error` - persists API URL and background preference only.
- `appstate.Store`
  - `LoadSnapshot(ctx context.Context) (Snapshot, error)` - loads restart state.
  - `SaveBackgroundPreference(ctx context.Context, preference BackgroundPreference) error` - persists Start/Stop intent.
  - `AppendStatus(ctx context.Context, record StatusRecord) error` - writes sanitized status rows.
  - `ListStatusHistory(ctx context.Context, limit int) ([]StatusRecord, error)` - returns recent status.
  - `SaveSyncBookkeeping(ctx context.Context, item SyncBookkeeping) error` - reserves future SQLite bookkeeping.
- `appshell.App`
  - `LoadStartupView(ctx context.Context) (ViewModel, error)` - rehydrates local state and token presence.
  - `SaveAPIURL(ctx context.Context, rawURL string) (ViewModel, error)` - saves non-secret API URL.
  - `PairDevice(ctx context.Context, code string) (ViewModel, error)` - exchanges pairing code and stores token through Keychain.
  - `CheckConnection(ctx context.Context) (ViewModel, error)` - checks cloud reachability/auth without scanning or uploading.
  - `CheckConnectionWithin(ctx context.Context, maxAppLatency time.Duration) (ViewModel, error)` - exposes deterministic completion for AC-15.
  - `StartBackgroundSync(ctx context.Context) (ViewModel, error)` - saves ready/enabled preference only.
  - `StopBackgroundSync(ctx context.Context) (ViewModel, error)` - saves paused preference only.
  - `Disconnect(ctx context.Context) (ViewModel, error)` - best-effort cloud revoke plus local token deletion.
  - `Diagnostics(ctx context.Context) (Diagnostics, error)` - returns sanitized support diagnostics.
  - `InspectHumanCredentialSurfaces(ctx context.Context) (CredentialSurfaceReport, error)` - supports AC-4 guardrails.
  - `InspectLocalStorageBoundaries(ctx context.Context) (StorageBoundaryReport, error)` - supports AC-5 storage assertions.
  - `InspectSecretSurfaces(ctx context.Context, submitted SecretMaterial) (SecretSurfaceReport, error)` - supports AC-14 redaction assertions.
  - `RecoverFromLocalFailure(ctx context.Context, failure FailureMode) (ViewModel, error)` - supports AC-16 recoverability assertions.
- `appshell` package functions
  - `DeriveConnectionState(input ConnectionInputs) (appstate.ConnectionState, error)` - derives the seven visible labels.
  - `SanitizeText(input string, submitted SecretMaterial) (string, error)` - redacts raw secrets from app-visible text.
- `api.Client`
  - `CheckDeviceConnection(ctx context.Context) (DeviceConnectionStatus, error)` - calls `GET /api/sync-devices/current`.
  - `RevokeCurrentDevice(ctx context.Context) error` - calls `DELETE /api/sync-devices/current`.
- `devices.Service`
  - `CheckCurrentDevice(ctx context.Context, device domain.SyncDevice) (domain.SyncDevice, error)` - verifies the authenticated device.
  - `RevokeCurrentDevice(ctx context.Context, device domain.SyncDevice) error` - self-revokes the authenticated device.
- `appui.Presenter`
  - `Render(ctx context.Context) (ShellViewModel, error)` - maps the app facade to the compact native utility surface.

## Acceptance suite status
- Tests resolving against scaffold: 17/17 top-level AC tests.
- Tests reaching good red: 17/17 top-level AC tests, with all table-driven subcases failing at `local sync app shell settings not implemented`.
- Default suite behavior: acceptance tests remain skipped unless `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1` is set.
- Any test still failing for the wrong reason: none observed.

## Design notes / open interface questions
- The app facade owns orchestration and redaction boundaries; stores and API clients expose narrow contracts only.
- The SQLite `SyncBookkeeping` type is intentionally reserved now so AC-5 can assert the storage boundary without introducing extraction behavior.
- `CheckConnectionWithin` is a testable app-side completion boundary for AC-15; implementation can decide whether it wraps events, callbacks, or synchronous completion.
- Server routes for `GET /api/sync-devices/current` and `DELETE /api/sync-devices/current` are registered, but service/client bodies remain loud stubs.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved - scaffold complete, suite at good red
