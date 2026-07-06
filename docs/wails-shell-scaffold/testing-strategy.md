# Acceptance Suite: Wails Shell Scaffold

## Artifact Metadata
- Feature Directory: `docs/wails-shell-scaffold/`
- Source Requirements: `docs/wails-shell-scaffold/requirements.md`
- Output File: `docs/wails-shell-scaffold/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/wails_shell_scaffold_acceptance_test.go`

## Source
- Requirements Document: `docs/wails-shell-scaffold/requirements.md`
- Codebase Context: The client already has local app settings, SQLite app-state, Keychain token boundaries, app shell behavior, access status, diagnostics, and `appui.Presenter`. This feature adds a separate Wails app root at `client/desktop`, a separate React frontend under `client/desktop/frontend`, and Wails bindings that expose the existing utility presenter surface without importing the web CRM frontend.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Shell/build checks: `client/desktop` is the command root for future `wails dev` and `wails build` acceptance execution.
- Desktop UI behavior: acceptance harness exposes rendered labels, controls, status text, diagnostics text, recoverable errors, and action results as observable Wails shell outcomes.
- Presenter delegation: Wails-bound utility actions are asserted through an acceptance-visible delegation/event seam rather than reaching into React component internals.
- Source inspection: desktop frontend source is walked to ensure it stays separate from the existing web CRM frontend and forbidden CRM/Cognito surfaces.
- External dependencies: Wails CLI and macOS build tooling are prerequisites for AC-1 and AC-2. Cloud API, Cognito, CRM dashboard routes, real sync scans, message extraction, upload, and scheduling are not invoked by this scaffold suite.

## Testing Strategy Summary
The suite treats the Wails scaffold as a black-box desktop shell around existing local sync utility behavior. Tests assert that the Wails project opens and builds, startup without an API URL renders a recoverable utility state, supported bound actions delegate to `appui.Presenter` or access presenter methods, Manual Sync remains a non-executing placeholder, the desktop frontend is separate from the web CRM frontend, the first screen stays compact and utility-focused, local startup failures remain recoverable, and secrets are redacted from UI, diagnostics, and errors. Every test is pending by default through `WAILS_SHELL_SCAFFOLD_ACCEPTANCE`; code scaffolding should wire the placeholder scenario runner to the real Wails shell facade without renaming AC-tagged tests.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Wails Dev Opens | `TestWailsShellAC1WailsDevOpens` | behavior + environment |
| AC-2 | Wails Build Produces macOS App | `TestWailsShellAC2WailsBuildProducesMacOSApp` | build + environment |
| AC-3 | Startup Without API URL | `TestWailsShellAC3StartupWithoutAPIURLRendersRecoverableUtilityState` | startup + negative |
| AC-4 | Presenter Delegation | `TestWailsShellAC4PresenterDelegation` | behavior + parameterized |
| AC-5 | Manual Sync Placeholder | `TestWailsShellAC5ManualSyncPlaceholderDoesNotRunSyncWork` | negative + scaffold behavior |
| AC-6 | Separate Desktop Frontend | `TestWailsShellAC6SeparateDesktopFrontend` | source inspection + scope guard |
| AC-7 | Compact Utility Scope | `TestWailsShellAC7CompactUtilityScope` | non-functional + UI scope |
| AC-8 | Recoverable Local Failures | `TestWailsShellAC8RecoverableLocalFailures` | non-functional + failure recovery |
| AC-9 | No Secret Exposure | `TestWailsShellAC9NoSecretExposure` | non-functional + security |

## Coverage Notes
- ACs with parameterized tests: AC-4 supported utility actions, AC-8 startup failure modes, AC-9 sensitive value variants.
- Cross-component ACs: AC-1, AC-2, AC-3, AC-4, AC-7, AC-8, AC-9.
- Security/privacy-sensitive ACs: AC-6, AC-9.
- Environment-dependent ACs: AC-1 and AC-2 require macOS, Wails CLI, and native build tooling.
- Gaps or risks: exact app display name, bundle identifier, icon, and visual styling remain deferred in the requirements. The future harness needs a deterministic way to observe Wails startup and first-render state without depending on a human-owned desktop window.

## Representative Pending Tests
```go
func TestWailsShellAC3StartupWithoutAPIURLRendersRecoverableUtilityState(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	outcome := mustRunWailsShellScenario(t, wailsShellScenario{
		Action:             wailsShellActionStartup,
		NoAPIURLConfigured: true,
	})

	if outcome.Crashed || outcome.BlankWindow {
		t.Fatalf("startup crashed=%v blank=%v, want recoverable UI", outcome.Crashed, outcome.BlankWindow)
	}
	assertWailsShellContainsAll(t, outcome.RenderedControls, []string{
		"Cloud API URL",
		"Pairing code",
		"Check Connection",
		"Manual Sync",
		"Start Background Sync",
		"Stop Background Sync",
		"Disconnect",
	})
}
```

```go
func TestWailsShellAC5ManualSyncPlaceholderDoesNotRunSyncWork(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	outcome := mustRunWailsShellScenario(t, wailsShellScenario{Action: wailsShellActionManualSync})

	if !outcome.ManualSyncVisible || !outcome.ManualSyncPlaceholder {
		t.Fatalf("manual sync visible=%v placeholder=%v, want visible non-executing scaffold control", outcome.ManualSyncVisible, outcome.ManualSyncPlaceholder)
	}
	if outcome.ScanWork != 0 || outcome.ExtractWork != 0 || outcome.UploadWork != 0 || outcome.ScheduledSyncWork != 0 {
		t.Fatalf("manual sync side effects scan=%d extract=%d upload=%d schedule=%d, want none", outcome.ScanWork, outcome.ExtractWork, outcome.UploadWork, outcome.ScheduledSyncWork)
	}
}
```

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
