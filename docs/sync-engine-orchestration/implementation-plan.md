# Phase Plan: Sync Engine Orchestration

## Phase ordering rationale
The plan starts with the smallest behavior that every other slice depends on: a global orchestration facade with trigger/result types and a single-run lock. Scheduler and app lifecycle triggers come next because they can use that lock without needing real source work yet. Source sequencing follows as a vertical run slice over fake Apple Mail and iMessage runners, then blocker/auth behavior layers onto the same run coordinator. Cancellation is separate because it spans Start/Stop state, in-flight context cancellation, and watermark-safe retry semantics. Diagnostics persistence comes after the result model is stable. The final phase binds the orchestrator into the existing app shell commands and acceptance harness without reopening the lower-level seams.

## Phase 1: Core Run Facade And Single-Run Lock
- **Seam / boundary:** New sync orchestration package or submodule, centered on a `Coordinator` facade and in-memory run guard.
- **Owns (interfaces/components):** Trigger enum, run/outcome/source status types, `StartRun`/`TryStart` contract, active-run snapshot, already-running rejection result, fake-clock injection, and no-source-work short-circuit for rejected triggers.
- **Phase-scoped tests (written in Stage 5):** Unit tests for manual/scheduled/startup/wake trigger admission; active-run rejection; no Mail/iMessage/upload side effects after rejection; already-running visible status; deterministic trigger state snapshots.
- **Acceptance criteria satisfied:** AC-7 (full), AC-8 (full), AC-9 (full), AC-21 (partial - reinforced in Phases 2, 5, and 6).
- **Context-fit note:** Working set is the requirements, testing strategy, acceptance harness trigger fields, and a new small coordinator boundary. It avoids app-shell persistence, scheduler cadence, source runners, and SQLite history, so it fits comfortably inside the early context band.
- **Leaves system green:** Yes - coordinator unit tests pass; acceptance bodies for AC-7, AC-8, and AC-9 can be enabled against the harness with other ACs still pending/skipped.

## Phase 2: Background Scheduler And Catch-Up Triggers
- **Seam / boundary:** Scheduler/timer abstraction over the Phase 1 coordinator and existing background preference state.
- **Owns (interfaces/components):** `StartBackground`, `OnStartup`, `OnWakeOrResume`, `OnScheduledTick`, `OnRunCompleted`, fixed production interval, internal/test interval override, completion-based next-run calculation, and missed-interval collapse to one catch-up run.
- **Phase-scoped tests (written in Stage 5):** Fake-clock scheduler tests for Start immediate run, startup catch-up, wake/resume catch-up, no missed-interval replay, completion-plus-five-minute cadence, scheduled tick skip while active, and production interval override rejection.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (full), AC-3 (full), AC-4 (full), AC-5 (full), AC-6 (full), AC-20 (full), AC-21 (partial - scheduler collision paths complete).
- **Context-fit note:** Working set is Phase 1 coordinator plus scheduler tests and app background preference interfaces. It does not require source execution, cloud upload, cancellation plumbing, or diagnostics storage.
- **Leaves system green:** Yes - scheduler and coordinator tests pass; AC-1 through AC-9 and AC-20 can be enabled with prior acceptance tests still green.

## Phase 3: Sequential Source Runner And Outcome Aggregation
- **Seam / boundary:** Source-runner interface consumed by the coordinator, with concrete adapters deferred behind the existing `client/internal/sync` Apple Mail and iMessage boundaries.
- **Owns (interfaces/components):** `SourceRunner` interface, fixed source list `[Apple Mail, iMessage]`, sequential execution loop, source counters, per-source summaries, source-specific failure isolation, partial-failure aggregation, and deterministic source order.
- **Phase-scoped tests (written in Stage 5):** Fake source-runner tests proving Mail-before-iMessage ordering, no concurrent source starts, iMessage runs after Mail reader/permission/upload failures, mixed success/failure yields partial failure, and repeated runs preserve source order.
- **Acceptance criteria satisfied:** AC-10 (full), AC-11 (full), AC-12 (full), AC-18 (partial - diagnostic text finalized in Phase 6), AC-23 (full).
- **Context-fit note:** Working set is the run coordinator and source-runner contract plus fake runners. It does not need production Apple Mail/iMessage reader internals beyond adapter-shaped interfaces.
- **Leaves system green:** Yes - source sequencing tests pass; AC-10, AC-11, AC-12, and AC-23 can be enabled while diagnostics-redaction ACs remain partially pending.

## Phase 4: Shared Blockers And Unauthorized Pause
- **Seam / boundary:** Preflight/blocker classifier and auth/cloud outcome handling between app settings, token presence, source runners, and scheduler state.
- **Owns (interfaces/components):** Shared blocker types for missing API URL, missing token, corrupt local state, unavailable dependency, unauthorized/revoked cloud state, blocker-to-outcome mapping, remaining-source skip behavior, and scheduler pause/user-action-required state after 401/403/revoked responses.
- **Phase-scoped tests (written in Stage 5):** Parameterized blocker tests for each shared blocker; tests proving remaining sources are skipped after a blocker; unauthorized/revoked cloud response tests that pause future scheduled sync until user action; no source-specific failure misclassified as shared blocker.
- **Acceptance criteria satisfied:** AC-13 (full), AC-14 (full), AC-21 (partial - blocker paths complete).
- **Context-fit note:** Working set is the coordinator, scheduler pause state, small auth/config preflight fakes, and cloud outcome classification. It avoids cancellation and persistent diagnostics history.
- **Leaves system green:** Yes - blocker and unauthorized tests pass; AC-13 and AC-14 can be enabled with AC-1 through AC-12, AC-20, and AC-23 still green.

## Phase 5: Stop And Graceful Cancellation
- **Seam / boundary:** App command cancellation boundary over the active run context and existing watermark-safe source contracts.
- **Owns (interfaces/components):** `StopBackground`/`CancelActiveRun` orchestration, future scheduled-run disablement, active-run cancellation request, canceling/canceled visible status, safe-progress preservation pass-through, and retry-eligible unfinished work reporting.
- **Phase-scoped tests (written in Stage 5):** Stop disables scheduling and cancels the active context; source runner observes cancellation without abrupt state loss; already-proven watermark progress remains durable; unfinished work remains retryable; collision after cancellation still does not overlap watermark-affecting work.
- **Acceptance criteria satisfied:** AC-15 (full), AC-16 (full), AC-21 (partial - cancellation paths complete).
- **Context-fit note:** Working set is Phase 1-4 orchestration plus fake cancellable runners and fake watermark/result state. It does not require diagnostics persistence or UI presenter code.
- **Leaves system green:** Yes - cancellation tests pass; AC-15 and AC-16 can be enabled with all prior enabled tests passing.

## Phase 6: Status, Redaction, And Support History
- **Seam / boundary:** Status/diagnostics store, redaction helper, and support-history query facade.
- **Owns (interfaces/components):** Running status snapshot, active source updates, attempted/created/duplicate/invalid/quarantined/error counters, sanitized latest error, permission diagnostic normalization, persisted latest status, last-50 run/source summaries, all diagnostic-surface redaction, and SQLite/app-state integration if persistence is production-backed.
- **Phase-scoped tests (written in Stage 5):** Status snapshot tests during an active run; permission diagnostic tests for Apple Mail and iMessage; redaction table tests for message bodies, bearer tokens, pairing codes, raw headers, and private local paths; bounded history persistence tests for more than 50 runs; restart/load diagnostics tests.
- **Acceptance criteria satisfied:** AC-17 (full), AC-18 (full), AC-19 (full), AC-22 (full), AC-21 (full - final data-integrity diagnostic surfaces complete).
- **Context-fit note:** Working set is the stable result/status model plus app-state persistence and redaction tests. It avoids scheduler algorithm changes and source-runner sequencing changes.
- **Leaves system green:** Yes - diagnostics tests pass; AC-17, AC-18, AC-19, AC-21, and AC-22 can be enabled, completing the orchestration behavior suite except final app-shell wiring.

## Phase 7: App Shell And Production Adapter Wiring
- **Seam / boundary:** Existing `client/internal/appshell.App` facade, Wails-facing commands, and production adapters from the orchestrator into existing sync source paths.
- **Owns (interfaces/components):** App-shell methods for Start, Stop, Sync Now, startup, wake/resume, status, and diagnostics; dependency injection from app settings/token/app-state stores into the coordinator; production source-runner adapters for existing Apple Mail and iMessage sync paths; final confirmation that the incrementally wired acceptance harness exercises the same coordinator contract exposed to the app shell.
- **Phase-scoped tests (written in Stage 5):** App facade tests proving commands delegate to the orchestrator with the right dependencies; integration tests for representative scenarios across trigger, source, cancellation, and diagnostics behavior; production adapter smoke tests with fakes proving no real local databases or cloud calls are made in acceptance tests.
- **Acceptance criteria satisfied:** AC-1 through AC-23 (integration confirmation only; behavioral satisfaction remains owned by Phases 1-6).
- **Context-fit note:** Working set is the app-shell facade, coordinator public interfaces, acceptance harness, and thin production adapters. The heavy behavior has already landed behind stable seams, keeping final wiring small enough for one focused session.
- **Leaves system green:** Yes - `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run SyncEngine` passes, and `go test ./client/...` passes.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 2 | Phase 2 |
| AC-2 | Phase 2 | Phase 2 |
| AC-3 | Phase 2 | Phase 2 |
| AC-4 | Phase 2 | Phase 2 |
| AC-5 | Phase 2 | Phase 2 |
| AC-6 | Phase 2 | Phase 2 |
| AC-7 | Phase 1 | Phase 1 |
| AC-8 | Phase 1 | Phase 1 |
| AC-9 | Phase 1 | Phase 1 |
| AC-10 | Phase 3 | Phase 3 |
| AC-11 | Phase 3 | Phase 3 |
| AC-12 | Phase 3 | Phase 3 |
| AC-13 | Phase 4 | Phase 4 |
| AC-14 | Phase 4 | Phase 4 |
| AC-15 | Phase 5 | Phase 5 |
| AC-16 | Phase 5 | Phase 5 |
| AC-17 | Phase 6 | Phase 6 |
| AC-18 | Phase 3 (partial), Phase 6 | Phase 6 |
| AC-19 | Phase 6 | Phase 6 |
| AC-20 | Phase 2 | Phase 2 |
| AC-21 | Phase 1 (partial), Phase 2 (partial), Phase 4 (partial), Phase 5 (partial), Phase 6 | Phase 6 |
| AC-22 | Phase 6 | Phase 6 |
| AC-23 | Phase 3 | Phase 3 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
