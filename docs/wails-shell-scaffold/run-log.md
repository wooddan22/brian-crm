# Run Log: Wails Shell Scaffold

**Branch:** feature/wails-shell-scaffold
**Started:** 2026-07-06
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/wails-shell-scaffold/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/wails_shell_scaffold_acceptance_test.go`
- Testing strategy: `docs/wails-shell-scaffold/testing-strategy.md` (`[x] Approved - all tests pending/red`)
- Scaffold: `docs/wails-shell-scaffold/scaffold.md` (`[x] Approved - scaffold complete, suite at good red`)
- Phase plan: `docs/wails-shell-scaffold/implementation-plan.md` (`[x] Approved`)

## Initial state
- User stated scaffolding is finished and requested phase orchestration.
- Created dedicated branch `feature/wails-shell-scaffold`.
- Preserved the existing root `RUN-LOG.md` because it belongs to the Cloud Sync Client run; this feature log lives in `docs/wails-shell-scaffold/run-log.md`.
- Confirmed default tests:
  - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
- Confirmed good red:
  - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`: failing only through `wails shell scaffold not implemented`.

## Phase results
- Phase 1 - Wails Project Root And Native Bootstrap: COMPLETE
  - Implemented `wailsshell.NewDesktopRuntime` with local config file, SQLite app-state, token-store selection, source-access service, and `appui.Presenter` construction.
  - Implemented startup failure projection for config, SQLite, and Keychain bootstrap failures through recoverable presenter state.
  - Added phase-scoped tests for temporary local-boundary construction, recoverable startup failure state, and Wails project metadata scoped to `client/desktop/frontend`.
  - Acceptance switched on: none. AC-1, AC-2, AC-3, and AC-8 advanced partially as planned; no AC fully closed in this phase.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell -run 'Test(NewDesktopRuntime|WailsProjectMetadata)'`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/desktop ./client/tests/acceptance`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
- Phase 2 - Presenter Binding Facade: COMPLETE
  - Implemented `wailsshell.NewBoundApp` and Wails-bound shell/access/manual-sync methods over injected `ShellPresenter` and `AccessPresenter` seams.
  - Added delegation observation for supported utility actions without recording direct utility execution.
  - Added recoverable shell/access fallback view models for nil and failing presenters, plus defensive redaction for binding view models, diagnostics, submitted pairing codes, raw bearer tokens, and token-like values.
  - Kept Manual Sync as a visible non-executing placeholder with zero scan, extract, upload, or scheduled-sync counters.
  - Added phase-scoped binding tests covering presenter delegation, manual-sync side effects, nil/failing presenter recovery, and binding redaction.
  - Acceptance switched on: none. `RunScenario` remains Phase 5 harness ownership, so AC-4 was verified through Phase 2 binding tests rather than un-gating the acceptance harness.
  - AC-4 closed at the binding facade; AC-5 and AC-9 advanced partially as planned.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell -run 'TestBoundApp'`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
- Phase 3 - Separate Compact Desktop Frontend: COMPLETE
  - Implemented a separate compact React/TypeScript utility UI under `client/desktop/frontend` over the Wails binding wrapper.
  - Added generated-binding call wrappers for startup, API URL save, pairing, connection check, background start/stop, access check/settings, diagnostics copy, disconnect, and the non-executing Manual Sync placeholder.
  - Implemented `wailsshell.InspectDesktopFrontend` source inspection for required utility controls, compact layout signals, forbidden CRM/auth terms, and imports that would reach a top-level frontend.
  - Added phase-scoped source tests for required labels/controls, Manual Sync disabled placeholder visibility with no frontend sync-work path, forbidden reference reporting, compact first-view layout signal, and binding call shape.
  - Acceptance switched on: none. `RunScenario` and real `wails dev`/`wails build` verification remain Phase 5 ownership.
  - AC-3, AC-5, AC-6, and AC-7 closed at the frontend/source-inspection layer; AC-1 and AC-9 advanced partially as planned.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell -run 'TestInspectDesktopFrontend|TestDesktopFrontend'`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
    - TypeScript no-install check: not run because `client/desktop/frontend` has no existing `node_modules` or lockfile/local dependency install to use without network/package installation.
- Phase 4 - Recoverable Startup Failures And Secret-Safe Diagnostics: COMPLETE
  - Added deterministic `access_check_failed` bootstrap injection alongside existing config, SQLite, and Keychain failure injection.
  - Projected config, SQLite, Keychain, and access startup failures through the bound desktop shell as recoverable state with usable Cloud API URL, pairing, connection, diagnostics, and disconnect controls.
  - Added frontend-side sanitization for Wails-normalized shell/access state, copied diagnostics, caught errors, submitted pairing codes, bearer tokens, raw device tokens, and Keychain token-like values.
  - Reinforced binding diagnostics/action redaction for pairing code, bearer token, raw device token, and Keychain token variants.
  - Acceptance switched on: none. `RunScenario`, acceptance harness mechanics, and Wails dev/build checks remain Phase 5 ownership.
  - AC-3 reinforced; AC-8 and AC-9 closed at the bootstrap/binding/frontend source layer as planned.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell -run 'Test(BoundDesktopRuntimeProjectsStartupFailuresAsRecoverableUsableState|DesktopFrontendRedactsSecretsBeforeRenderingAndCopying|BindingRedactionCoversPhase4SecretVariants)'`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
    - Frontend TypeScript/build check: not run because `client/desktop/frontend` has no installed dependencies or local build path available without package installation.
- Phase 5 - Acceptance Harness And Wails Environment Verification: COMPLETE
  - Implemented `wailsshell.RunScenario` over the real desktop project root, frontend source inspection, native runtime, Wails-bound presenter facade, delegation observer, failure injection, diagnostics aggregation, and manual-sync counters.
  - Added explicit external prerequisite handling for AC-1 and AC-2: the runner verifies in-process startup/frontend/binding surfaces first, then reports a documented skip if macOS, Wails CLI, or installed frontend dependencies are unavailable.
  - Added deterministic Wails command seams for `wails build` app-bundle checks and bounded `wails dev` probes when prerequisites are present.
  - Wired the acceptance harness to skip only AC-1/AC-2 for external Wails/macOS prerequisite evidence; AC-3 through AC-9 now run through the scenario runner.
  - Acceptance switched on: AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-9. AC-1 and AC-2 remain prerequisite-gated because frontend dependencies are not installed.
  - AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, and AC-9 closed through the final acceptance scenario runner.
  - AC-1 and AC-2 advanced to explicit prerequisite skip/not-verified evidence; they are not marked verified because real `wails dev` and `wails build` did not run.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell -run 'TestRunScenario'`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell -v`: passing with `TestWailsShellAC1WailsDevOpens` and `TestWailsShellAC2WailsBuildProducesMacOSApp` skipped for `frontend dependencies are not installed; running Wails would require package installation`; AC-3 through AC-9 passed.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell ./client/tests/acceptance`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
    - Wails CLI prerequisite check: `which wails` found `/Users/danielwood/go/bin/wails`.
    - Frontend dependency prerequisite check: `test -d client/desktop/frontend/node_modules` failed; `wails build`, bounded `wails dev`, and frontend TypeScript/build verification were not run because they would require package installation.
- Phase 5 correction - Frontend dependency and TypeScript verification: COMPLETE
  - Installed the desktop frontend dependencies already required for AC-1/AC-2 verification and added reproducible React type metadata through `client/desktop/frontend/package-lock.json`.
  - Added `@types/react` and `@types/react-dom` as frontend dev dependencies.
  - Made the `App.tsx` React state-updater and input change-event callback parameter types explicit without loosening `tsconfig` strictness.
  - Frontend TypeScript and production build verification now run successfully.
  - The Wails shell acceptance harness now reaches real Wails CLI execution for AC-1 and AC-2, but both remain not verified because Wails exits with `Unable to find Wails in go.mod`; correcting that requires a Go module/Wails project dependency change outside this correction's allowed working set.
  - Verification:
    - `npm install --save-dev @types/react@^18.2.0 @types/react-dom@^18.2.0` in `client/desktop/frontend`: passing; reported `2 vulnerabilities` and no audit fix was run.
    - `npm run test` in `client/desktop/frontend`: passing.
    - `npm run build` in `client/desktop/frontend`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`: failing for AC-1/AC-2 with Wails CLI `Unable to find Wails in go.mod`; no AC-3 through AC-9 failures were reported.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.

## Soft flags

### Resolved by Phase 5 correction
- type: unverified
  phase: Phase 3
  what: TypeScript no-install check was not run.
  why: `client/desktop/frontend` has no existing local dependencies or lockfile-installed toolchain, and network/package installation is outside the Phase 3 allowance.
  check: Resolved by Phase 5 correction; `npm run test` and `npm run build` now pass in `client/desktop/frontend`.
- type: unverified
  phase: Phase 4
  what: Frontend TypeScript/build verification was not run after redaction source edits.
  why: `client/desktop/frontend` still has no installed dependencies or local build path available without network/package installation.
  check: Resolved by Phase 5 correction; `npm run test` and `npm run build` now pass in `client/desktop/frontend`.
- type: unverified
  phase: Phase 5
  what: AC-1, AC-2, frontend TypeScript/build verification, `wails build`, and bounded `wails dev` were not run.
  why: Wails CLI is installed, but `client/desktop/frontend/node_modules` is absent, so running Wails/frontend commands would require package installation.
  check: Partially resolved by Phase 5 correction; frontend dependencies are installed and frontend TypeScript/build verification passes.

### Remaining
- type: unverified
  phase: Phase 5 correction
  what: AC-1 and AC-2 real Wails CLI verification remains unverified after frontend dependencies were installed.
  why: `wails dev` and `wails build` now run but fail with `Unable to find Wails in go.mod`; correcting the Go module/Wails dependency layout is outside this correction's allowed working set.
  check: Authorize a follow-up native Wails module correction, then rerun `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`.

## Hard ejects

## Stage 6 integration verification
