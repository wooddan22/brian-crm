# Scaffold: Wails Shell Scaffold

## Module structure
```text
client/internal/wailsshell/
  errors.go        # shared loud-failure sentinel
  types.go         # acceptance scenario/outcome and inspection contracts
  bootstrap.go     # native runtime construction and Wails app startup contracts
  bindings.go      # Wails-bound presenter facade contracts
  frontend.go      # desktop frontend source inspection contract
  scenario.go      # acceptance harness scenario runner contract

client/desktop/
  main.go          # Wails app entrypoint shell
  wails.json       # Wails project metadata and frontend command wiring
  frontend/
    package.json
    tsconfig.json
    index.html
    src/
      App.tsx
      main.tsx
      styles.css
      wails-bindings.ts

client/tests/acceptance/
  wails_shell_scaffold_acceptance_test.go # wired to client/internal/wailsshell
```

## Public surface (per component)
- `wailsshell.ErrNotImplemented`
  - Shared sentinel returned by every scaffolded entrypoint until implementation phases replace the stubs.
- `wailsshell.Scenario`
  - Acceptance-visible request describing Wails dev/build, startup, utility action, manual sync, failure, diagnostics, and secret-surface scenarios.
- `wailsshell.Outcome`
  - Acceptance-visible result containing command status, rendered text/control/status surfaces, presenter delegation observations, manual sync side-effect counters, layout/scope flags, failure flags, and recovery flags.
- `wailsshell.NewDesktopRuntime(ctx, options) (*DesktopRuntime, error)`
  - Constructs the native runtime around local config, SQLite app-state, Keychain, source-access, and `appui.Presenter`; currently fails loudly.
- `wailsshell.RunDesktopApp(ctx, options) error`
  - Starts the Wails desktop app from `client/desktop/main.go`; currently fails loudly.
- `wailsshell.NewBoundApp(options) (*BoundApp, error)`
  - Creates the object exported to Wails from shell/access presenter seams and optional delegation observer; currently fails loudly.
- `wailsshell.BoundApp`
  - `Startup(ctx) (appui.ShellViewModel, error)` - render initial utility state.
  - `SaveAPIURL(ctx, rawURL) (appui.ShellViewModel, error)` - delegate API URL save.
  - `PairDevice(ctx, code) (appui.ShellViewModel, error)` - delegate pairing.
  - `CheckConnection(ctx) (appui.ShellViewModel, error)` - delegate connection check.
  - `StartBackgroundSync(ctx) (appui.ShellViewModel, error)` - delegate background enablement.
  - `StopBackgroundSync(ctx) (appui.ShellViewModel, error)` - delegate background pausing.
  - `CheckAccess(ctx) (appui.AccessChecklistViewModel, error)` - delegate source-access check.
  - `OpenFullDiskAccessSettings(ctx) (appui.AccessChecklistViewModel, error)` - delegate recovery settings action.
  - `CopyDiagnostics(ctx) (string, error)` - return sanitized diagnostics.
  - `Disconnect(ctx) (appui.ShellViewModel, error)` - delegate disconnect.
  - `ManualSync(ctx) (ManualSyncResult, error)` - expose visible non-executing manual sync placeholder.
- `wailsshell.InspectDesktopFrontend(root) (FrontendInspection, error)`
  - Inspects the separate desktop frontend for required utility controls and forbidden web-app references; currently fails loudly.
- `wailsshell.RunScenario(scenario) (Outcome, error)`
  - Acceptance harness entrypoint over the desktop project, bindings, frontend inspection, failure injection, and observable outcomes; currently fails loudly.
- `client/desktop/frontend/src/wails-bindings.ts`
  - TypeScript shell/access/manual-sync contracts matching the Go binding surface; all exported functions throw `wails shell scaffold not implemented`.
- `client/desktop/frontend/src/App.tsx`
  - Minimal compact utility view skeleton exposing the required controls while deferring startup/action behavior.

## Acceptance suite status
- Tests resolving against scaffold: 9/9 AC-tagged tests.
- Tests reaching good red (NotImplementedError/assertion, not import/compile): 9/9 AC-tagged tests. Parameterized subtests for AC-4 and AC-8 also reach `wails shell scaffold not implemented`.
- Any test still failing for the wrong reason: none.

Evidence:
- `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/tests/acceptance -run WailsShell` passes with the feature flag off.
- `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell` fails on the shared good-red sentinel for all AC-tagged tests.
- `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/desktop` passes.
- `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...` passes when run with loopback permission for existing `httptest`-based packages.

## Design notes / open interface questions
- The importable contract lives in `client/internal/wailsshell` because acceptance tests cannot import a `main` package from `client/desktop`.
- The scaffold intentionally avoids importing the Wails Go module. The implementation phase should add the real Wails startup dependency when the native bootstrap is implemented.
- `InspectDesktopFrontend` is part of the Go scaffold so AC-6 can fail good-red before source inspection behavior is implemented, instead of accidentally passing from placeholder files.
- The frontend has typed binding stubs but no installed local dependencies yet; dependency installation/build verification belongs to the implementation and integration phases.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
