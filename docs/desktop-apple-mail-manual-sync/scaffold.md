# Scaffold: Desktop Apple Mail Manual Sync

## Module structure
```text
client/internal/manualsync/
  errors.go      # shared loud failure sentinel
  types.go       # acceptance/app-facing DTOs and enums
  harness.go     # acceptance harness facade
  command.go     # command, readiness, source-runner, progress seams

client/tests/acceptance/
  desktop_apple_mail_manual_sync_acceptance_test.go
```

## Public surface (per component)
- `manualsync.AcceptanceHarness`
  - `Run(context.Context, manualsync.Scenario) (manualsync.OutcomeRecord, error)` - drives one acceptance scenario through the same app-shell boundary the desktop UI will use.
  - `NewAcceptanceHarness() manualsync.AcceptanceHarness` - returns a scaffold harness that fails loudly with `manualsync.ErrNotImplemented`.
- `manualsync.Command`
  - `NewCommand(manualsync.CommandDependencies) manualsync.Command` - constructs the app-shell Manual Sync command from explicit seams.
  - `Run(context.Context, manualsync.Request) (manualsync.Result, error)` - executes a user-initiated Manual Sync command after readiness gates and run admission.
- `manualsync.ReadinessChecker`
  - `CheckReadiness(context.Context, manualsync.Request) (manualsync.ReadinessResult, error)` - evaluates API URL, pairing token, Apple Mail access, and active-run blockers before scan/upload work.
- `manualsync.SyncCoordinator`
  - `StartRun(context.Context, syncengine.RunRequest) (syncengine.RunResult, error)` - admits a non-overlapping Manual Sync run.
  - `Status(context.Context) (syncengine.StatusSnapshot, error)` - exposes compact live sync state.
  - `Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error)` - exposes bounded sanitized run diagnostics.
- `manualsync.StatusRecorder`
  - `RecordProgress(context.Context, manualsync.ProgressEvent) error` - persists or forwards sanitized live progress.
  - `RecordRunSummary(context.Context, manualsync.RunSummary) error` - persists bounded sanitized run history.
- `manualsync.AppleMailSourceRunner`
  - `NewAppleMailSourceRunner(manualsync.AppleMailSourceDependencies) manualsync.AppleMailSourceRunner` - constructs the Apple Mail source runner seam.
  - `Name() syncengine.SourceName` - identifies the runner as `syncengine.SourceAppleMail`.
  - `RunSource(context.Context, syncengine.SourceRunRequest) (syncengine.SourceRunResult, error)` - executes one Apple Mail source run for the sync engine.
- `manualsync.AppleMailAdapter`
  - `DiscoverAndScan(context.Context, manualsync.AppleMailDiscoverRequest) (manualsync.AppleMailScanResult, error)` - discovers the default Apple Mail root and returns runner-facing scan output.
- `manualsync.CloudSyncRunner`
  - `Run(context.Context, cloudsync.RunRequest) (cloudsync.RunResult, error)` - uploads normalized source-stream messages with existing cloud retry, verification, and durable progress behavior.

## Acceptance suite status
- Tests resolving against scaffold: 19/19 AC tests.
- Tests reaching good red: 19/19 AC tests fail on `manualsync.ErrNotImplemented` when `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1` is set.
- Any test still failing for the wrong reason: none observed.

## Design notes / open interface questions
- The Wails placeholder `ManualSyncResult` remains untouched for compatibility with the earlier Wails shell scaffold tests. Phase 6 should replace that placeholder path with the real app-shell Manual Sync command once backend behavior is stable.
- The scaffold keeps acceptance DTOs in `manualsync` rather than in the acceptance test file. Implementation phases should evolve these contracts deliberately and update the acceptance aliases if needed.
- `AppleMailScanResult` is intentionally a runner-facing projection, not a clone of `applemail.ScanResult`; Phase 3 can map from the production adapter without exposing adapter internals to the command boundary.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
