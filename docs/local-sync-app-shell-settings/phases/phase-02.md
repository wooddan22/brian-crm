# Phase 2: Pairing Flow And Secret Boundary

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-02.md`

## Goal
Implement app-level pairing with a web-generated code, storing the returned device token only through the existing Keychain token-store boundary and recording sanitized pairing status.

## Scope
- Add `PairDevice` to the app facade.
- Use saved API URL as the API client base URL.
- Use existing `api.Client.ExchangePairingCode`.
- Save returned device token only through `auth.TokenStore`.
- Record successful and failed pairing status in SQLite.
- Sanitize invalid, expired, and already-used pairing errors.
- Prove the native app does not request, store, or submit human credentials in pairing paths.

## Files

### New Files
- `client/internal/appshell/pairing_test.go` - Pairing facade tests with `httptest` and fake Keychain.

### Modified Files
- `client/internal/appshell/app.go` - Add pairing command orchestration.
- `client/internal/appshell/status.go` - Add pairing status result types if needed.
- `client/internal/api/client.go` - Only adjust pairing response metadata if required by facade tests.
- `client/internal/api/client_test.go` - Add or adjust pairing exchange request-shape tests if gaps are found.
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-2 and AC-3; enable Phase 2 assertions for AC-4, AC-5, AC-14, and AC-16.

## Bootstrap Step (Allowed Scaffolding)
Add only:
- `appshell.App.PairDevice(ctx context.Context, code string) (State, error)` or equivalent.
- `appshell.DeviceMetadataProvider` interface.
- Fake-token-store and fake-status-store helpers in tests if not already present.

Do not add Check Connection, disconnect, Wails UI, scheduler, extraction, upload, or cloud self-revoke behavior in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- Not-implemented errors or assertion failures for pairing exchange, token-store save/no-save behavior, status history writes, or sanitized failure messages.

## Required Tests
- `TestAC2PairWithCodeExchangesCodeStoresTokenInKeychainAndRecordsSuccess`
  - Uses configured API URL.
  - Posts code and device metadata to the pairing exchange endpoint.
  - Saves the returned raw token through `auth.TokenStore`.
  - Records successful pairing in SQLite status history.
- `TestAC3PairingFailureDoesNotStoreTokenAndShowsSanitizedError`
  - Covers expired, invalid, and already-used code responses.
  - Does not save a token.
  - Status/error does not include submitted pairing code or any bearer token text.
- `TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials`
  - Pairing request shape has no username/password/Cognito fields.
  - Config, SQLite rows, and Keychain fake writes have no human credential fields.
- `TestPairingRequiresConfiguredAPIURL`
  - Missing API URL returns a recoverable `Not configured` style error and makes no HTTP request.
- `TestPairingKeychainFailureIsRecoverable`
  - Token-store save failure records recoverable error without writing token elsewhere.

## Implementation Notes
- Use the existing `client/internal/auth.TokenStore`; do not create a second secret-store abstraction.
- Treat the pairing code as sensitive after submission. It may be sent in the exchange request, but it must not be persisted, logged, or displayed.
- On success, status should indicate paired or ready for connection check. Do not assume full `Connected` until Phase 4 cloud check succeeds.
- Preserve existing API client tests for pairing exchange from the authentication work.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] AC-2 and AC-3 acceptance bodies are enabled and passing.
- [ ] Pairing uses saved API URL and web-generated code.
- [ ] Returned token is written only through `auth.TokenStore`.
- [ ] Failed pairing does not save token and records sanitized status.
- [ ] No human credential fields appear in pairing UI state, local storage, or outbound requests.

## Handoff Notes
Phase 3 can assume the app has a saved API URL and token-store boundary. It should add cloud check/revoke contracts without changing pairing semantics.
