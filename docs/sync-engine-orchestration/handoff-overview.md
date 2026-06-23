# Handoff: Sync Engine Orchestration

**Branch:** codex/sync-engine-orchestration-implementation   **Date:** 2026-06-22
**Overall status:** Completed with flags to review

## Read this first
- Phase 7 preserved legacy `StartBackgroundSync` / `StopBackgroundSync` as preference-only methods and added separate orchestrated methods (`SyncNow`, `StartOrchestratedBackgroundSync`, `StopOrchestratedBackgroundSync`, startup/wake/resume/status/diagnostics). Confirm these names match the Wails binding you want.
- Phase 4 added blocker/cloud fields to `RunRequest`, `RunResult`, and `ScheduleResult`; confirm those are the intended production adapter fields.
- Phase 5 added `DurableWatermark` pass-through to source/run results; confirm this is the right contract for watermark-safe source runners.
- Phase 6 added `DiagnosticsSnapshot.Status` and made `MemoryStatusStore` pointer-backed; Phase 7 now shares the store for app lifecycle state.
- Real Apple Mail, iMessage, Keychain, local DB, and cloud calls were not exercised. Production source adapters are injected slots with fake-backed smoke tests.
- Race verification did not run because this local Go toolchain failed to build race tests with `runtime/race: package testmain: cannot find package`.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Start schedules immediate run | Verified | `TestSyncEngineAC1StartSchedulesImmediateRun` green |
| AC-2 | Startup catch-up | Verified | `TestSyncEngineAC2StartupCatchUp` green |
| AC-3 | Wake catch-up | Verified | `TestSyncEngineAC3WakeCatchUp` green |
| AC-4 | No missed-interval replay | Verified | `TestSyncEngineAC4NoMissedIntervalReplay` green |
| AC-5 | Completion-based cadence | Verified | `TestSyncEngineAC5CompletionBasedCadence` green |
| AC-6 | No overlapping scheduled runs | Verified | `TestSyncEngineAC6NoOverlappingScheduledRuns` green |
| AC-7 | Manual sync while paused | Verified | `TestSyncEngineAC7ManualSyncWhilePaused` green |
| AC-8 | Manual sync rejected while running | Verified | `TestSyncEngineAC8ManualSyncRejectedWhileRunning` green |
| AC-9 | Global single-run lock | Verified | `TestSyncEngineAC9GlobalSingleRunLock` green |
| AC-10 | Sequential source order | Verified | `TestSyncEngineAC10SequentialSourceOrder` green |
| AC-11 | Source failure isolation | Verified | `TestSyncEngineAC11SourceFailureIsolation` green |
| AC-12 | Partial failure summary | Verified | `TestSyncEngineAC12PartialFailureSummary` green |
| AC-13 | Shared blocker stops cycle | Verified | `TestSyncEngineAC13SharedBlockerStopsCycle` green |
| AC-14 | Unauthorized pauses future sync | Verified | `TestSyncEngineAC14UnauthorizedPausesFutureSync` green |
| AC-15 | Stop cancels gracefully | Verified | `TestSyncEngineAC15StopCancelsGracefully` green |
| AC-16 | Safe progress survives cancellation | Verified | `TestSyncEngineAC16SafeProgressSurvivesCancellation` green |
| AC-17 | Running status | Verified | `TestSyncEngineAC17RunningStatus` green |
| AC-18 | Source permission diagnostics | Verified | `TestSyncEngineAC18SourcePermissionDiagnostics` green |
| AC-19 | Persist support history | Verified | `TestSyncEngineAC19PersistSupportHistory` green |
| AC-20 | Fixed v1 interval | Verified | `TestSyncEngineAC20FixedV1Interval` green |
| AC-21 | Data integrity prefers skip/retry over overlap | Verified | `TestSyncEngineAC21DataIntegrityPrefersSkipOrRetryOverOverlap` green plus exploratory collision checks |
| AC-22 | Diagnostic redaction | Verified | `TestSyncEngineAC22DiagnosticRedaction` green plus redaction exploratory checks |
| AC-23 | Deterministic source order | Verified | `TestSyncEngineAC23DeterministicSourceOrder` green |

## Per-phase log
### Phase 1: Core Run Facade And Single-Run Lock - Complete
- Built: coordinator run admission, active-run rejection, already-running visible status, no-side-effect rejection.
- Tests added: `client/internal/syncengine/coordinator_test.go`
- Suite after phase: focused AC-7/AC-8/AC-9/AC-21 partial green.
- ACs closed: AC-7, AC-8, AC-9.
- Deviations from plan: none.
- Commit: `4d8b679`

### Phase 2: Background Scheduler And Catch-Up Triggers - Complete
- Built: completion scheduler, start/startup/wake/resume/scheduled tick routing, fixed interval.
- Tests added: `client/internal/syncengine/scheduler_test.go`
- Suite after phase: AC-1 through AC-9, AC-20, AC-21 partial green.
- ACs closed: AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-20.
- Deviations from plan: none.
- Commit: `4c65209`

### Phase 3: Sequential Source Runner And Outcome Aggregation - Complete
- Built: deterministic Mail-then-iMessage source loop, source failure isolation, partial-failure aggregation.
- Tests added: `client/internal/syncengine/source_runner_test.go`
- Suite after phase: AC-10, AC-11, AC-12, AC-23 green.
- ACs closed: AC-10, AC-11, AC-12, AC-23.
- Deviations from plan: none.
- Commit: `17a573d`

### Phase 4: Shared Blockers And Unauthorized Pause - Complete
- Built: blocker classification, source stop/skip behavior, unauthorized pause/user-action state.
- Tests added: `client/internal/syncengine/coordinator_test.go`, `client/internal/syncengine/source_runner_test.go`
- Suite after phase: AC-13 and AC-14 green.
- ACs closed: AC-13, AC-14.
- Deviations from plan: phase-local interface fields added; see soft flags.
- Commit: `17d72c6`

### Phase 5: Stop And Graceful Cancellation - Complete
- Built: stop/cancel path, cancelable active run context, safe watermark/retry pass-through.
- Tests added: `client/internal/syncengine/coordinator_test.go`, `client/internal/syncengine/source_runner_test.go`
- Suite after phase: AC-15 and AC-16 green.
- ACs closed: AC-15, AC-16.
- Deviations from plan: durable watermark pass-through field added; see soft flags.
- Commit: `0911038`

### Phase 6: Status, Redaction, And Support History - Complete
- Built: redactor, memory status store, status/diagnostics snapshots, permission diagnostics, last-50 history.
- Tests added: `client/internal/syncengine/diagnostics_test.go`
- Suite after phase: all behavior ACs AC-1 through AC-23 green.
- ACs closed: AC-17, AC-18, AC-19, AC-21, AC-22.
- Deviations from plan: diagnostics status/store contract adjusted; see soft flags.
- Commit: `d66c194`

### Phase 7: App Shell And Production Adapter Wiring - Complete
- Built: orchestrated app-shell command methods and source adapter slots with fake-backed smoke tests.
- Tests added: `client/internal/appshell/orchestrated_sync_test.go`, `client/internal/syncengine/source_adapter_test.go`
- Suite after phase: AC-1 through AC-23 integration confirmation green.
- ACs closed: integration confirmation for AC-1 through AC-23.
- Deviations from plan: none.
- Commit: `467d87d`

## Hard ejects
- None.

## Soft flags
- **process-deviation - setup:** used `codex/sync-engine-orchestration-implementation` instead of `feature/sync-engine-orchestration` to match the desktop app branch convention.
- **interface-fix - Phase 4:** added blocker/cloud fields to `RunRequest`, `RunResult`, and `ScheduleResult` for shared blocker and unauthorized outcomes.
- **interface-fix - Phase 5:** added `DurableWatermark` to `SourceRunResult` and `RunResult` for safe-progress cancellation reporting.
- **interface-fix - Phase 6:** added `DiagnosticsSnapshot.Status` and made `MemoryStatusStore` pointer-backed for retained latest status/history.

## Not verified
- Real Apple Mail and iMessage source adapters against local databases.
- Real cloud upload/auth behavior through the production orchestrated source runners.
- Race detector coverage; local Go race runtime failed to build.
- Wails binding names for the new orchestrated methods.

## Full suite result
- `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine -count=1`: passing.
- `go test ./client/internal/syncengine ./client/internal/appshell ./client/tests/acceptance -count=1` with local listener binding allowed: passing.
- `go test ./client/... -count=1` with local listener binding allowed: passing.
- Determinism note: no flaky tests observed in repeated phase and final verification runs.

## Open questions / follow-ups
- Decide whether Wails should call the new orchestrated method names directly or whether legacy preference-only methods should be migrated later.
- Add real production Apple Mail/iMessage source runners behind `NewAppleMailSourceAdapter` and `NewIMessageSourceAdapter` once source configuration details are ready.
- Run race verification in an environment with a working Go race runtime.

## Sign-off
[ ] All ACs verified  [ ] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
