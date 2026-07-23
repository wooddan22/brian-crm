# Handoff: Desktop Apple Mail Manual Sync

**Branch:** feature/desktop-apple-mail-manual-sync   **Date:** 2026-07-07
**Overall status:** Completed with flags to review

## Read this first
- Phase 1 replaced the Wails Manual Sync placeholder with `manualsync.Result`; confirm this is the desired public binding shape before external consumers depend on it.
- Phase 2 added API URL and token-provider seams to `manualsync.AppleMailSourceDependencies`; Phase 3 now consumes them for uploads.
- Phase 3 widened `AppleMailScanResult` with runner-facing chunks and cursor proposals; this keeps upload conversion out of the acceptance harness but is a new manualsync contract.
- Phase 4 added source-level partial-failure status and stream-local failure projection; review UI/history wording for partial failures.
- Real macOS Apple Mail and a live cloud API were not exercised in this sandbox. Verification used fixtures, fakes, and production build/test paths.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Manual Sync starts real Apple Mail sync | Verified | `TestDesktopAppleMailManualSyncAC1ManualSyncStartsRealAppleMailSync` green |
| AC-2 | Readiness gates block before local work | Verified | `TestDesktopAppleMailManualSyncAC2ReadinessGatesBlockBeforeLocalWork` green |
| AC-3 | Apple Mail access failure recovery | Verified | `TestDesktopAppleMailManualSyncAC3AppleMailAccessFailureRecovery` green |
| AC-4 | Production source runner wiring | Verified | `TestDesktopAppleMailManualSyncAC4ProductionSourceRunnerWiring` green |
| AC-5 | All eligible Apple Mail content | Verified | `TestDesktopAppleMailManualSyncAC5AllEligibleAppleMailContent` green |
| AC-6 | Isolated stream failure allows partial progress | Verified | `TestDesktopAppleMailManualSyncAC6IsolatedStreamFailureAllowsPartialProgress` green |
| AC-7 | Unauthorized cloud response stops run | Verified | `TestDesktopAppleMailManualSyncAC7UnauthorizedCloudResponseStopsRun` green |
| AC-8 | Transient cloud retry | Verified | `TestDesktopAppleMailManualSyncAC8TransientCloudRetry` green |
| AC-9 | Per-chunk watermark advancement | Verified | `TestDesktopAppleMailManualSyncAC9PerChunkWatermarkAdvancement` green |
| AC-10 | Unsafe chunk preserves retryable work | Verified | `TestDesktopAppleMailManualSyncAC10UnsafeChunkPreservesRetryableWork` green |
| AC-11 | No new messages is success | Verified | `TestDesktopAppleMailManualSyncAC11NoNewMessagesIsSuccess` green |
| AC-12 | Live progress | Verified | `TestDesktopAppleMailManualSyncAC12LiveProgress` green |
| AC-13 | Prevent overlapping manual runs | Verified | `TestDesktopAppleMailManualSyncAC13PreventOverlappingManualRuns` green; frontend duplicate-click checks green |
| AC-14 | Persisted run history | Verified | `TestDesktopAppleMailManualSyncAC14PersistedRunHistory` green |
| AC-15 | Batch limit | Verified | `TestDesktopAppleMailManualSyncAC15BatchLimit` green; source-runner batch tests green |
| AC-16 | Streaming and memory bound | Verified | `TestDesktopAppleMailManualSyncAC16StreamingAndMemoryBound` green |
| AC-17 | Progress after each batch | Verified | `TestDesktopAppleMailManualSyncAC17ProgressAfterEachBatch` green |
| AC-18 | Sanitized diagnostics | Verified | `TestDesktopAppleMailManualSyncAC18SanitizedDiagnostics` green; redaction tests green |
| AC-19 | Context cancellation safety | Verified | `TestDesktopAppleMailManualSyncAC19ContextCancellationSafety` green |

## Per-phase log
### Phase 1: Manual Sync Command And Readiness Gates - Complete
- Built: readiness gates, app-shell facade, appui/Wails delegation, blocked-run harness behavior.
- Tests added: `client/internal/manualsync/command_test.go`, `client/internal/appshell/manual_sync_test.go`, appui and wailsshell delegation tests.
- Suite after phase: Phase 1 AC subset green; later ACs pending.
- ACs closed: AC-2; advanced AC-3 and AC-13.
- Deviations from plan: none.
- Commit: `5f04fc9`

### Phase 2: Production Apple Mail Source Runner Wiring - Complete
- Built: production runner construction through `syncengine.NewAppleMailSourceAdapter`, dependency evidence, bootstrap wiring.
- Tests added: `client/internal/manualsync/production_wiring_test.go`, bootstrap tests.
- Suite after phase: AC-4 green; AC-1 advanced.
- ACs closed: AC-4.
- Deviations from plan: none.
- Commit: `b8a99bf`

### Phase 3: Happy Path Scan, Upload, Chunking, And No-op - Complete
- Built: happy-path runner, eligible streams, upload requests, per-chunk cursors, no-op success, batch/memory telemetry.
- Tests added: `client/internal/manualsync/apple_mail_source_runner_phase3_test.go`.
- Suite after phase: AC-1, AC-5, AC-9, AC-11, AC-15, AC-16 green.
- ACs closed: AC-1, AC-5, AC-9, AC-11, AC-15, AC-16.
- Deviations from plan: used precise test-name regex for verification to avoid matching later AC numbers.
- Commit: `e3c4c37`

### Phase 4: Failure Isolation, Cloud Retry Safety, And Cancellation - Complete
- Built: partial stream failure, unauthorized stop, bounded retry reporting, unsafe watermark protection, retry-eligible work, cancellation.
- Tests added: `client/internal/manualsync/apple_mail_source_runner_phase4_test.go`.
- Suite after phase: AC-6, AC-7, AC-8, AC-10, AC-19 green.
- ACs closed: AC-6, AC-7, AC-8, AC-10, AC-19.
- Deviations from plan: none.
- Commit: `20f14b7`

### Phase 5: Progress, Sanitized Diagnostics, And Persisted Run History - Complete
- Built: progress snapshots, per-batch events, bounded last-50 history, summaries, sanitized diagnostics.
- Tests added: `client/internal/manualsync/status_phase5_test.go`.
- Suite after phase: all 19 manual-sync acceptance tests green.
- ACs closed: AC-3, AC-12, AC-14, AC-17, AC-18.
- Deviations from plan: none.
- Commit: `679a0b6`

### Phase 6: Desktop UI And Acceptance Harness Integration - Complete
- Built: production frontend binding normalization, enabled/busy Manual Sync UI, result/progress rendering, duplicate-click prevention.
- Tests added: production Manual Sync checks in `client/internal/wailsshell/frontend_test.go`, `bindings_test.go`, and `scenario_test.go`.
- Suite after phase: all 19 acceptance tests green; frontend build green.
- ACs closed: AC-13 at UI/binding level; AC-1 through AC-19 integration confirmed.
- Deviations from plan: none.
- Commit: `7d8b719`

## Hard ejects
- None.

## Soft flags
- **interface-fix - Phase 1:** Added ManualSync methods to app shell, appui presenter, and Wails presenter contracts, replacing the placeholder Wails result alias with `manualsync.Result` - check Phase 6 consumers.
- **interface-fix - Phase 2:** Extended `manualsync.AppleMailSourceDependencies` with API URL and token provider seams - check no second config/token path appears later.
- **interface-fix - Phase 3:** Extended `manualsync.AppleMailScanResult` with runner-facing chunks and cursor proposals - check future adapter changes preserve this contract.
- **interface-fix - Phase 4:** Added source-level partial-failure status and stream-local failure projection - check support/history copy for partial failures.

## Not verified
- Live Apple Mail scan on a real user Mail store.
- Live cloud API upload against a deployed Brian CRM endpoint.
- Real macOS Full Disk Access recovery flow in the Wails app.
- Long-running performance under a production-size mailbox beyond fixture-backed batch and memory-bound tests.

## Full suite result
- `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./...` from `client/`: passed.
- `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync`: passed, 19/19 AC tests.
- `npm run build` from `client/desktop/frontend`: passed.
- `go test ./server/...`: passed.
- Determinism note: no flaky tests observed during orchestration.

## Open questions / follow-ups
- Future Stage 1 pass: define a real-device verification criterion for macOS Apple Mail + Full Disk Access + deployed cloud API before release.

## Sign-off
[ ] All ACs verified  [ ] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
