# Run Log: Desktop Apple Mail Manual Sync

**Branch:** feature/desktop-apple-mail-manual-sync
**Started:** 2026-07-07

## Setup
- Preconditions: requirements, testing strategy, scaffold, and phase plan are present and approved.
- Good red acceptance check: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync` fails on `manualsync.ErrNotImplemented`.
- Good red full client check: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passes all non-manual-sync packages; manual-sync acceptance tests fail on `manualsync.ErrNotImplemented`.

## Phase Results
- phase: Phase 1 - Manual Sync Command And Readiness Gates
  status: complete
  built: Manual Sync readiness gate command, app-shell facade, appui and Wails binding delegation, blocked-run acceptance harness behavior.
  tests_added: client/internal/manualsync/command_test.go; client/internal/appshell/manual_sync_test.go; updated client/internal/appui/presenter_test.go; updated client/internal/wailsshell/bindings_test.go and scenario coverage.
  acceptance: AC-2 verified; AC-3 partial/recovery behavior verified; AC-13 partial/active-run rejection verified.
  verification: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run 'DesktopAppleMailManualSyncAC(2|3|13)'` passed; `go test ./internal/manualsync ./internal/appshell ./internal/appui ./internal/wailsshell` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed all non-manual-sync packages with later ACs still failing on `manualsync.ErrNotImplemented`.
  deviations: none
  commit: 5f04fc9 Implement manual sync readiness gates

## Soft Flags
- type: interface-fix
  phase: Phase 1 - Manual Sync Command And Readiness Gates
  what: Added ManualSync methods to the app shell, appui presenter, and Wails presenter contracts and replaced the placeholder Wails result alias with manualsync.Result.
  why: Phase 1 explicitly replaces the placeholder result with a real app-shell command shape and requires Wails binding/presenter delegation through that path.
  check: Confirm Phase 6 frontend work continues from manualsync.Result rather than the removed placeholder shape.
- type: interface-fix
  phase: Phase 2 - Production Apple Mail Source Runner Wiring
  what: Extended manualsync.AppleMailSourceDependencies with API URL and token provider seams.
  why: Phase 2 wiring must carry production API URL config and token-store dependencies to the Apple Mail source-runner boundary without starting scan/upload behavior.
  check: Confirm Phase 3 runner execution consumes these seams for upload requests instead of adding a second config/token path.

## Hard Ejects
