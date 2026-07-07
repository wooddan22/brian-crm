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
- phase: Phase 2 - Production Apple Mail Source Runner Wiring
  status: complete
  built: Production wiring evidence, Apple Mail source runner construction through `syncengine.NewAppleMailSourceAdapter`, and bootstrap/manual-sync dependency seams for API URL, token provider, cloud client, Apple Mail adapter, and durable watermark store.
  tests_added: client/internal/manualsync/production_wiring_test.go; Phase 2 cases in client/internal/wailsshell/bootstrap_test.go.
  acceptance: AC-4 verified; AC-1 advanced to later-phase scan/upload assertions.
  verification: `go test ./internal/manualsync ./internal/wailsshell ./internal/syncengine` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run 'DesktopAppleMailManualSyncAC(2|3|4|13)'` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed all non-manual-sync packages with AC-1 and later ACs still pending/failing for Phase 3+ behavior.
  deviations: none
  commit: b8a99bf Implement manual sync production source wiring
- phase: Phase 3 - Happy Path Scan, Upload, Chunking, And No-op
  status: complete
  built: Manual Sync Apple Mail happy-path runner, eligible stream attempts, cloud upload requests, per-chunk cursor advancement, no-message success, batch limit, and adapter memory telemetry.
  tests_added: client/internal/manualsync/apple_mail_source_runner_phase3_test.go.
  acceptance: AC-1, AC-5, AC-9, AC-11, AC-15, and AC-16 verified.
  verification: `go test ./internal/manualsync ./internal/applemail ./internal/cloudsync ./internal/watermark` passed; precise Phase 3 acceptance subset passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed all non-manual-sync packages with Phase 4 and Phase 5 ACs still failing for their planned behavior.
  deviations: used precise acceptance test names for verification because a numeric alternation also matched later AC-10/AC-12/AC-14/AC-17/AC-19 tests.
  commit: e3c4c37 Implement manual sync happy path uploads
- phase: Phase 4 - Failure Isolation, Cloud Retry Safety, And Cancellation
  status: complete
  built: Stream-local partial failure handling, unauthorized stop state, bounded retry preservation, unsafe chunk watermark protection, retry-eligible work reporting, and cancellation-safe stopping.
  tests_added: client/internal/manualsync/apple_mail_source_runner_phase4_test.go.
  acceptance: AC-6, AC-7, AC-8, AC-10, and AC-19 verified.
  verification: `go test ./internal/manualsync ./internal/cloudsync ./internal/syncengine ./internal/watermark` passed; Phase 4 acceptance subset passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed all non-manual-sync packages with only AC-12, AC-14, and AC-17 still failing for Phase 5 progress/history behavior.
  deviations: none
  commit: 20f14b7 Implement manual sync failure isolation
- phase: Phase 5 - Progress, Sanitized Diagnostics, And Persisted Run History
  status: complete
  built: Compact progress snapshots, per-batch progress events, bounded last-50 run history, run summaries, and sanitizer-backed diagnostic surfaces.
  tests_added: client/internal/manualsync/status_phase5_test.go.
  acceptance: AC-3, AC-12, AC-14, AC-17, and AC-18 verified; all 19 manual-sync acceptance tests pass.
  verification: `go test ./internal/manualsync ./internal/syncengine ./internal/appshell ./internal/appui ./internal/wailsshell` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed.
  deviations: none
  commit: 679a0b6 Implement manual sync progress history diagnostics
- phase: Phase 6 - Desktop UI And Acceptance Harness Integration
  status: complete
  built: Production Manual Sync frontend binding normalization, enabled/busy Manual Sync UI, compact result/progress rendering, duplicate-click prevention, and production Wails shell checks.
  tests_added: updated client/internal/wailsshell/frontend_test.go, client/internal/wailsshell/bindings_test.go, and client/internal/wailsshell/scenario_test.go for production Manual Sync UI/binding behavior.
  acceptance: AC-13 fully verified at UI/binding level; AC-1 through AC-19 integration confirmed.
  verification: `go test ./internal/wailsshell ./internal/appui ./internal/appshell ./internal/manualsync` passed; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync` passed; `npm run build` passed in `client/desktop/frontend`; `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed.
  deviations: none
  commit: 7d8b719 Implement desktop manual sync UI integration

## Integration Verification
- full_acceptance: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync` passed.
- full_client: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` passed from `client/`.
- frontend_build: `npm run build` passed from `client/desktop/frontend`.
- server_smoke: `go test ./server/...` passed.
- cross_phase: AC-1, AC-3, AC-13, and AC-19 were verified after their contributing phases connected; all are green in the final acceptance suite.
- non_functional: AC-15, AC-16, AC-17, AC-18, and AC-19 are covered by acceptance and phase tests; real macOS Apple Mail and live cloud API operation were not exercised in this sandbox.
- exploratory: checked full client suite, frontend production build, and server Go smoke tests; no new defect found.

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
- type: interface-fix
  phase: Phase 3 - Happy Path Scan, Upload, Chunking, And No-op
  what: Extended manualsync.AppleMailScanResult with runner-facing AppleMailMessageChunk payloads and cursor proposals.
  why: Phase 3 must convert adapter chunks into cloudsync messages with per-chunk cursor proposals; the Phase 2 projection only exposed stream IDs and telemetry.
  check: Confirm Phase 4 failure handling reuses these chunks without widening the adapter contract again.
- type: interface-fix
  phase: Phase 4 - Failure Isolation, Cloud Retry Safety, And Cancellation
  what: Added a source-level partial-failure status and stream-local failure projection for Apple Mail scan results.
  why: Phase 4 must distinguish isolated stream failures from total source failure while preserving safe stream progress and continuing later streams.
  check: Confirm Phase 5 history/progress surfaces display partial-failure source summaries without treating them as full success.

## Hard Ejects
