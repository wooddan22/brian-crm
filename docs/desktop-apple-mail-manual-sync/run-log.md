# Run Log: Desktop Apple Mail Manual Sync

**Branch:** feature/desktop-apple-mail-manual-sync
**Started:** 2026-07-07

## Setup
- Preconditions: requirements, testing strategy, scaffold, and phase plan are present and approved.
- Good red acceptance check: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync` fails on `manualsync.ErrNotImplemented`.
- Good red full client check: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passes all non-manual-sync packages; manual-sync acceptance tests fail on `manualsync.ErrNotImplemented`.

## Phase Results

## Soft Flags
- type: interface-fix
  phase: Phase 1 - Manual Sync Command And Readiness Gates
  what: Added ManualSync methods to the app shell, appui presenter, and Wails presenter contracts and replaced the placeholder Wails result alias with manualsync.Result.
  why: Phase 1 explicitly replaces the placeholder result with a real app-shell command shape and requires Wails binding/presenter delegation through that path.
  check: Confirm Phase 6 frontend work continues from manualsync.Result rather than the removed placeholder shape.

## Hard Ejects
