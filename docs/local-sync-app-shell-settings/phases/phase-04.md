# Phase 4: Connection State, Diagnostics, And Check Connection

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-04.md`

## Goal
Implement app-level connection state derivation, support diagnostics, Check Connection, restart rehydration, and app-side responsiveness behavior.

## Scope
- Derive the seven required states from API URL, token presence, cloud check result, and background preference.
- Add `CheckConnection` to the app facade.
- Use Phase 3 client check method and `auth.TokenStore`.
- Write check results to SQLite status history.
- Expose compact diagnostics without secrets.
- Prove Check Connection does not scan or upload messages.
- Prove status updates happen within two seconds after a normal cloud response.

## Files

### New Files
- `client/internal/appshell/connection_test.go` - State derivation and Check Connection tests.
- `client/internal/appshell/diagnostics_test.go` - Diagnostics/redaction tests.

### Modified Files
- `client/internal/appshell/app.go` - Add `CheckConnection` orchestration and restart rehydration.
- `client/internal/appshell/status.go` - Add connection state enum, diagnostics model, and check result mapping.
- `client/internal/appstate/store.go` - Add read/write methods for last successful check and check history if missing.
- `client/internal/appstate/sqlite_store.go` - Persist check status history and latest check summary.
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-6, AC-7, AC-8, AC-13, and AC-15; expand Phase 4 portions of AC-5, AC-14, and AC-16.

## Bootstrap Step (Allowed Scaffolding)
Add only:
- `appshell.ConnectionState` constants for `Not configured`, `Not paired`, `Checking`, `Connected`, `Unauthorized / revoked`, `Cloud unreachable`, and `Sync paused`.
- `appshell.App.CheckConnection(ctx context.Context) (State, error)` signature.
- Cloud-check interface accepted by the app facade.
- Scanner/uploader sentinel interfaces in tests if needed.

Do not add Wails UI, background scheduling, extraction, upload, or disconnect behavior in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- State derivation mismatches, missing SQLite history writes, missing diagnostics fields, secret leakage, or sentinel calls that should not happen.

## Required Tests
- `TestAC6ConnectionStatesAreDerivedFromConfigurationTokenCloudAndPreference`
  - Covers all seven required states and priority order.
- `TestAC7SupportDiagnosticsIncludeUsefulStateAndExcludeToken`
  - Includes configured API URL, device name, app version, connection state, last successful check, last result, sanitized error, and background preference.
  - Excludes raw token and pairing code.
- `TestAC8CheckConnectionUpdatesCloudStatusHistoryWithoutScanningOrUploading`
  - Configured and paired app calls only the cloud check method.
  - SQLite status history records success, unauthorized, and unreachable outcomes.
  - Mail/iMessage scanner and upload sentinels are not called.
- `TestAC13AppRestartReloadsLocalStateAndChecksKeychainTokenPresence`
  - New app instance reloads config and SQLite state, checks token presence through `auth.TokenStore`, and derives the correct state.
- `TestAC15CheckConnectionUpdatesVisibleStatusWithinTwoSecondsAfterResponse`
  - Uses fake clock or deterministic event/completion hook to measure app-side status update time after response.

## Implementation Notes
- State priority should be deterministic. Suggested order: missing API URL, missing token, active check, revoked/unauthorized, unreachable, paused preference, connected.
- `Sync paused` should represent a valid configured/paired/reachable app with background preference paused. It should not mask missing API URL or missing token.
- Store sanitized errors in SQLite. Keep raw response bodies out unless sanitized first.
- Token presence must be checked through `auth.TokenStore.DeviceToken`; never read from config or SQLite.
- Check Connection must not call `UploadMessages`, local mail scanner, iMessage extraction, or a scheduler.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] AC-6, AC-7, AC-8, AC-13, and AC-15 acceptance bodies are enabled and passing.
- [ ] Check Connection writes status history and latest successful check.
- [ ] Diagnostics include all required support fields and no secrets.
- [ ] Restart rehydrates local state and token presence correctly.
- [ ] No scanning, extraction, upload, or scheduler behavior is introduced.

## Handoff Notes
Phase 5 can now toggle background preference against the same state model. Phase 6 can reuse the same diagnostics and status-history paths for disconnect outcomes.
