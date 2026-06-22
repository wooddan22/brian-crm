# Feature: Sync Engine Orchestration

## Summary
Sync Engine Orchestration coordinates reliable manual and scheduled sync runs across Apple Mail and iMessage in the Wails macOS app. It decides when syncs run, prevents overlapping work, handles wake/restart catch-up, isolates source failures, and exposes support-safe progress diagnostics while relying on existing readers, cloud upload, and watermark logic for source internals.

## Users
- Wails app user: starts/stops background sync, runs manual sync, and views status.
- Wails app shell: invokes orchestration and renders sync state.
- Apple Mail reader: runs as one orchestrated source task.
- iMessage reader: runs as one orchestrated source task.
- Cloud sync client: uploads source batches and reports safe outcomes.
- Local watermark store: persists per-source progress, run metadata, and duplicate-safe state.

## Requirements
- The engine must coordinate Apple Mail and iMessage syncs in one global sync run.
- The engine must enforce only one global sync run at a time.
- The engine must process sources sequentially in fixed order: Apple Mail, then iMessage.
- A source-specific failure must not prevent the next source from running unless a shared blocker or cancellation occurs.
- Background sync must run immediately when started or when the app launches/wakes with background sync enabled.
- After each completed background run, the next run must be scheduled 5 minutes after completion.
- If a run takes longer than 5 minutes, scheduled ticks must not overlap or queue.
- Manual sync must be allowed even when background sync is paused, if the app is configured and paired.
- Manual sync must be rejected with a visible "already running" status when any global sync run is active.
- Stop must disable future scheduled runs and request graceful cancellation of any active run.
- On Mac wake, app suspension recovery, or app restart with background sync enabled, the engine must start one immediate catch-up run if no run is active.
- The engine must not replay one missed run per elapsed interval after sleep or downtime.
- Overall run status must distinguish full success, partial failure, failure, cancellation, skipped, and already-running rejection.
- Per-source status must distinguish succeeded, failed, skipped, and canceled.
- User-visible progress must include overall state, trigger, started time, active source, per-source statuses, counters, and sanitized latest error.
- Support diagnostics must persist the latest status plus the last 50 run summaries and source summaries.
- Diagnostics must not expose message bodies, bearer tokens, pairing codes, raw headers, or private local paths.
- Unauthorized or revoked cloud state must stop the cycle and pause further sync until user action.

## Acceptance Criteria

### AC-1: Start Schedules Immediate Run
- Given the app is configured, paired, and background sync is paused
- When the user clicks Start
- Then background sync is enabled and one scheduled sync run starts immediately if no run is active

### AC-2: Startup Catch-Up
- Given background sync was enabled before the app exited
- When the app starts again
- Then the engine starts one catch-up sync run immediately if no run is active

### AC-3: Wake Catch-Up
- Given background sync is enabled and the Mac was asleep or the app was suspended
- When the app resumes
- Then the engine starts one catch-up sync run immediately if no run is active

### AC-4: No Missed-Interval Replay
- Given the Mac was asleep for multiple scheduling intervals
- When the app resumes
- Then the engine starts at most one catch-up run and does not queue one run per missed interval

### AC-5: Completion-Based Cadence
- Given background sync is enabled
- When a scheduled run finishes
- Then the next scheduled run is planned 5 minutes after that completion time

### AC-6: No Overlapping Scheduled Runs
- Given a scheduled sync run is still active when another interval would otherwise fire
- When the scheduler evaluates the tick
- Then it does not start or queue another global sync run

### AC-7: Manual Sync While Paused
- Given background sync is paused and the app is configured and paired
- When the user clicks Sync Now
- Then the engine starts one manual sync run

### AC-8: Manual Sync Rejected While Running
- Given any manual, scheduled, startup, or wake sync run is active
- When the user clicks Sync Now
- Then no second run starts and the visible status reports that sync is already running

### AC-9: Global Single-Run Lock
- Given any sync trigger occurs while a global sync run is active
- When the engine handles the trigger
- Then it rejects or skips the trigger without scanning Mail, scanning iMessage, or uploading messages for a second run

### AC-10: Sequential Source Order
- Given a global sync run starts
- When source processing begins
- Then Apple Mail runs before iMessage, and iMessage does not start until the Apple Mail task finishes, fails, or is skipped

### AC-11: Source Failure Isolation
- Given Apple Mail fails with a source-specific reader, permission, or upload error
- When the global run continues
- Then iMessage still runs afterward unless the run was canceled or a shared blocker occurred

### AC-12: Partial Failure Summary
- Given one source succeeds and the other source fails
- When the run summary is recorded
- Then the overall run outcome is `Partial failure` and each source summary shows its own final status

### AC-13: Shared Blocker Stops Cycle
- Given the engine detects a missing API URL, missing token, unauthorized/revoked token, corrupted shared local state, unavailable shared dependency, or user cancellation
- When a global run is active
- Then the engine stops or skips remaining source work and records the shared blocker as the run outcome

### AC-14: Unauthorized Pauses Future Sync
- Given the cloud sync client reports `401`, `403`, or revoked device state
- When the engine records the run result
- Then future scheduled syncs are paused until user action restores authorization

### AC-15: Stop Cancels Gracefully
- Given a sync run is active
- When the user clicks Stop
- Then future scheduled runs are disabled and the active run receives a graceful cancellation request

### AC-16: Safe Progress Survives Cancellation
- Given Stop cancels an active run after one or more batches were already proven safe
- When the run ends
- Then already-durable watermark progress remains saved and unfinished work remains eligible for a later retry

### AC-17: Running Status
- Given a sync run is active
- When the Wails app asks for status
- Then it receives `Syncing`, trigger, started time, active source, per-source statuses, attempted/created/duplicate/invalid/quarantined/error counts, and sanitized latest error

### AC-18: Source Permission Diagnostics
- Given Apple Mail or iMessage cannot be read because of local database permission or Full Disk Access problems
- When the source task fails
- Then the source is marked failed with a generic permission diagnostic that does not expose private local paths

### AC-19: Persist Support History
- Given sync runs complete, fail, partially fail, or are canceled
- When support diagnostics are loaded
- Then the latest status plus the last 50 run summaries and source summaries are available locally

## Non-Functional Criteria

### AC-20: Fixed V1 Interval
- Given background sync is enabled in production
- When scheduling recurring runs
- Then the interval is fixed at 5 minutes, with override allowed only for tests or internal configuration

### AC-21: Data Integrity
- Given trigger collisions, cancellation, sleep recovery, restart recovery, or source failures occur
- When orchestration decides whether to scan or upload
- Then it prefers skipping or retrying later over starting overlapping work that could race watermarks or duplicate unsafe sends

### AC-22: Diagnostic Redaction
- Given sync progress, run summaries, source summaries, logs, or UI diagnostics are stored or displayed
- When they include error details
- Then they do not include message bodies, bearer tokens, pairing codes, raw headers, or private local paths

### AC-23: Deterministic Source Order
- Given identical available source state and trigger type
- When two runs execute
- Then they process sources in the same Mail-then-iMessage order for predictable testing and support

## Edge Cases & Constraints
- Duplicate sends are acceptable only when produced by retry/replay through existing idempotent cloud and watermark safety rules.
- The orchestrator must not advance watermarks directly except through existing source/cloud/watermark contracts.
- A source failure is isolated unless it represents a shared app, auth, state, dependency, or cancellation blocker.
- Start/Stop controls scheduled background sync; Sync Now is a separate manual action.
- The scheduler uses completion-based cadence, not wall-clock fixed-rate overlap.
- Sleep, restart, and app suspension catch-up use one immediate run, not interval replay.
- Fixed 5-minute interval is not user-configurable in v1.
- Source processing is sequential in v1; internal fan-out is out of scope.

## Decisions & Assumptions
- Decision: Sync Engine Orchestration owns when syncs run and how source tasks are coordinated, not reader, ingestion, AI, or upload internals.
- Decision: enforce one global sync run at a time.
- Decision: process Mail first, then iMessage.
- Decision: run both sources independently inside one global run and report partial failure when only one source fails.
- Decision: source-specific failures do not block the next source.
- Decision: shared blockers stop the cycle.
- Decision: background sync starts immediately on Start, startup, and wake when enabled.
- Decision: use 5 minutes after completion as the recurring cadence.
- Decision: manual Sync Now is available while background sync is paused.
- Decision: manual Sync Now is rejected while another run is active.
- Decision: Stop disables future scheduling and requests graceful cancellation of the active run.
- Decision: keep latest status and last 50 run/source summaries for support.
- Assumption: existing cloud sync and watermark contracts provide duplicate-safe replay and per-batch safe advancement.
- Assumption: Wails app shell can expose a Sync Now action in this phase.

## Out of Scope
- Apple Mail reader internals.
- iMessage reader internals.
- Backend ingestion internals.
- AI classification, extraction, or processing.
- Cloud upload retry semantics already covered by Cloud Sync Client.
- Watermark cursor validation and advancement internals already covered by Local Watermark Store.
- User-configurable sync interval.
- Parallel source processing.
- CRM dashboard features.

## Open / Deferred Questions
- Exact Go package/type names for scheduler, run coordinator, source runner, and status store.
- Exact persisted schema for run summaries and source summaries.
- Whether future versions should expose configurable interval, source ordering, or per-source enable/disable controls.
- Whether future versions should add a user-facing resync/reset action.

## Status
[x] Draft  [x] Reviewed  [x] Approved
