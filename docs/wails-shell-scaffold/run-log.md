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
- Phase 5 correction - Wails module and real build verification: COMPLETE
  - Added the Wails v2 dependency to `client/go.mod` with `go get github.com/wailsapp/wails/v2@v2.13.0` and retained the repo's existing `go 1.24.5` module directive.
  - Replaced the desktop startup placeholder with real Wails v2 startup wiring using the existing `NewDesktopRuntime`, `NewBoundApp`, Wails asset server, and embedded `client/desktop/frontend/dist` assets.
  - Added an AC-1/AC-2 acceptance preflight that treats an installed Wails CLI older than the project Wails module as an external prerequisite skip before launching `wails`; this prevents the installed `wails v2.7.1` CLI from mutating `client/go.mod` back to `v2.7.1`.
  - AC-1 and AC-2 now run against a valid Wails project/module boundary and report a legitimate prerequisite skip in this environment because `/Users/danielwood/go/bin/wails` is `v2.7.1` while the project module is `v2.13.0`.
  - Verification:
    - `go get github.com/wailsapp/wails/v2@latest` in `client`: passing; downloaded `github.com/wailsapp/wails/v2 v2.13.0` and transitive modules.
    - `go mod tidy` in `client`: passing; downloaded Wails test/module metadata as needed.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test -v ./client/tests/acceptance -run 'TestWailsShellAC[12]'`: passing with AC-1 and AC-2 skipped for `installed Wails CLI 2.7.1 is older than project Wails module 2.13.0; update Wails CLI before real wails dev/build verification`.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
    - `cd client/desktop && wails build`: not run after the preflight identified the installed Wails CLI as incompatible; earlier direct execution attempted to downgrade `client/go.mod` and then failed with `panic: unsupported version: 2` from the Wails CLI's `golang.org/x/tools` importer.
- Phase 5 correction - Wails binding runtime verification: COMPLETE
  - Changed Wails-exposed `BoundApp` methods to stop exposing `context.Context` to JavaScript. `Startup`, `CheckConnection`, `StartBackgroundSync`, `StopBackgroundSync`, `CheckAccess`, `OpenFullDiskAccessSettings`, `CopyDiagnostics`, `Disconnect`, and `ManualSync` now take no public arguments; `SaveAPIURL(rawURL string)` and `PairDevice(code string)` take only real user input.
  - Preserved presenter delegation, recoverable state projection, Manual Sync placeholder behavior, and binding/frontend redaction by continuing to pass `context.Background()` through the internal presenter helpers.
  - Updated binding tests and the scenario runner to call the corrected public Wails API, and added a reflection regression test that fails if public Wails methods expose `context.Context` arguments again.
  - Regenerated Wails bindings with `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build`; generated `BoundApp.js`/`BoundApp.d.ts` now call no-argument methods except `SaveAPIURL(arg1)` and `PairDevice(arg1)`.
  - Retained Wails/go tooling module tidy output from the matching CLI run, including the client module directive update to `go 1.25.0` and removal of stale `v2.7.1`/`testify v1.10.0` sums.
  - Moved the Vite dev server from port `34115` to `34116` so plain `wails dev` can use Wails' default dev server port while proxying to the external frontend server.
  - AC-1 and AC-2 are now verified by matching Wails CLI manual evidence: `wails build` produced `client/desktop/build/bin/Local Sync Utility.app/...`, and bounded `wails dev` generated bindings, compiled, packaged, served assets, and ran without the previous binding argument errors.
  - The acceptance harness still skips AC-1 and AC-2 when using the installed global `wails v2.7.1`; matching CLI evidence is recorded separately from that global-CLI prerequisite skip.
  - Verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/wailsshell`: passing.
    - `npm run test` in `client/desktop/frontend`: passing.
    - `npm run build` in `client/desktop/frontend`: passing.
    - `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build` in `client/desktop`: passing; produced the macOS app bundle.
    - Bounded `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev` in `client/desktop`: generated bindings, compiled, packaged, served assets from `http://localhost:34116`, used Wails dev server `http://localhost:34115`, and showed no `received 0 arguments ... expected 1` binding errors before clean Ctrl-C shutdown.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`: passing.
    - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test -v ./client/tests/acceptance -run 'TestWailsShellAC[12]'`: passing with AC-1 and AC-2 skipped by the installed global Wails CLI prerequisite gate.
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
- type: unverified
  phase: Phase 5 correction
  what: AC-1 and AC-2 real Wails CLI verification remained unverified because Wails exited with `Unable to find Wails in go.mod`.
  why: `client/go.mod` did not yet include the Wails module dependency.
  check: Resolved by Phase 5 correction - Wails module and real build verification; `client/go.mod` now includes `github.com/wailsapp/wails/v2 v2.13.0` and AC-1/AC-2 advance to the installed-CLI prerequisite gate.

### Remaining
- type: unverified
  phase: Phase 5 correction
  what: AC-1 and AC-2 acceptance harness execution still skips when it uses the installed global Wails CLI.
  why: `/Users/danielwood/go/bin/wails` reports `v2.7.1`, older than project module `github.com/wailsapp/wails/v2 v2.13.0`; matching CLI manual verification with `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0` now passes separately.
  check: Install/update the global Wails CLI or teach the acceptance harness to invoke the matching module CLI when automated AC-1/AC-2 execution is required.
- type: interface-fix
  phase: Phase 5 correction - Wails binding runtime verification
  what: Public Wails-bound `BoundApp` methods no longer take `context.Context`; only `SaveAPIURL` and `PairDevice` take string input.
  why: Wails v2 JavaScript bindings pass only explicit user arguments, and runtime generation showed zero-argument calls for startup/access/manual sync methods.
  check: Review `TestBoundAppWailsPublicMethodsDoNotExposeContextArguments` and generated `client/desktop/frontend/wailsjs/go/wailsshell/BoundApp.d.ts`.
- type: interpretation
  phase: Phase 5 correction - Wails binding runtime verification
  what: `InspectDesktopFrontend` skips generated `wailsjs/runtime` files while still inspecting app source and generated `wailsjs/go` app bindings.
  why: The third-party Wails runtime includes API names such as `LogInfo`, which falsely match the scaffold's forbidden `login` term but are not CRM/auth UI surface.
  check: Confirm future frontend app code remains under `src` or generated app bindings under `wailsjs/go` so the source inspection still covers product UI references.
- type: interpretation
  phase: Phase 5 correction - Wails binding runtime verification
  what: Vite dev server moved from port `34115` to `34116`, and `wails.json` points `frontend:dev:serverUrl` to `http://localhost:34116`.
  why: Plain `wails dev` uses Wails' dev server on `34115`; sharing that port with Vite caused a bind error even after bindings compiled.
  check: Keep the ports distinct if the Wails dev server default changes.

## Hard ejects

## Stage 6 integration verification
- Date: 2026-07-06
- Full Wails acceptance suite:
  - `GOCACHE=/private/tmp/brian-crm-go-build WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test -v ./client/tests/acceptance -run WailsShell`: passing.
  - AC-3 through AC-9 passed through the final scenario runner.
  - AC-1 and AC-2 skipped in the automated acceptance harness only because the installed global Wails CLI is `v2.7.1`, older than project module `v2.13.0`.
- Full client suite:
  - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
- Server regression suite:
  - `GOCACHE=/private/tmp/brian-crm-go-build go test ./server/...`: passing.
- Frontend verification:
  - `npm run test` in `client/desktop/frontend`: passing.
  - `npm run build` in `client/desktop/frontend`: passing.
- Matching Wails CLI verification:
  - `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build` in `client/desktop`: passing; produced `client/desktop/build/bin/Local Sync Utility.app/Contents/MacOS/Local Sync Utility`.
  - Bounded `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev` in `client/desktop`: generated bindings, installed dependencies, compiled frontend, compiled application, packaged, self-signed, served assets from `http://localhost:34116`, used Wails dev server `http://localhost:34115`, and exited cleanly after Ctrl-C. No binding argument errors were observed.
- Exploratory checks:
  - Verified the real Wails dev probe after correcting public bound-method signatures so JavaScript no longer calls context-taking Go methods.
  - Verified frontend build after dependency installation and strict TypeScript fixes.
  - Verified source inspection still excludes CRM/auth UI terms while ignoring third-party generated Wails runtime false positives.
- Handoff overview:
  - `docs/wails-shell-scaffold/handoff-overview.md`
