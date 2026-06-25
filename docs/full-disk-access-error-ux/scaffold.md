# Scaffold: Full Disk Access + Error UX

## Module structure
```text
client/internal/sourceaccess/
  errors.go       # feature ErrNotImplemented
  types.go        # source, state, probe, scenario, outcome, summary contracts
  interfaces.go   # checker, store, settings, sync-gate, projector seams
  service.go      # app-facing facade method signatures
  harness.go      # acceptance harness entrypoint

client/internal/appshell/
  access.go       # app facade source-access command signatures

client/internal/appui/
  access.go       # presenter checklist/copy/action signatures

client/tests/acceptance/
  full_disk_access_error_ux_acceptance_test.go # wired to sourceaccess harness
```

## Public surface (per component)
- `sourceaccess.Runner`
  - `RunScenario(context.Context, Scenario) (Outcome, error)` - drives one AC-tagged scenario through the feature contract.
- `sourceaccess.Service`
  - `CheckAccess(context.Context, CheckRequest) (Outcome, error)` - refreshes local source access state for startup, foreground, retry, and explicit checks.
  - `OpenSystemSettings(context.Context) (Outcome, error)` - attempts Full Disk Access pane recovery or returns fallback instructions.
  - `RunSyncWithAccessGate(context.Context, SyncGateRequest) (Outcome, error)` - admits only Ready sources before manual or scheduled sync.
  - `Diagnostics(context.Context) (Outcome, error)` - returns sanitized source-access diagnostics.
  - `Render(context.Context, ProjectRequest) (Outcome, error)` - projects source-access state into UI copy, actions, and labels.
- `sourceaccess.Checker`
  - `CheckAccess(context.Context, CheckRequest) (CheckResult, error)` - probes sources read-only without extraction, counting, display, upload, or mutation.
- `sourceaccess.Store`
  - `SaveAccessResult(context.Context, CheckResult) error` - persists latest state and bounded summaries.
  - `LoadAccessSnapshot(context.Context) (Snapshot, error)` - loads latest state plus last successful check times.
  - `LoadAccessSummaries(context.Context, int) ([]Summary, error)` - loads sanitized bounded access-check history.
- `sourceaccess.SettingsOpener`
  - `OpenFullDiskAccessSettings(context.Context) (SettingsOpenResult, error)` - opens or falls back without modifying macOS privacy permissions.
- `sourceaccess.SyncGate`
  - `GateSync(context.Context, SyncGateRequest) (SyncGateResult, error)` - derives ready and skipped sources before sync work starts.
- `sourceaccess.Projector`
  - `Project(context.Context, ProjectRequest) (Outcome, error)` - maps state to presenter-visible checklist output.
- `appshell.App`
  - `CheckAccess(context.Context) (sourceaccess.Outcome, error)` - explicit local access check.
  - `HandleAccessStartup(context.Context) (sourceaccess.Outcome, error)` - startup refresh hook.
  - `RefreshAccessOnForeground(context.Context) (sourceaccess.Outcome, error)` - foreground refresh hook.
  - `RetryAccessCheck(context.Context) (sourceaccess.Outcome, error)` - retry-after-grant hook.
  - `OpenFullDiskAccessSettings(context.Context) (sourceaccess.Outcome, error)` - System Settings recovery command.
  - `AccessDiagnostics(context.Context) (sourceaccess.Outcome, error)` - sanitized diagnostics command.
  - `RunSyncWithAccessGate(context.Context, sourceaccess.Action) (sourceaccess.Outcome, error)` - pre-sync access gate.
- `appui.Presenter`
  - `RenderAccessChecklist(context.Context) (AccessChecklistViewModel, error)` - renders proactive/per-source access checklist.
  - `CheckAccess(context.Context) (AccessChecklistViewModel, error)` - Wails-facing check action.
  - `RetryAccessCheck(context.Context) (AccessChecklistViewModel, error)` - Wails-facing retry action.
  - `OpenFullDiskAccessSettings(context.Context) (AccessChecklistViewModel, error)` - Wails-facing recovery action.
  - `CopyAccessDiagnostics(context.Context) (string, error)` - returns sanitized diagnostics for clipboard copy.

## Acceptance suite status
- Tests resolving against scaffold: 26/26 AC tests.
- Tests reaching good red: 26/26 AC tests, covering 38/38 scenario/subtest invocations.
- Any test still failing for the wrong reason: none in `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 go test ./client/tests/acceptance -run FullDiskAccess`; all failures were `full disk access error UX not implemented`.

## Design notes / open interface questions
- Source access is isolated in `client/internal/sourceaccess` so probe classification, storage, app lifecycle, sync gating, System Settings, and presenter projection can be implemented phase-by-phase behind stable interfaces.
- The scaffold intentionally keeps `appui.AccessShellApp` separate from the existing connection-oriented `appui.ShellApp`, avoiding churn in already implemented app-shell settings tests.
- Persistence is represented by `sourceaccess.Store`; the implementation phase can decide whether the concrete SQLite code lives directly under `appstate` or behind an adapter while keeping the public feature contract stable.
- System Settings opening is modeled as evidence of an attempted recovery action only. The contract explicitly exposes whether permission mutation was attempted so tests can pin the no-auto-grant constraint.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
