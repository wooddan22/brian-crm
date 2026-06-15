# Phase 5: Background Preference Start Stop

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-05.md`

## Goal
Implement Start and Stop as preference-only commands for future background sync intent, without starting scheduling, extraction, or upload work.

## Scope
- Add app facade commands for Start and Stop.
- Persist background preference as ready/enabled or paused.
- Update visible state/label through the app state model.
- Preserve API URL and Keychain token on Stop.
- Assert no scheduler, extraction, or upload is started.

## Files

### New Files
- `client/internal/appshell/background_test.go` - Start/Stop preference and side-effect tests.

### Modified Files
- `client/internal/appshell/app.go` - Add Start/Stop commands.
- `client/internal/appshell/status.go` - Add label/state fields if missing.
- `client/internal/appstate/store.go` - Add or reuse background preference persistence methods.
- `client/internal/appstate/sqlite_store.go` - Persist preference changes if SQLite owns them.
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-9 and AC-10.

## Bootstrap Step (Allowed Scaffolding)
Add only:
- `appshell.App.StartBackgroundSync(ctx context.Context) (State, error)` or equivalent.
- `appshell.App.StopBackgroundSync(ctx context.Context) (State, error)` or equivalent.
- Test-only scheduler/extractor/uploader sentinels if needed.

Do not add a real scheduler, Mail/iMessage extraction, uploads, menu-bar background worker, or Wails UI in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- Not-implemented errors or assertion failures for preference persistence, labels, token/API URL preservation, or forbidden side effects.

## Required Tests
- `TestAC9StartSavesBackgroundPreferenceWithoutStartingSchedulerOrExtraction`
  - Starting from paused persists ready/enabled.
  - State or label updates.
  - Scheduler and extractor sentinels are not called.
- `TestAC10StopSavesPausedPreferenceWithoutClearingURLOrToken`
  - Stopping from enabled persists paused.
  - State or label updates.
  - API URL remains in config.
  - Keychain token remains available.
- `TestBackgroundPreferenceReloadsAfterRestart`
  - Restart uses saved preference when deriving state.

## Implementation Notes
- This phase is intentionally not a sync implementation. Start means "ready/enabled for future background sync" only.
- Stop is not disconnect. It must not delete token, clear API URL, or call cloud revoke.
- If both config and SQLite can store the preference, keep one source of truth and document it in code comments or test names.
- Reuse Phase 4 state derivation so paused preference can show `Sync paused` only when the app is otherwise configured, paired, and reachable.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] AC-9 and AC-10 acceptance bodies are enabled and passing.
- [ ] Start and Stop update persisted preference and visible state.
- [ ] Stop preserves API URL and Keychain token.
- [ ] No scheduler, extraction, upload, or disconnect behavior is introduced.

## Handoff Notes
Phase 6 should keep disconnect separate from Stop. Phase 7 should bind these commands to UI controls without changing their semantics.
