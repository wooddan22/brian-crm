# Run Log: Local Sync App Shell + Settings

**Branch:** codex-local-sync-app-shell-settings
**Started:** 2026-06-15
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Acceptance suite: `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go`
- Scaffold: `docs/local-sync-app-shell-settings/scaffold.md`
- Phase plan: `docs/local-sync-app-shell-settings/implementation-plan.md`

## Initial state
- User stated scaffolding phase is complete and requested implementation of all phases.
- Requirements are marked approved.
- Scaffold and implementation plan files exist with the expected AC map and good-red scaffold note; markdown status checkboxes were not flipped, so this run treats the current user request as approval to proceed against the fixed envelope.

## Phase results
- phase: Phase 1 - Local Persistence And Startup State
  status: complete
  acs_closed: AC-1
  partial: AC-5, AC-13, AC-14, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC5|TestAC13|TestAC14|TestAC16'` passed
  notes: Added file-backed non-secret config, SQLite app-state persistence, startup rehydration, redaction helpers, Phase 1 acceptance coverage, and cached SQLite driver dependency.
- phase: Phase 2 - Pairing Flow And Secret Boundary
  status: complete
  acs_closed: AC-2, AC-3
  partial: AC-4, AC-5, AC-14, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC2|TestAC3|TestAC4|TestAC5|TestAC13|TestAC14|TestAC16'` passed
  notes: Added app-facade pairing exchange through the configured API URL, Keychain-only token save/no-save assertions, sanitized pairing status records, device metadata injection, and human-credential guard coverage.
- phase: Phase 3 - Device-Authenticated Cloud Check And Self-Revoke Contract
  status: complete
  acs_closed: none
  partial: AC-8, AC-11, AC-12, AC-14, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC2|TestAC3|TestAC4|TestAC5|TestAC13|TestAC14|TestAC16'` passed
  notes: Added device-token-authenticated current-device check and self-revoke client methods, server service behavior, and current-device route coverage without app-facade orchestration.
- phase: Phase 4 - Connection State, Diagnostics, And Check Connection
  status: complete
  acs_closed: AC-5, AC-6, AC-7, AC-8, AC-13, AC-15
  partial: AC-14, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC2|TestAC3|TestAC4|TestAC5|TestAC6|TestAC7|TestAC8|TestAC13|TestAC14|TestAC15|TestAC16'` passed
  notes: Added app-facade connection-state derivation, diagnostics, Check Connection cloud status history, no-scan/no-upload sentinels, restart behavior, and responsiveness coverage.
- phase: Phase 5 - Background Preference Start Stop
  status: complete
  acs_closed: AC-9, AC-10
  partial: AC-13 reinforced, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC2|TestAC3|TestAC4|TestAC5|TestAC6|TestAC7|TestAC8|TestAC9|TestAC10|TestAC13|TestAC14|TestAC15|TestAC16'` passed
  notes: Added Start/Stop app-facade controls that persist background preference only, preserve API URL and Keychain token, retain preference across restart, and assert no scheduler/extraction behavior.
- phase: Phase 6 - Disconnect Flow
  status: complete
  acs_closed: AC-11, AC-12
  partial: AC-14, AC-16
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC1|TestAC2|TestAC3|TestAC4|TestAC5|TestAC6|TestAC7|TestAC8|TestAC9|TestAC10|TestAC11|TestAC12|TestAC13|TestAC14|TestAC15|TestAC16'` passed
  notes: Added Disconnect app-facade orchestration over self-revoke, guaranteed local token deletion attempt, sanitized revocation-failure status history, recoverable token deletion failures, and final Not paired state derivation.
- phase: Phase 7 - Wails Utility Shell
  status: complete
  acs_closed: AC-4, AC-14, AC-16, AC-17
  partial: UI confirmation for AC-6, AC-7, AC-9, AC-10, AC-11, AC-12
  tests:
    - `go test ./client/...` passed
    - `go test ./server/...` passed
    - `npm run build` passed
    - `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'` passed
  notes: Added compact appui presenter command bindings over the app facade, utility-shell fields/actions/diagnostics, no-human-credential and no-CRM-surface presenter tests, and AC-17 acceptance coverage.

## Soft flags
- type: interface-fix
  phase: Phase 7 - Wails Utility Shell
  what: Expanded the local `appui.ShellApp` interface from startup render only to include the facade commands exposed by the Wails-facing presenter.
  why: Phase 7 required presenter/Wails-facing tests for API URL save, pair, Check Connection, Start/Stop, and Disconnect; the app facade already owned those contracts.
  check: Confirm future Wails binding generation uses the presenter methods directly or keeps an equivalent command surface.

## Hard ejects
