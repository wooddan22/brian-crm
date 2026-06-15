# Phase 1: Local Persistence And Startup State

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-01.md`

## Goal
Create the local state foundation for the app shell: non-secret config, SQLite app-state, status history, background preference storage, startup rehydration, and shared redaction helpers.

## Scope
- Save and load the cloud API URL as non-secret local config.
- Create a SQLite app-state boundary for status history, background preference state, and future sync bookkeeping placeholders.
- Add app facade startup state types that can be exercised before Wails exists.
- Add redaction/sanitization helpers used by local status and error paths.
- Surface recoverable config/SQLite startup and write failures.

## Files

### New Files
- `client/internal/appsettings/config.go` - Non-secret local config model and store interface.
- `client/internal/appsettings/file_store.go` - Filesystem-backed config store.
- `client/internal/appsettings/config_test.go` - Config validation, save/load, and no-secret tests.
- `client/internal/appstate/store.go` - SQLite app-state store interfaces and DTOs.
- `client/internal/appstate/sqlite_store.go` - SQLite-backed status history and preference persistence.
- `client/internal/appstate/store_test.go` - SQLite persistence tests.
- `client/internal/appshell/app.go` - Initial app facade, startup state, and `SaveAPIURL`.
- `client/internal/appshell/status.go` - Status, diagnostics, and redaction types shared by later phases.
- `client/internal/appshell/app_test.go` - Facade startup and save tests.

### Modified Files
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-1 and the Phase 1 portions of AC-5, AC-13, AC-14, and AC-16.
- `client/go.mod` - Add SQLite dependency only if needed by the chosen Go SQLite driver.

## Bootstrap Step (Allowed Scaffolding)
Create only minimal interfaces and loud stubs:
- `appsettings.Store` with `Load`, `Save`, and `Path` or equivalent methods.
- `appstate.Store` with status-history and background-preference method signatures.
- `appshell.App` with `Start` or `New`, `State`, and `SaveAPIURL` signatures.
- `appshell.Redact` or equivalent sanitizer signature.

Do not implement pairing, connection checks, Wails bindings, background scheduling, local mail extraction, message upload, or disconnect behavior in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- Not-implemented errors or assertion failures around config persistence, SQLite writes, startup reload, or redaction.
- Compile/import failures should be fixed by scaffold only before implementation.

## Required Tests
- `TestAC1SaveAPIURLPersistsNonSecretConfigAndFeedsFutureActions`
  - Saving a valid HTTPS URL persists it to config.
  - Keychain is not written.
  - A new app instance reloads the saved URL.
- `TestLocalConfigRejectsInvalidAPIURL`
  - Empty or malformed URLs produce recoverable validation errors.
- `TestAppStatePersistsStatusHistoryAndPreference`
  - SQLite records status history and background preference.
  - Future sync bookkeeping tables or placeholders live in SQLite, not config.
- `TestStartupReloadsConfigAndSQLiteState`
  - Startup reloads non-secret config and existing app-state rows.
- `TestRedactionRemovesTokenAndPairingCodeLikeSecrets`
  - Redaction helper removes known submitted secret strings from errors/status text.
- `TestStorageFailuresAreRecoverable`
  - Config and SQLite failures return app-visible recoverable errors without panic.

## Implementation Notes
- Store API URL and background preference in non-secret config only if the app-state boundary still owns operational status/history. The acceptance criterion requires status and future sync bookkeeping in SQLite.
- Use an injectable path/provider so tests use temporary directories.
- Keep raw device tokens out of every Phase 1 type. Token presence should be represented later as a boolean read through `auth.TokenStore`.
- SQLite schema should be small and forward-compatible: status events, current preference, and a placeholder-safe location for future sync bookkeeping are enough.
- Redaction should operate on explicit sensitive values supplied by callers. Avoid heuristic-only secret handling.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] AC-1 acceptance body is enabled and passing.
- [ ] Local config contains non-secret API URL only.
- [ ] SQLite app-state stores status history and background preference.
- [ ] Startup can rehydrate config and app-state from disk.
- [ ] Config and SQLite failures produce recoverable app states.
- [ ] No Keychain, Wails, scheduler, extraction, or upload behavior is introduced.

## Handoff Notes
Phase 2 should build on the `appshell.App` facade instead of bypassing it. Keep Phase 1 store interfaces stable so later phases can add commands without moving persistence ownership.
