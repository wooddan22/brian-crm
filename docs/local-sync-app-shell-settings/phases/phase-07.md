# Phase 7: Wails Utility Shell

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-07.md`

## Goal
Bind the tested app facade into a compact native utility shell focused only on API URL configuration, pairing, connection status, diagnostics, Start/Stop, and Disconnect.

## Scope
- Add Wails app entrypoint and bindings if the implementation chooses Wails now.
- Alternatively, add a Wails-facing presenter/view model first if frontend setup is deferred.
- Render required fields and controls without exposing secrets.
- Ensure the manual action is labeled `Check Connection`, not `Sync Now`.
- Ensure no username/password or Cognito credential fields appear.
- Ensure no CRM dashboard, deal, customer, pipeline, conversation, search, or classification-review views appear.
- Complete final failure recovery and redaction coverage at the UI boundary.

## Files

### New Files
- `client/cmd/app/main.go` or Wails-generated equivalent - Native app entrypoint if introduced.
- `client/internal/appshell/presenter.go` - UI-facing presenter/view model if not already part of `app.go`.
- `client/internal/appshell/presenter_test.go` - UI/presenter acceptance tests.
- Wails frontend files under the selected client app location if Wails is introduced.

### Modified Files
- `client/internal/appshell/app.go` - Add binding-safe command wrappers if needed.
- `client/internal/appshell/status.go` - Add UI labels/DTOs if needed.
- `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go` - Enable AC-17 and final UI portions of AC-4, AC-14, and AC-16.
- `client/go.mod` - Add Wails dependencies only if the app shell is introduced in Go module form.

## Bootstrap Step (Allowed Scaffolding)
Create only:
- Wails/presenter binding types with methods that call the existing app facade.
- Empty render shell or presenter DTOs sufficient for tests to compile.

Do not change persistence, pairing, cloud check, Start/Stop, or Disconnect command behavior unless tests reveal an integration bug. Do not add CRM web screens or local sync extraction/upload features.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

If a frontend package is introduced, also run its local build/test command after dependencies are present.

Expected red signal:
- Missing labels/fields/actions, forbidden text such as `Sync Now`, visible secret leakage, human credential fields, or CRM surface leakage.

## Required Tests
- `TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials`
  - UI/presenter model has no username/password/Cognito fields.
- `TestAC14SecretHandlingRedactsTokenAndPairingCodeEverywhere`
  - UI status, UI errors, logs, config, and SQLite rows exclude raw token and submitted pairing code.
- `TestAC16StorageAndKeychainFailuresProduceRecoverableErrorsWithoutCrash`
  - UI boundary shows recoverable error states for config, SQLite, and Keychain failures.
- `TestAC17NativeUIRemainsCompactBackgroundUtility`
  - First-level UI includes connection, pairing, status diagnostics, and controls only.
  - No CRM dashboard, deal, customer, pipeline, conversation, search, or classification-review views are present.
- `TestCheckConnectionLabelDoesNotUseSyncNow`
  - Manual action label is exactly `Check Connection` or equivalent required text.
- `TestUtilityShellBindsFacadeCommands`
  - Save API URL, Pair, Check Connection, Start, Stop, and Disconnect invoke facade commands and render returned state.

## Implementation Notes
- Keep UI thin. The app facade owns behavior; Wails bindings should translate inputs and outputs.
- Use a compact utility layout. This is not the CRM web frontend.
- If Wails frontend tests are added, mirror behavior-oriented assertions from presenter tests and avoid testing component internals.
- Avoid introducing a scheduler, Mail/iMessage extraction, message upload, Cognito login, pairing-code generation, or Full Disk Access detection.
- UI must never display raw device token or pairing code after submission.

## Phase Tests And Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] Frontend/Wails build or tests pass if introduced.
- [ ] AC-4, AC-14, AC-16, and AC-17 final acceptance bodies are enabled and passing.
- [ ] The shell exposes `Check Connection`, Start, Stop, Pair, Disconnect, API URL, diagnostics, and connection state.
- [ ] No `Sync Now` wording appears for the manual connection action.
- [ ] No CRM web experience appears in the native utility.

## Handoff Notes
This phase should close the feature. Follow-up features can add real scheduling, extraction, Full Disk Access guidance, upload controls, or richer native diagnostics, but those are deliberately out of scope here.
