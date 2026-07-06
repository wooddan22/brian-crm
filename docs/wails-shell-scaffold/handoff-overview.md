# Handoff: Wails Shell Scaffold

**Branch:** feature/wails-shell-scaffold   **Date:** 2026-07-06
**Overall status:** Completed with flags to review

## Read this first
- AC-1 and AC-2 are verified with the matching Wails CLI via `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0`, but the installed global `/Users/danielwood/go/bin/wails` is `v2.7.1`; the acceptance harness skips those two checks until the global CLI is updated or the harness is taught to use the module-matched CLI.
- `npm install` reported 2 audit findings for the desktop frontend dependency tree; no forced audit fix was run because that would change dependency versions outside the approved implementation envelope.
- The public Wails binding API was corrected after real runtime verification: JS-exposed methods no longer take `context.Context`; only `SaveAPIURL` and `PairDevice` take string user input.
- `InspectDesktopFrontend` intentionally skips generated `wailsjs/runtime` files to avoid false positives from third-party runtime names while still inspecting app source and generated app bindings.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Wails Dev Opens | Verified with flag | Matching `wails@v2.13.0 dev` compiled, packaged, served assets, and ran without binding errors; global CLI acceptance check skips because installed CLI is v2.7.1. |
| AC-2 | Wails Build Produces macOS App | Verified with flag | Matching `wails@v2.13.0 build` produced `client/desktop/build/bin/Local Sync Utility.app/Contents/MacOS/Local Sync Utility`; global CLI acceptance check skips because installed CLI is v2.7.1. |
| AC-3 | Startup Without API URL | Verified | `TestWailsShellAC3StartupWithoutAPIURLRendersRecoverableUtilityState` passed. |
| AC-4 | Presenter Delegation | Verified | `TestWailsShellAC4PresenterDelegation` passed for all supported utility actions. |
| AC-5 | Manual Sync Placeholder | Verified | `TestWailsShellAC5ManualSyncPlaceholderDoesNotRunSyncWork` passed. |
| AC-6 | Separate Desktop Frontend | Verified | `TestWailsShellAC6SeparateDesktopFrontend` passed; frontend source inspection is implemented. |
| AC-7 | Compact Utility Scope | Verified | `TestWailsShellAC7CompactUtilityScope` passed. |
| AC-8 | Recoverable Local Failures | Verified | `TestWailsShellAC8RecoverableLocalFailures` passed for config, SQLite, Keychain, and access failures. |
| AC-9 | No Secret Exposure | Verified | `TestWailsShellAC9NoSecretExposure`, binding redaction tests, and frontend redaction tests passed. |

## Per-phase log
### Phase 1: Wails Project Root And Native Bootstrap - Complete
- Built: native runtime construction over app settings, SQLite app-state, token store selection, source access, and `appui.Presenter`.
- Tests added: bootstrap construction, recoverable startup failure projection, Wails project metadata checks.
- Suite after phase: client Wails shell/default acceptance packages passing with acceptance flag off.
- ACs closed: none; AC-1, AC-2, AC-3, AC-8 partial.
- Deviations from plan: none.
- Commit: `57b0c95`

### Phase 2: Presenter Binding Facade - Complete
- Built: bound app facade over shell/access presenters, delegation observer, manual sync placeholder, redaction/recovery.
- Tests added: presenter delegation, manual sync non-execution, nil/failing presenter recovery, binding redaction.
- Suite after phase: `go test ./client/...` passing.
- ACs closed: AC-4; AC-5 and AC-9 partial.
- Deviations from plan: none.
- Commit: `2378500`

### Phase 3: Separate Compact Desktop Frontend - Complete
- Built: separate React/TypeScript utility UI, binding wrapper, compact layout, source inspection.
- Tests added: required controls, manual sync placeholder, binding call shape, forbidden reference reporting.
- Suite after phase: `go test ./client/...` passing.
- ACs closed: AC-3, AC-5, AC-6, AC-7; AC-1 and AC-9 partial.
- Deviations from plan: none.
- Commit: `aef3f80`

### Phase 4: Recoverable Startup Failures And Secret-Safe Diagnostics - Complete
- Built: deterministic startup failure injection, recoverable visible state, frontend/binding diagnostics redaction.
- Tests added: recoverable startup failures, Phase 4 secret variants, frontend redaction before rendering/copying.
- Suite after phase: `go test ./client/...` passing.
- ACs closed: AC-8, AC-9; AC-3 reinforced.
- Deviations from plan: none.
- Commit: `d617064`

### Phase 5: Acceptance Harness And Wails Environment Verification - Complete
- Built: acceptance scenario runner, Wails command probes, prerequisite handling, frontend dependency/TypeScript fixes, real Wails startup/build wiring, generated Wails bindings.
- Tests added: scenario runner tests and public Wails method signature regression test.
- Suite after phase: gated Wails acceptance passing; full client and server suites passing.
- ACs closed: AC-1 through AC-9, with AC-1/AC-2 carrying the global CLI version flag above.
- Deviations from plan: added correction commits after real Wails verification exposed missing React types, missing Wails module dependency, and context-taking public bound methods.
- Commits: `c240ebe`, `cc7b48a`, `78ae91a`, `8b10c8f`

## Hard ejects
- None.

## Soft flags
- **Unverified - Phase 5 correction:** global Wails CLI remains `v2.7.1`, older than project Wails module `v2.13.0`; update global CLI or use a module-matched CLI in automated acceptance for AC-1/AC-2.
- **Interface fix - Phase 5 correction:** public Wails-bound methods were changed to remove `context.Context` parameters because generated JS calls pass only explicit user arguments.
- **Interpretation - Phase 5 correction:** generated `wailsjs/runtime` is skipped by frontend source inspection to avoid third-party runtime false positives.
- **Interpretation - Phase 5 correction:** Vite dev port moved to `34116` so Wails dev server can use `34115`.
- **Dependency audit - Phase 5 correction:** npm reported 2 audit findings; no forced audit fix was run.

## Not verified
- Automated AC-1/AC-2 with the global `wails` executable is not verified until the global CLI is updated from `v2.7.1` to match the project Wails module or the harness runs the module-matched CLI.
- No human visual QA of the opened native window was performed beyond the bounded dev probe and source/build checks.

## Full suite result
- Wails acceptance: AC-3 through AC-9 green; AC-1 and AC-2 skipped under global CLI prerequisite gate, manually verified with matching Wails CLI.
- Client suite: `go test ./client/...` passing.
- Server suite: `go test ./server/...` passing.
- Frontend: `npm run test` and `npm run build` passing.
- Determinism note: no flaky tests observed.

## Open questions / follow-ups
- Decide whether to update the global Wails CLI or make the acceptance harness invoke `go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0` for automated AC-1/AC-2 verification.
- Review and decide how to handle the npm audit findings in a dependency-maintenance pass.

## Sign-off
[ ] All ACs verified  [ ] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
