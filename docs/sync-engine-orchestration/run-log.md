# Run Log: Sync Engine Orchestration

**Branch:** codex/sync-engine-orchestration-implementation
**Started:** 2026-06-22
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/sync-engine-orchestration/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/sync_engine_orchestration_acceptance_test.go`
- Testing strategy: `docs/sync-engine-orchestration/testing-strategy.md` (`[x] Approved - all tests pending/red`)
- Scaffold: `docs/sync-engine-orchestration/scaffold.md` (`[x] Approved - scaffold complete, suite at good red`)
- Phase plan: `docs/sync-engine-orchestration/implementation-plan.md` (`[x] Approved`)

## Initial state
- User stated phases are planned and scaffold is in place, then requested phase orchestration.
- Branch deviation:
  - Skill requests a `feature/<name>` branch.
  - This repo/app convention requests `codex/` branches, so the run uses `codex/sync-engine-orchestration-implementation`.
- Confirmed default scaffold suite:
  - `go test ./client/internal/syncengine ./client/tests/acceptance`: passing
- Confirmed full client suite:
  - `go test ./client/...`: passing
- Confirmed good red:
  - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine -count=1`: failing only through `sync engine orchestration not implemented` scaffold paths.

## Phase results
- Phase 1 - Core Run Facade And Single-Run Lock
  - status: complete
  - implemented:
    - `Coordinator.StartRun` admits a single in-memory active run and rejects concurrent triggers before source/upload side effects.
    - `Coordinator.HandleAction` routes Phase 1 manual/start/startup/wake/resume/scheduled collision scenarios through the coordinator facade.
    - Acceptance harness now uses the coordinator facade for Phase 1 scenarios.
    - Active-run rejection returns an already-running visible status and active-run snapshot.
  - tests added:
    - `client/internal/syncengine/coordinator_test.go`
  - acceptance switched on:
    - AC-7: `TestSyncEngineAC7ManualSyncWhilePaused`
    - AC-8: `TestSyncEngineAC8ManualSyncRejectedWhileRunning`
    - AC-9: `TestSyncEngineAC9GlobalSingleRunLock`
    - AC-21 partial: active-run collision subtests only
  - verification:
    - `go test ./client/internal/syncengine -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC(7|8|9|21)($|[^0-9])' -count=1`: pass
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `go test ./client/... -count=1`: pass
  - acs_closed: AC-7, AC-8, AC-9
  - partial: AC-21 active-run collision skip/no-overlap behavior only
- Phase 2 - Background Scheduler And Catch-Up Triggers
  - status: complete
  - implemented:
    - `CompletionScheduler` now enables/disables background sync through the background preference store and starts immediate scheduled, startup, wake/resume, and scheduled-tick runs through the coordinator run lock.
    - Scheduler catch-up triggers collapse sleep/restart recovery to one immediate run with no missed-interval queue.
    - Completion cadence schedules the next run at `completedAt + DefaultInterval`.
    - Scheduled ticks rejected by the active-run lock are reported as skipped with no queued run.
    - Production interval remains fixed at `DefaultInterval`; interval override is honored only when marked internal/test.
    - `Coordinator.HandleAction` routes Phase 2 scheduler actions while preserving Phase 1 manual and collision behavior.
  - tests added:
    - `client/internal/syncengine/scheduler_test.go`
  - acceptance switched on:
    - AC-1: `TestSyncEngineAC1StartSchedulesImmediateRun`
    - AC-2: `TestSyncEngineAC2StartupCatchUp`
    - AC-3: `TestSyncEngineAC3WakeCatchUp`
    - AC-4: `TestSyncEngineAC4NoMissedIntervalReplay`
    - AC-5: `TestSyncEngineAC5CompletionBasedCadence`
    - AC-6: `TestSyncEngineAC6NoOverlappingScheduledRuns`
    - AC-20: `TestSyncEngineAC20FixedV1Interval`
    - AC-21 partial: scheduler collision paths only
  - verification:
    - `go test ./client/internal/syncengine -run 'TestCompletionScheduler' -count=1`: pass
    - `go test ./client/internal/syncengine -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC([1-9]|20|21)($|[^0-9])' -count=1`: pass
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-20
  - partial: AC-21 scheduler collision skip/no-overlap behavior only
- Phase 3 - Sequential Source Runner And Outcome Aggregation
  - status: complete
  - implemented:
    - `Coordinator.StartRun` now orders admitted source runs deterministically as Apple Mail then iMessage.
    - Sources run sequentially with no concurrent source starts.
    - Source-specific failures are isolated to the source summary, and later sources still run.
    - Mixed source success/failure aggregates to `OutcomePartialFailure` while preserving per-source statuses.
    - Scenario/default source runs expose deterministic source order and Mail-before-iMessage timing to acceptance outcomes.
  - tests added:
    - `client/internal/syncengine/source_runner_test.go`
  - acceptance switched on:
    - AC-10: `TestSyncEngineAC10SequentialSourceOrder`
    - AC-11: `TestSyncEngineAC11SourceFailureIsolation`
    - AC-12: `TestSyncEngineAC12PartialFailureSummary`
    - AC-23: `TestSyncEngineAC23DeterministicSourceOrder`
    - AC-18 partial: permission failure source summaries are represented as failed; final generic redacted diagnostic text remains Phase 6
  - verification:
    - `go test ./client/internal/syncengine -run 'TestCoordinator(RunsSourcesInMailThenIMessageOrder|DoesNotStartSourcesConcurrently|ContinuesToIMessageAfterAppleMailFailures|AggregatesMixedSourceOutcomeAsPartialFailure|PreservesDeterministicSourceOrderAcrossRuns)' -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC(1[0-2]|23)($|[^0-9])' -count=1`: pass
    - `go test ./client/internal/syncengine -count=1`: pass
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC([1-9]|1[0-2]|20|21|23)($|[^0-9])' -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-10, AC-11, AC-12, AC-23
  - partial: AC-18 permission failure represented as source failure summary only; final redacted diagnostic wording remains Phase 6
- Phase 4 - Shared Blockers And Unauthorized Pause
  - status: complete
  - implemented:
    - Coordinator preflight now maps explicit shared blockers, missing API URL, missing token, unauthorized/revoked cloud state, corrupt state, unavailable dependency, and cancellation to run-level blocked/canceled outcomes.
    - Shared blockers skip remaining source work; source-returned shared blockers stop subsequent sources after recording the current source summary.
    - Unauthorized, 401, 403, and revoked cloud state disable future scheduled sync and require user action.
    - Source-specific reader, permission, and upload failures remain source-local partial failures and continue to later sources.
    - Scheduler results now carry unauthorized pause/user-action state through immediate scheduled runs.
  - tests added:
    - `client/internal/syncengine/coordinator_test.go`
    - `client/internal/syncengine/source_runner_test.go`
  - acceptance switched on:
    - AC-13: `TestSyncEngineAC13SharedBlockerStopsCycle`
    - AC-14: `TestSyncEngineAC14UnauthorizedPausesFutureSync`
    - AC-21 partial: blocker skip/stop paths only
  - verification:
    - `go test ./client/internal/syncengine -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC([1-9]|1[0-4]|20|21|23)($|[^0-9])' -count=1`: pass
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-13, AC-14
  - partial: AC-21 blocker skip/stop behavior only
- Phase 5 - Stop And Graceful Cancellation
  - status: complete
  - implemented:
    - `Coordinator.Stop` disables future scheduled sync through the existing scheduler/background preference seam.
    - Active admitted runs now own a cancelable run context, and Stop requests graceful cancellation on that context.
    - Source runners receive the active run context and cancellation returns a canceled run outcome without starting remaining source work.
    - Durable watermark progress reported by a source is passed through to the run/acceptance outcome, while unfinished work remains retry-eligible.
    - Cancellation-in-progress keeps the global run lock until the active source exits, preventing overlapping watermark-affecting work.
  - tests added:
    - `client/internal/syncengine/coordinator_test.go`
    - `client/internal/syncengine/source_runner_test.go`
  - acceptance switched on:
    - AC-15: `TestSyncEngineAC15StopCancelsGracefully`
    - AC-16: `TestSyncEngineAC16SafeProgressSurvivesCancellation`
    - AC-21 partial: cancellation paths only
  - verification:
    - `go test ./client/internal/syncengine -run 'TestCoordinator(StopDisablesSchedulingAndCancelsActiveContext|CancellationKeepsRunLockUntilSourceFinishes|CancellationPreservesDurableWatermarkAndRetryWork)' -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC(15|16)($|[^0-9])' -count=1`: pass
    - `go test ./client/internal/syncengine -count=1`: pass
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC([1-9]|1[0-6]|20|21|23)($|[^0-9])' -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-15, AC-16
  - partial: AC-21 cancellation skip/retry/no-overlap behavior only
- Phase 6 - Status, Redaction, And Support History
  - status: complete
  - implemented:
    - `Redactor.SanitizeDiagnostic` now removes message bodies, bearer tokens, pairing codes, raw headers, and private local paths.
    - `MemoryStatusStore` persists the latest sanitized status plus newest-first bounded run/source support history capped at 50 runs.
    - `Coordinator.Status` and `Coordinator.Diagnostics` expose sanitized active/latest snapshots and support history.
    - Active run status now carries trigger, started time, active source, per-source summaries, counters, and latest sanitized error.
    - Apple Mail and iMessage permission failures are normalized to generic Full Disk Access diagnostics without private paths.
    - Run, status, diagnostics, logs, UI strings, source summaries, and persisted summaries are sanitized before surfacing.
  - tests added:
    - `client/internal/syncengine/diagnostics_test.go`
  - acceptance switched on:
    - AC-17: `TestSyncEngineAC17RunningStatus`
    - AC-18: `TestSyncEngineAC18SourcePermissionDiagnostics`
    - AC-19: `TestSyncEngineAC19PersistSupportHistory`
    - AC-21: `TestSyncEngineAC21DataIntegrityPrefersSkipOrRetryOverOverlap`
    - AC-22: `TestSyncEngineAC22DiagnosticRedaction`
  - verification:
    - `go test ./client/internal/syncengine ./client/tests/acceptance -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC([1-9]|1[0-9]|2[0-3])($|[^0-9])' -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-17, AC-18, AC-19, AC-21, AC-22
  - partial: none
- Phase 7 - App Shell And Production Adapter Wiring
  - status: complete
  - implemented:
    - Added explicit app-shell orchestration methods for Sync Now, orchestrated Start/Stop, startup, wake, resume, status, and diagnostics while preserving the legacy preference-only `StartBackgroundSync` and `StopBackgroundSync` contract.
    - `App` can now use an injected `SyncCoordinator` or build a default `syncengine.Coordinator` from app settings, token state, app-state background preference, status store, and source-runner dependencies.
    - Added Apple Mail and iMessage source adapter constructors around injected source runner functions so production wiring can opt in without tests touching real local databases or cloud calls.
    - App-shell status and diagnostics paths expose the coordinator snapshots separately, keeping status from loading support diagnostics history.
  - tests added:
    - `client/internal/appshell/orchestrated_sync_test.go`
    - `client/internal/syncengine/source_adapter_test.go`
  - acceptance switched on:
    - AC-1 through AC-23 integration confirmation
  - verification:
    - `go test ./client/internal/syncengine ./client/internal/appshell ./client/tests/acceptance -count=1`: pass
    - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine -count=1`: pass
    - `go test ./client/... -count=1`: pass with approved Go test execution path for build-cache and local httptest binding access
  - acs_closed: AC-1 through AC-23 integration confirmation
  - partial: none

## Soft flags
- type: process-deviation
  phase: setup
  what: Used `codex/sync-engine-orchestration-implementation` instead of `feature/sync-engine-orchestration`.
  why: The desktop app branch convention explicitly asks for `codex/` by default; the branch is still a dedicated discardable implementation branch.
  check: Confirm this branch naming is acceptable for review.
- type: interface-fix
  phase: Phase 4
  what: Added phase-local blocker/cloud fields to `RunRequest`, `RunResult`, and `ScheduleResult`.
  why: Phase 4 needed the coordinator and scheduler seams to carry shared blocker, unauthorized pause, and user-action outcomes without touching approved acceptance tests.
  check: Confirm these fields match the intended production adapter contract in the final app-shell wiring phase.
- type: interface-fix
  phase: Phase 5
  what: Added `DurableWatermark` pass-through to `SourceRunResult` and `RunResult`.
  why: AC-16 requires already-proven safe progress to remain observable after cancellation without implementing Phase 6 status/history persistence.
  check: Confirm this is the intended production source-runner contract for watermark-safe batch commits.
- type: interface-fix
  phase: Phase 6
  what: Added `DiagnosticsSnapshot.Status` and made `MemoryStatusStore` pointer-backed so the in-memory diagnostics contract can retain latest status and bounded history.
  why: The scaffold requires diagnostics to load latest status plus support history, and an empty value store could not preserve restart/load behavior across coordinator instances.
  check: Confirm the Phase 7 app-shell adapter should expose `DiagnosticsSnapshot.Status` and share a status-store instance across the coordinator lifecycle.

## Hard ejects

## Stage 6 integration verification
- Full Sync Engine acceptance:
  - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine -count=1`: passing
- Integration slice:
  - `go test ./client/internal/syncengine ./client/internal/appshell ./client/tests/acceptance -count=1`: failed in default sandbox only because existing `httptest` tests could not bind local listener ports.
  - `go test ./client/internal/syncengine ./client/internal/appshell ./client/tests/acceptance -count=1` with local test server binding allowed: passing
- Full client suite:
  - `go test ./client/... -count=1` with local test server binding allowed: passing
- Exploratory checks:
  - `go test ./client/internal/syncengine -run 'TestCoordinator(RejectsTriggersWhileRunActive|RejectedTriggersDoNotInvokeSourceSideEffects|StopDisablesSchedulingAndCancelsActiveContext|CancellationKeepsRunLockUntilSourceFinishes)|TestRedactor|TestMemoryStatusStore' -count=1`: passing
  - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestSyncEngineAC(8|9|13|15|17|19|21|22|23)($|[^0-9])' -count=1`: passing
- Non-functional checks:
  - AC-20 fixed interval verified by full acceptance suite and scheduler tests.
  - AC-21 no-overlap/data-integrity preference verified by collision, blocker, cancellation, and acceptance checks.
  - AC-22 diagnostic redaction verified across status, logs, UI strings, source summaries, and persisted summaries.
  - AC-23 deterministic source order verified by acceptance and source-runner tests.
- Verification limits:
  - `go test -race ./client/internal/syncengine -count=1` could not run in this local Go setup: `runtime/race: package testmain: cannot find package`.
  - Production Apple Mail, iMessage, real local databases, Keychain, and cloud calls were not exercised; adapter tests use fakes and injected runner slots.
- Handoff overview:
  - `docs/sync-engine-orchestration/handoff-overview.md`
