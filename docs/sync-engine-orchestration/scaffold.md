# Scaffold: Sync Engine Orchestration

## Module structure
```text
client/internal/syncengine/
  errors.go       - shared loud scaffold error
  types.go        - trigger, source, outcome, status, diagnostics, and acceptance scenario/result types
  coordinator.go  - top-level coordinator facade, dependency seams, run request/result contracts
  scheduler.go    - completion-based scheduler interface and scaffold implementation
  sources.go      - source-runner interface and production adapter slot
  diagnostics.go  - redaction and support-history store contracts
  harness.go      - acceptance harness entry point wired to the scaffold

client/tests/acceptance/sync_engine_orchestration_acceptance_test.go
  wired to client/internal/syncengine through type aliases and the acceptance harness
```

## Public surface (per component)
- `syncengine.Coordinator`
  - `NewCoordinator(deps CoordinatorDependencies) *Coordinator` - constructs the global orchestration facade from explicit seams.
  - `HandleAction(ctx context.Context, scenario Scenario) (OutcomeRecord, error)` - handles app commands and lifecycle events through one observable contract.
  - `StartRun(ctx context.Context, req RunRequest) (RunResult, error)` - admits or rejects one global run before source/upload side effects occur.
  - `Stop(ctx context.Context) (OutcomeRecord, error)` - disables future scheduling and requests graceful cancellation of an active run.
  - `Status(ctx context.Context) (StatusSnapshot, error)` - returns the latest sanitized active-run snapshot.
  - `Diagnostics(ctx context.Context) (DiagnosticsSnapshot, error)` - returns latest status plus bounded support history.
- `syncengine.Scheduler`
  - `StartBackground(ctx context.Context, now time.Time) (ScheduleResult, error)` - enables background sync and requests one immediate scheduled run.
  - `OnStartup(ctx context.Context, now time.Time) (ScheduleResult, error)` - requests one restart catch-up run when eligible.
  - `OnWakeOrResume(ctx context.Context, now time.Time) (ScheduleResult, error)` - requests one wake/resume catch-up run without replaying missed intervals.
  - `OnScheduledTick(ctx context.Context, now time.Time) (ScheduleResult, error)` - admits or skips one scheduled tick under the global run lock.
  - `OnRunCompleted(ctx context.Context, completedAt time.Time) (ScheduleResult, error)` - plans the next run relative to completion time.
  - `Disable(ctx context.Context) error` - turns off future scheduled runs.
- `syncengine.SourceRunner`
  - `Name() SourceName` - returns the source identity used for deterministic ordering and summaries.
  - `RunSource(ctx context.Context, req SourceRunRequest) (SourceRunResult, error)` - runs one source with cancellation and sanitized diagnostics.
- `syncengine.StatusStore`
  - `SaveStatus(ctx context.Context, status StatusSnapshot) error` - persists latest app-visible status.
  - `RecordRunSummary(ctx context.Context, summary RunSummary) error` - persists one terminal run and its source summaries.
  - `LoadDiagnostics(ctx context.Context, limit int) (DiagnosticsSnapshot, error)` - loads bounded support diagnostics.
- `syncengine.DiagnosticSanitizer`
  - `SanitizeDiagnostic(value string) string` - removes message bodies, bearer tokens, pairing codes, raw headers, and private local paths.
- `syncengine.AcceptanceHarness`
  - `RunScenario(ctx context.Context, scenario Scenario) (OutcomeRecord, error)` - drives AC-tagged acceptance tests through the scaffolded contract.

## Acceptance suite status
- Tests resolving against scaffold: 23/23 top-level AC tests.
- Tests reaching good red: 23/23 top-level AC tests fail on `sync engine orchestration not implemented` when `SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1` is set.
- Any test still failing for the wrong reason: none observed.

Verification commands:
```sh
go test ./client/internal/syncengine ./client/tests/acceptance
SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine -count=1
go test ./client/...
```

## Design notes / open interface questions
- The scaffold creates `client/internal/syncengine` as the orchestration seam instead of expanding `client/internal/sync`, which keeps run admission, scheduling, cancellation, and diagnostics separate from source internals.
- The acceptance file now aliases `syncengine` types, so future phase implementations can change behavior without renaming AC-tagged tests.
- `Scenario` and `OutcomeRecord` are acceptance-facing projections. Phase work should keep production APIs focused on `Coordinator`, `Scheduler`, `SourceRunner`, `StatusStore`, and app-shell methods, using the harness only as a deterministic test adapter.
- `Redactor.SanitizeDiagnostic` panics with `ErrNotImplemented` because its signature returns only a string; Phase 6 should replace that panic with real redaction before any diagnostic surface uses it.
- `CompletionScheduler` and `SourceAdapter` are contract slots. Their current methods return `ErrNotImplemented` until the owning phases implement scheduler behavior and production source wiring.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
