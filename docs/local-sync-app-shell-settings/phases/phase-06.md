# Phase 6: Disconnect Flow

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-06.md`

## Goal
Implement online and offline disconnect semantics: attempt cloud-side device revocation when reachable, always delete the local Keychain token, record the outcome, and show `Not paired`.

## Scope
- Add `Disconnect` to the app facade.
- Use Phase 3 client self-revoke method when API URL and token are available.
- Delete local token through `auth.TokenStore.DeleteDeviceToken` regardless of cloud revocation success.
- Record successful disconnect and revocation failure outcomes in SQLite status history.
- Derive final state as `Not paired`.
- Surface token deletion failures as recoverable errors without leaking secrets.

## Files

### New Files
- `client/internal/appshell/disconnect_test.go` - Disconnect online/offline/token-failure tests.

### Modified Files
- `client/internal/appshell/app.go` - Add disconnect orchestration.
- `client/internal/appshell/status.go` - Add disconnect status/event types if needed.
- `client/internal/appstate/store.go` - Add disconnect status event helpers if current status methods are insufficient.
- `client/internal/appstate/sqlite_store.go` - Persist disconnect outcomes.
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-11 and AC-12; expand AC-14 and AC-16 assertions.

## Bootstrap Step (Allowed Scaffolding)
Add only:
- `appshell.App.Disconnect(ctx context.Context) (State, error)` or equivalent.
- Revoke client interface dependency if not already injected from Phase 4.
- Status event constants for disconnect success and revocation failure.

Do not add Wails UI, scheduler, extraction, upload, or user-authenticated revoke flows in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- Not-implemented errors or assertion failures for revoke call, guaranteed token deletion, status history, final state, or sanitized errors.

## Required Tests
- `TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired`
  - Reachable cloud receives self-revoke request.
  - Keychain token is deleted.
  - SQLite records disconnect.
  - Final state is `Not paired`.
- `TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure`
  - Unreachable cloud error is recorded.
  - Keychain token is still deleted.
  - Final state is `Not paired`.
- `TestDisconnectTokenDeleteFailureIsRecoverable`
  - Token deletion failure returns an app-visible recoverable error and does not expose token value.
- `TestDisconnectWithoutTokenIsIdempotent`
  - Missing token produces `Not paired` without cloud revoke.

## Implementation Notes
- Always attempt local token deletion after cloud revoke attempt, including network errors.
- If API URL is missing but a token exists, delete the token locally and record that cloud revoke was skipped because the app is not configured.
- Do not call user-authenticated device revoke routes. The native app has only a device bearer token.
- Keep Stop and Disconnect semantics separate: Stop preserves credentials; Disconnect removes them.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] AC-11 and AC-12 acceptance bodies are enabled and passing.
- [ ] Online disconnect attempts self-revoke and deletes token.
- [ ] Offline disconnect records revoke failure and still deletes token.
- [ ] Final state after successful local token deletion is `Not paired`.
- [ ] Errors are recoverable and sanitized.

## Handoff Notes
Phase 7 should bind Disconnect to the UI as a credential-removal action, distinct from Stop. UI copy should make that difference clear without adding a CRM management surface.
