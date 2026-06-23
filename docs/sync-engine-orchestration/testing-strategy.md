# Acceptance Suite: Sync Engine Orchestration

## Artifact Metadata
- Feature Directory: `docs/sync-engine-orchestration/`
- Source Requirements: `docs/sync-engine-orchestration/requirements.md`
- Output File: `docs/sync-engine-orchestration/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/sync_engine_orchestration_acceptance_test.go`

## Source
- Requirements Document: `docs/sync-engine-orchestration/requirements.md`
- Codebase Context: The client already has local Apple Mail and iMessage readers, a cloud sync client, local app shell/settings/state boundaries, and watermark safety contracts. This feature adds the orchestration layer that decides when global sync runs start, prevents overlap, sequences sources, handles cancellation and catch-up triggers, and persists support-safe run diagnostics.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Scheduler behavior: fake clock and trigger harness; no real timers or sleeps.
- Source execution behavior: fake Apple Mail and iMessage source runners that record order, terminal status, counters, and sanitized diagnostics.
- Cloud/auth behavior: scripted cloud sync outcomes for unauthorized/revoked responses and source-specific upload failures.
- Persistence behavior: app-state/status store or acceptance fake exposing only latest status plus last 50 run/source summaries.
- External dependencies: real Apple Mail, iMessage, Wails UI, Cognito, backend ingestion, and production timers are not called.

## Testing Strategy Summary
The suite treats Sync Engine Orchestration as a black-box coordinator over app settings, scheduling triggers, source runners, cloud sync outcomes, cancellation, status snapshots, and persisted diagnostics. Tests assert observable trigger handling, completion-based cadence, global single-run locking, fixed Mail-then-iMessage sequencing, failure isolation, shared-blocker stopping, unauthorized pause behavior, cancellation safety, support history retention, data-integrity-first collision handling, and diagnostic redaction. Every test is pending by default through `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE`; code scaffolding should replace the placeholder harness with the real orchestration facade without renaming AC-tagged tests.

---

## Test Cases

### Test: Start Schedules Immediate Run
- **Maps to AC:** AC-1
- **Type:** Client Acceptance + Scheduler
- **Description:** Verifies Start enables background sync and triggers one immediate scheduled run when no run is active.
- **Given:** The app is configured, paired, and background sync is paused.
- **When:** The user clicks Start.
- **Then:** Background sync is enabled and exactly one scheduled run starts immediately.
- **Meaningful Red Signal:** Start only saves preference, starts no run, or starts more than one run.

### Test: Startup Catch-Up
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + Startup
- **Description:** Verifies app launch with previously enabled background sync starts one catch-up run.
- **Given:** Background sync was enabled before exit.
- **When:** The app starts again.
- **Then:** One startup-triggered catch-up run starts immediately if no run is active.
- **Meaningful Red Signal:** Startup does nothing, or queues multiple recovery runs.

### Test: Wake Catch-Up
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Resume
- **Description:** Verifies wake and app-resume recovery start one immediate catch-up run.
- **Given:** Background sync is enabled and the Mac slept or the app was suspended.
- **When:** The app resumes.
- **Then:** One wake-triggered catch-up run starts immediately if no run is active.
- **Meaningful Red Signal:** Resume waits for the next interval or starts duplicate catch-up runs.

### Test: No Missed-Interval Replay
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Edge Case
- **Description:** Verifies long sleep or downtime does not enqueue one run per missed interval.
- **Given:** The Mac was asleep for many five-minute intervals.
- **When:** The app resumes.
- **Then:** At most one catch-up run starts and no replay queue is created.
- **Meaningful Red Signal:** The scheduler computes and replays all missed ticks.

### Test: Completion-Based Cadence
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Timing
- **Description:** Verifies the next recurring run is scheduled relative to completion, not original start time.
- **Given:** Background sync is enabled.
- **When:** A scheduled run finishes.
- **Then:** The next scheduled run is planned five minutes after completion.
- **Meaningful Red Signal:** A run ending late immediately overlaps with a fixed wall-clock tick.

### Test: No Overlapping Scheduled Runs
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Collision
- **Description:** Verifies scheduled ticks are skipped, not queued, while a global run is active.
- **Given:** A scheduled sync run is still active.
- **When:** Another interval would otherwise fire.
- **Then:** No additional global run starts or queues.
- **Meaningful Red Signal:** The scheduler starts or stores a second run.

### Test: Manual Sync While Paused
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + Manual Trigger
- **Description:** Verifies Sync Now is independent from the paused background preference.
- **Given:** Background sync is paused and the app is configured and paired.
- **When:** The user clicks Sync Now.
- **Then:** One manual run starts.
- **Meaningful Red Signal:** Manual sync is blocked only because background sync is paused.

### Test: Manual Sync Rejected While Running
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + Negative
- **Description:** Verifies Sync Now reports already-running for every active trigger type.
- **Given:** A manual, scheduled, startup, or wake run is active.
- **When:** The user clicks Sync Now.
- **Then:** No second run starts and visible status reports already running.
- **Meaningful Red Signal:** Manual sync overlaps an active run or returns an ambiguous status.

### Test: Global Single-Run Lock
- **Maps to AC:** AC-9
- **Type:** Client Acceptance + Data Safety
- **Description:** Verifies every trigger honors the global single-run lock before source or upload work begins.
- **Given:** Any global sync run is active.
- **When:** Start, startup, wake, scheduled tick, or manual trigger arrives.
- **Then:** The trigger is rejected or skipped without Mail scan, iMessage scan, or upload side effects.
- **Meaningful Red Signal:** A rejected trigger still scans or uploads.

### Test: Sequential Source Order
- **Maps to AC:** AC-10
- **Type:** Client Acceptance + Source Coordination
- **Description:** Verifies Apple Mail runs before iMessage and iMessage waits for Apple Mail to finish, fail, or skip.
- **Given:** A global sync run starts.
- **When:** Source processing begins.
- **Then:** Source order is Apple Mail then iMessage, with no concurrent source start.
- **Meaningful Red Signal:** Sources run in parallel or iMessage starts first.

### Test: Source Failure Isolation
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + Failure Isolation
- **Description:** Verifies source-specific Apple Mail errors do not prevent iMessage from running.
- **Given:** Apple Mail fails with reader, permission, or upload error.
- **When:** The global run continues.
- **Then:** iMessage still runs afterward unless cancellation or a shared blocker occurs.
- **Meaningful Red Signal:** One source-specific failure aborts the whole cycle.

### Test: Partial Failure Summary
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Reporting
- **Description:** Verifies mixed source outcomes are reported as partial failure.
- **Given:** One source succeeds and the other fails.
- **When:** The run summary is recorded.
- **Then:** Overall outcome is `Partial failure`, with each source's own final status.
- **Meaningful Red Signal:** The run is reported as full failure/success or source statuses are flattened.

### Test: Shared Blocker Stops Cycle
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Parameterized Negative
- **Description:** Verifies shared blockers stop or skip remaining source work.
- **Given:** Missing API URL, missing token, unauthorized/revoked token, corrupt shared state, unavailable shared dependency, or cancellation occurs.
- **When:** A global run is active.
- **Then:** Remaining source work is skipped/stopped and the blocker is recorded as the run outcome.
- **Meaningful Red Signal:** The engine continues source work after a shared blocker.

### Test: Unauthorized Pauses Future Sync
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Auth State
- **Description:** Verifies unauthorized cloud responses pause future scheduled sync.
- **Given:** Cloud sync reports `401`, `403`, or revoked device state.
- **When:** The engine records the run result.
- **Then:** Future scheduled syncs are paused until user action restores authorization.
- **Meaningful Red Signal:** The scheduler keeps retrying unauthorized background syncs.

### Test: Stop Cancels Gracefully
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Cancellation
- **Description:** Verifies Stop disables future scheduling and requests cancellation of the active run.
- **Given:** A sync run is active.
- **When:** The user clicks Stop.
- **Then:** Future scheduled runs are disabled and the active run receives a graceful cancellation request.
- **Meaningful Red Signal:** Stop only changes UI state or abruptly abandons the active run.

### Test: Safe Progress Survives Cancellation
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Data Integrity
- **Description:** Verifies cancellation preserves already-proven durable progress and leaves unfinished work retryable.
- **Given:** Stop cancels after one or more batches were proven safe.
- **When:** The run ends.
- **Then:** Safe watermark progress remains saved and unfinished work remains eligible for later retry.
- **Meaningful Red Signal:** Cancellation rolls back safe progress or skips unfinished work.

### Test: Running Status
- **Maps to AC:** AC-17
- **Type:** Client Acceptance + Observability
- **Description:** Verifies active status includes required global/source fields and sanitized latest error.
- **Given:** A sync run is active.
- **When:** The Wails app asks for status.
- **Then:** Status includes `Syncing`, trigger, started time, active source, per-source statuses, counters, and sanitized latest error.
- **Meaningful Red Signal:** Required status fields are absent, stale, or leak sensitive data.

### Test: Source Permission Diagnostics
- **Maps to AC:** AC-18
- **Type:** Client Acceptance + Security
- **Description:** Verifies local permission failures produce generic diagnostics without private paths.
- **Given:** Apple Mail or iMessage cannot be read because of local database permission or Full Disk Access problems.
- **When:** The source task fails.
- **Then:** The source is marked failed with a generic permission diagnostic that omits private local paths.
- **Meaningful Red Signal:** Diagnostics expose `/Users/...`, database filenames, or raw local paths.

### Test: Persist Support History
- **Maps to AC:** AC-19
- **Type:** Client Acceptance + Persistence
- **Description:** Verifies diagnostics expose latest status plus bounded run/source history.
- **Given:** More than 50 runs complete, fail, partially fail, or are canceled.
- **When:** Support diagnostics are loaded.
- **Then:** Latest status plus the last 50 run summaries and source summaries are available locally.
- **Meaningful Red Signal:** History is unbounded, missing source summaries, or loses latest status.

### Test: Fixed V1 Interval
- **Maps to AC:** AC-20
- **Type:** Non-Functional + Timing
- **Description:** Verifies production recurring interval is fixed at five minutes while tests/internal config may override it.
- **Given:** Background sync is enabled in production.
- **When:** Recurring runs are scheduled.
- **Then:** The interval is fixed at five minutes unless an explicit internal/test override is active.
- **Meaningful Red Signal:** User-facing settings can change the v1 interval.

### Test: Data Integrity Prefers Skip Or Retry Over Overlap
- **Maps to AC:** AC-21
- **Type:** Non-Functional + Data Integrity
- **Description:** Verifies collisions and recovery paths prefer skipping or retrying later over unsafe overlap.
- **Given:** Trigger collisions, cancellation, sleep recovery, restart recovery, or source failures occur.
- **When:** Orchestration decides whether to scan or upload.
- **Then:** It avoids overlapping work that could race watermarks or duplicate unsafe sends.
- **Meaningful Red Signal:** A recovery or collision path starts concurrent watermark-affecting work.

### Test: Diagnostic Redaction
- **Maps to AC:** AC-22
- **Type:** Non-Functional + Security
- **Description:** Verifies every progress, summary, log, and UI diagnostic surface is sanitized.
- **Given:** Error details include message bodies, bearer tokens, pairing codes, raw headers, and private local paths.
- **When:** Diagnostics are stored or displayed.
- **Then:** None of those raw values appear on any diagnostic surface.
- **Meaningful Red Signal:** Any sensitive string is visible or persisted.

### Test: Deterministic Source Order
- **Maps to AC:** AC-23
- **Type:** Non-Functional + Determinism
- **Description:** Verifies repeated runs with identical source state and trigger use the same source order.
- **Given:** Identical available source state and trigger type.
- **When:** Two runs execute.
- **Then:** Both process sources in Mail-then-iMessage order.
- **Meaningful Red Signal:** Source order depends on map iteration, registration order, goroutine timing, or previous run state.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Start Schedules Immediate Run | `TestSyncEngineAC1StartSchedulesImmediateRun` | behavior + scheduler |
| AC-2 | Startup Catch-Up | `TestSyncEngineAC2StartupCatchUp` | startup + recovery |
| AC-3 | Wake Catch-Up | `TestSyncEngineAC3WakeCatchUp` | resume + recovery |
| AC-4 | No Missed-Interval Replay | `TestSyncEngineAC4NoMissedIntervalReplay` | edge case + scheduler |
| AC-5 | Completion-Based Cadence | `TestSyncEngineAC5CompletionBasedCadence` | timing |
| AC-6 | No Overlapping Scheduled Runs | `TestSyncEngineAC6NoOverlappingScheduledRuns` | collision + negative |
| AC-7 | Manual Sync While Paused | `TestSyncEngineAC7ManualSyncWhilePaused` | manual trigger |
| AC-8 | Manual Sync Rejected While Running | `TestSyncEngineAC8ManualSyncRejectedWhileRunning` | negative + status |
| AC-9 | Global Single-Run Lock | `TestSyncEngineAC9GlobalSingleRunLock` | data safety |
| AC-10 | Sequential Source Order | `TestSyncEngineAC10SequentialSourceOrder` | source coordination |
| AC-11 | Source Failure Isolation | `TestSyncEngineAC11SourceFailureIsolation` | failure isolation + parameterized |
| AC-12 | Partial Failure Summary | `TestSyncEngineAC12PartialFailureSummary` | reporting |
| AC-13 | Shared Blocker Stops Cycle | `TestSyncEngineAC13SharedBlockerStopsCycle` | blocker + parameterized |
| AC-14 | Unauthorized Pauses Future Sync | `TestSyncEngineAC14UnauthorizedPausesFutureSync` | auth + scheduler |
| AC-15 | Stop Cancels Gracefully | `TestSyncEngineAC15StopCancelsGracefully` | cancellation |
| AC-16 | Safe Progress Survives Cancellation | `TestSyncEngineAC16SafeProgressSurvivesCancellation` | data integrity |
| AC-17 | Running Status | `TestSyncEngineAC17RunningStatus` | observability |
| AC-18 | Source Permission Diagnostics | `TestSyncEngineAC18SourcePermissionDiagnostics` | security + diagnostics |
| AC-19 | Persist Support History | `TestSyncEngineAC19PersistSupportHistory` | persistence |
| AC-20 | Fixed V1 Interval | `TestSyncEngineAC20FixedV1Interval` | non-functional + timing |
| AC-21 | Data Integrity | `TestSyncEngineAC21DataIntegrityPrefersSkipOrRetryOverOverlap` | non-functional + data integrity |
| AC-22 | Diagnostic Redaction | `TestSyncEngineAC22DiagnosticRedaction` | non-functional + security |
| AC-23 | Deterministic Source Order | `TestSyncEngineAC23DeterministicSourceOrder` | non-functional + determinism |

## Coverage Notes
- ACs with parameterized tests: AC-3 wake/resume variants, AC-8 active trigger variants, AC-9 trigger collision variants, AC-11 source-specific failure classes, AC-13 shared blocker classes, AC-14 unauthorized response variants, AC-18 source variants, AC-21 collision/recovery variants.
- Cross-component ACs: AC-1 through AC-9 and AC-14 through AC-19 depend on app settings/state, scheduler, source runner, cloud sync, cancellation, progress, and diagnostics boundaries.
- Security-sensitive ACs: AC-17, AC-18, and AC-22 assert sanitized status, permission diagnostics, and stored/displayed diagnostic surfaces.
- Non-functional ACs: AC-20 fixed interval, AC-21 data-integrity preference, AC-22 diagnostic redaction, and AC-23 deterministic ordering.
- Gaps or risks: exact production facade names, persisted schema, and source-runner interfaces are deferred in the requirements. The pending test file uses a placeholder acceptance harness; code scaffolding should wire that harness to real interfaces while preserving the AC-tagged test names and observable assertions.

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
