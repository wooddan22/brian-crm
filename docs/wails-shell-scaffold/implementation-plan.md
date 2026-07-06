# Phase Plan: Wails Shell Scaffold

## Phase ordering rationale
The plan starts with the native Wails project root because every later slice depends on `client/desktop` being a real Wails command root with a deterministic app construction path. Presenter bindings come next so the desktop shell exposes existing `appui.Presenter` and access presenter behavior before any React code depends on it. The separate desktop frontend follows as a thin UI over those bindings, keeping CRM/web-auth surfaces out by construction. Recoverable failure and redaction behavior is isolated after the main startup/action path exists so failure modes can be tested through the same shell contract. The final phase wires the pending acceptance harness to the real scaffold and runs the environment-dependent `wails dev` and `wails build` checks after the project, bindings, frontend, and error surfaces are stable.

## Phase 1: Wails Project Root And Native Bootstrap
- **Seam / boundary:** `client/desktop` Wails app root and Go native startup boundary over existing client app construction.
- **Owns (interfaces/components):** `client/desktop/wails.json`, `client/desktop/main.go`, app metadata placeholders, Wails asset/server configuration, production/dev frontend directory wiring, native app constructor/factory, and startup dependency creation for app settings, SQLite app-state, Keychain token store, access checks, and `appui.Presenter`.
- **Phase-scoped tests (written in Stage 5):** Go tests or compile checks proving the desktop app factory can build a presenter with real local boundaries and temporary app-state paths; config/SQLite/Keychain construction failures return recoverable presenter state instead of panicking; Wails project files point at `client/desktop/frontend` and do not reference the top-level CRM frontend.
- **Acceptance criteria satisfied:** AC-1 (partial - command root exists; visible utility UI completes in Phase 3 and harness runs in Phase 5), AC-2 (partial - build metadata exists; complete app bundle verification in Phase 5), AC-3 (partial - startup factory returns recoverable state; visible UI completes in Phase 3), AC-8 (partial - local construction failures become recoverable state; full UI/error surfacing completes in Phase 4).
- **Context-fit note:** Working set is limited to Wails project files, existing `appui`, `appshell`, `appsettings`, `appstate`, `auth`, and `sourceaccess` contracts. It avoids React component implementation and acceptance harness plumbing, so it fits comfortably inside the early context band.
- **Leaves system green:** Yes - `go test ./client/internal/...` and targeted desktop package compile checks pass; Wails acceptance tests remain pending/skipped.

## Phase 2: Presenter Binding Facade
- **Seam / boundary:** Wails-bound Go object over `appui.Presenter` and access presenter methods.
- **Owns (interfaces/components):** Bound desktop app struct, context-aware methods for render/startup, save API URL, pair device, check connection, start background sync, stop background sync, check access, open Full Disk Access settings, copy diagnostics, disconnect, and a manual sync placeholder method/result that does not call sync coordinator, scanners, extractors, uploaders, or schedulers.
- **Phase-scoped tests (written in Stage 5):** Binding tests with fake presenters/app facades proving each supported action delegates to `appui.Presenter` or `appui.AccessPresenter`; manual sync returns a placeholder result with zero sync side effects; nil or failing presenters return recoverable shell/access view models; binding method results do not expose submitted pairing codes or raw device tokens.
- **Acceptance criteria satisfied:** AC-4 (full), AC-5 (partial - non-executing binding complete; visible control completes in Phase 3), AC-9 (partial - binding redaction complete; frontend/error surfaces complete in Phase 4).
- **Context-fit note:** Working set is the small binding object, existing presenter interfaces, and fakes. It does not require Wails CLI execution, frontend source inspection, or local storage implementation changes.
- **Leaves system green:** Yes - binding/unit tests pass with Phase 1 compile checks; acceptance tests for delegation and manual sync can be enabled against fakes while environment checks remain pending/skipped.

## Phase 3: Separate Compact Desktop Frontend
- **Seam / boundary:** `client/desktop/frontend` React/TypeScript UI over generated Wails bindings, separate from the top-level CRM web frontend.
- **Owns (interfaces/components):** Desktop `package.json`, Vite/TypeScript setup, first-screen utility layout, Cloud API URL field, pairing code field, connection status, access status/check controls, Manual Sync placeholder control, background start/stop controls, diagnostics display/copy control, disconnect control, Wails binding calls, and source-scope guard against CRM dashboard, deals, customers, Cognito, or web-auth imports/text.
- **Phase-scoped tests (written in Stage 5):** Frontend component tests or source-level checks for required labels/controls; Manual Sync visible as a disabled or placeholder action with no sync call path; no forbidden imports or rendered CRM/auth terms; compact first-view layout signal; generated binding call shape for each supported utility action.
- **Acceptance criteria satisfied:** AC-1 (partial - app can render the required utility UI; real `wails dev` verification completes in Phase 5), AC-3 (full), AC-5 (full), AC-6 (full), AC-7 (full), AC-9 (partial - pairing input masking and ordinary state surfaces complete; failure diagnostics complete in Phase 4).
- **Context-fit note:** Working set is isolated to the desktop frontend and generated binding types. Existing presenter and binding behavior is stable from earlier phases, so this phase does not need to reopen app storage, Keychain, source-access, or sync orchestration logic.
- **Leaves system green:** Yes - frontend test/build command for `client/desktop/frontend` passes, Go tests from Phases 1 and 2 remain green, and source-inspection scope guards pass.

## Phase 4: Recoverable Startup Failures And Secret-Safe Diagnostics
- **Seam / boundary:** Shell-visible error projection across native bootstrap, bindings, presenter output, access diagnostics, and frontend rendering.
- **Owns (interfaces/components):** Deterministic startup failure injection for config read, SQLite open/read, Keychain read, and access check failures; visible recoverable status/error text; usable controls after partial startup failure; diagnostics copy redaction; frontend filtering/masking of pairing codes and token-like values; action error normalization for binding calls.
- **Phase-scoped tests (written in Stage 5):** Parameterized startup failure tests through the desktop shell facade; frontend rendering tests showing recoverable status and usable controls; diagnostics tests for pairing code, bearer token, raw device token, and Keychain token redaction; assertions that no raw secret appears in rendered text, errors, diagnostics, logs, or copied content.
- **Acceptance criteria satisfied:** AC-3 (reinforced), AC-8 (full), AC-9 (full).
- **Context-fit note:** Working set is the failure/redaction path across already-created bootstrap, binding, and frontend contracts. The scope deliberately excludes Wails CLI/build mechanics and ordinary happy-path UI work.
- **Leaves system green:** Yes - failure/redaction tests pass with all previously enabled phase tests; no acceptance tests are weakened or renamed.

## Phase 5: Acceptance Harness And Wails Environment Verification
- **Seam / boundary:** `client/tests/acceptance/wails_shell_scaffold_acceptance_test.go` scenario runner over the real desktop project, CLI commands, source inspection, and observable shell outcomes.
- **Owns (interfaces/components):** Implementation of `runWailsShellScenario`, deterministic shell outcome collection, desktop source inspection, presenter delegation observation seam, manual sync side-effect counters, failure-mode scenario injection, secret-surface aggregation, `wails dev` startup/window observation strategy, `wails build` app bundle check, and documented skips/errors for missing macOS/Wails prerequisites.
- **Phase-scoped tests (written in Stage 5):** Acceptance harness tests for each `wailsShellAction`; `WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`; local `go test ./client/...`; `cd client/desktop && wails build`; and, on macOS with Wails installed, a bounded `wails dev` probe that confirms first render without requiring a human-owned window.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (full), final integration confirmation for AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, and AC-9.
- **Context-fit note:** Working set is the acceptance harness plus the public shell contracts from earlier phases. Implementation logic is already behind stable seams, so this phase focuses on observation, environment handling, and final integration evidence.
- **Leaves system green:** Yes - `go test ./client/...`, `WAILS_SHELL_SCAFFOLD_ACCEPTANCE=1 go test ./client/tests/acceptance -run WailsShell`, frontend build/tests, `wails build`, and the bounded `wails dev` probe pass in an environment with Wails and macOS build tooling.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 1 (partial), Phase 3 (partial), Phase 5 | Phase 5 |
| AC-2 | Phase 1 (partial), Phase 5 | Phase 5 |
| AC-3 | Phase 1 (partial), Phase 3, Phase 4 (reinforced) | Phase 3 |
| AC-4 | Phase 2 | Phase 2 |
| AC-5 | Phase 2 (partial), Phase 3 | Phase 3 |
| AC-6 | Phase 3 | Phase 3 |
| AC-7 | Phase 3 | Phase 3 |
| AC-8 | Phase 1 (partial), Phase 4 | Phase 4 |
| AC-9 | Phase 2 (partial), Phase 3 (partial), Phase 4 | Phase 4 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
