package wailsshell

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
)

var (
	scenarioGOOS                          = func() string { return runtime.GOOS }
	scenarioLookPath                      = exec.LookPath
	scenarioFrontendDependenciesAvailable = frontendDependenciesAvailable
	scenarioRunWailsBuild                 = runWailsBuild
	scenarioRunWailsDevProbe              = runWailsDevProbe
)

// RunScenario exercises the Wails shell through the same public seams used by
// acceptance tests: native command root, bindings, frontend inspection, and
// observable shell outcomes.
func RunScenario(scenario Scenario) (Outcome, error) {
	ctx := context.Background()
	desktopRoot, err := resolveDesktopRoot(scenario.DesktopRoot)
	if err != nil {
		return Outcome{}, err
	}

	frontend, err := InspectDesktopFrontend(filepath.Join(desktopRoot, "frontend"))
	if err != nil {
		return Outcome{}, err
	}

	outcome, err := runInProcessScenario(ctx, scenario, desktopRoot, frontend)
	if err != nil {
		return Outcome{}, err
	}

	switch scenario.Action {
	case ActionDev:
		return runDevScenario(desktopRoot, outcome)
	case ActionBuild:
		return runBuildScenario(desktopRoot, outcome)
	case ActionStartup, ActionUtilityAction, ActionManualSync, ActionRenderFirstView, ActionFailureStartup, ActionDiagnostics:
		return outcome, nil
	default:
		return Outcome{}, fmt.Errorf("unknown Wails shell action %q", scenario.Action)
	}
}

func runInProcessScenario(ctx context.Context, scenario Scenario, desktopRoot string, frontend FrontendInspection) (Outcome, error) {
	recorder := &scenarioDelegationRecorder{}
	app, err := boundAppForScenario(ctx, scenario, recorder)
	if err != nil {
		return Outcome{}, err
	}

	outcome := Outcome{
		RenderedControls:     append([]string(nil), frontend.RequiredControls...),
		RenderedTexts:        append([]string(nil), frontend.RequiredControls...),
		CompactUtilityLayout: frontend.CompactUtilityScope,
		CRMExperienceShown:   len(frontend.ForbiddenReferences) > 0,
	}
	outcome.NavigationTargets = forbiddenReferenceValues(frontend.ForbiddenReferences)

	switch scenario.Action {
	case ActionUtilityAction:
		if err := runUtilityAction(app, scenario.UtilityAction, &outcome); err != nil {
			recordScenarioError(&outcome, err)
		}
	case ActionManualSync:
		result, err := app.ManualSync()
		if err != nil {
			recordScenarioError(&outcome, err)
		}
		applyManualSyncResult(&outcome, result)
	case ActionFailureStartup:
		shell, shellErr := app.Startup()
		applyShellViewModel(&outcome, shell)
		if shellErr != nil {
			recordScenarioError(&outcome, shellErr)
		}
		access, accessErr := app.CheckAccess()
		applyAccessViewModel(&outcome, access)
		if accessErr != nil {
			recordScenarioError(&outcome, accessErr)
		}
		result, err := app.ManualSync()
		if err != nil {
			recordScenarioError(&outcome, err)
		}
		applyManualSyncResult(&outcome, result)
	case ActionDiagnostics:
		if scenario.SubmittedPairingCode != "" {
			shell, err := app.PairDevice(scenario.SubmittedPairingCode)
			applyShellViewModel(&outcome, shell)
			if err != nil {
				recordScenarioError(&outcome, err)
			}
		} else {
			shell, err := app.Startup()
			applyShellViewModel(&outcome, shell)
			if err != nil {
				recordScenarioError(&outcome, err)
			}
		}
		access, accessErr := app.CheckAccess()
		applyAccessViewModel(&outcome, access)
		if accessErr != nil {
			recordScenarioError(&outcome, accessErr)
		}
		diagnostics, diagErr := app.CopyDiagnostics()
		if diagnostics != "" {
			appendDiagnostic(&outcome, diagnostics)
		}
		if diagErr != nil {
			recordScenarioError(&outcome, diagErr)
		}
	default:
		shell, shellErr := app.Startup()
		applyShellViewModel(&outcome, shell)
		if shellErr != nil {
			recordScenarioError(&outcome, shellErr)
		}
		access, accessErr := app.CheckAccess()
		applyAccessViewModel(&outcome, access)
		if accessErr != nil {
			recordScenarioError(&outcome, accessErr)
		}
		result, err := app.ManualSync()
		if err != nil {
			recordScenarioError(&outcome, err)
		}
		applyManualSyncResult(&outcome, result)
	}

	outcome.PresenterDelegations = append([]string(nil), recorder.presenterDelegations...)
	outcome.DirectUtilityActions = append([]string(nil), recorder.directUtilityActions...)
	outcome.ControlsRemainUsable = controlsRemainUsable(outcome.RenderedControls)
	outcome.BlankWindow = len(outcome.RenderedControls) == 0 && len(outcome.RenderedTexts) == 0
	outcome.Crashed = false
	outcome.CRMExperienceShown = outcome.CRMExperienceShown || containsForbiddenSurface(outcome.RenderedTexts, outcome.NavigationTargets)
	outcome.CompactUtilityLayout = outcome.CompactUtilityLayout && !outcome.CRMExperienceShown

	return outcome, nil
}

func boundAppForScenario(ctx context.Context, scenario Scenario, recorder *scenarioDelegationRecorder) (*BoundApp, error) {
	if scenario.Action == ActionDiagnostics && len(scenario.SensitiveValues) > 0 {
		presenter := scenarioSensitivePresenter{
			sensitive:      append([]string(nil), scenario.SensitiveValues...),
			pairingCode:    scenario.SubmittedPairingCode,
			deviceToken:    scenario.DeviceToken,
			diagnosticText: strings.Join(scenario.SensitiveValues, " "),
		}
		return NewBoundApp(BindingOptions{
			ShellPresenter:  presenter,
			AccessPresenter: presenter,
			Observer:        recorder,
		})
	}

	runtime, err := NewDesktopRuntime(ctx, BootstrapOptions{
		ConfigDir:            filepath.Join(os.TempDir(), "brian-crm-wails-scenario-config", uniqueScenarioName()),
		StatePath:            filepath.Join(os.TempDir(), "brian-crm-wails-scenario-state", uniqueScenarioName(), "app-state.sqlite"),
		UseKeychain:          false,
		ForcedStartupFailure: scenario.ForcedStartupError,
	})
	if err != nil {
		return nil, err
	}
	return NewBoundApp(BindingOptions{
		ShellPresenter:  runtime.Presenter,
		AccessPresenter: runtime.Presenter,
		Observer:        recorder,
	})
}

func runUtilityAction(app *BoundApp, action string, outcome *Outcome) error {
	switch action {
	case "save_api_url":
		shell, err := app.SaveAPIURL("https://api.example.test")
		applyShellViewModel(outcome, shell)
		return err
	case "pair_device":
		shell, err := app.PairDevice("PAIR-ACCEPTANCE")
		applyShellViewModel(outcome, shell)
		return err
	case "check_connection":
		shell, err := app.CheckConnection()
		applyShellViewModel(outcome, shell)
		return err
	case "start_background_sync":
		shell, err := app.StartBackgroundSync()
		applyShellViewModel(outcome, shell)
		return err
	case "stop_background_sync":
		shell, err := app.StopBackgroundSync()
		applyShellViewModel(outcome, shell)
		return err
	case "check_access":
		access, err := app.CheckAccess()
		applyAccessViewModel(outcome, access)
		return err
	case "open_full_disk_access_settings":
		access, err := app.OpenFullDiskAccessSettings()
		applyAccessViewModel(outcome, access)
		return err
	case "copy_diagnostics":
		diagnostics, err := app.CopyDiagnostics()
		appendDiagnostic(outcome, diagnostics)
		return err
	case "disconnect":
		shell, err := app.Disconnect()
		applyShellViewModel(outcome, shell)
		return err
	default:
		return fmt.Errorf("unknown utility action %q", action)
	}
}

func runDevScenario(desktopRoot string, outcome Outcome) (Outcome, error) {
	if reason := missingWailsPrerequisite(desktopRoot); reason != "" {
		outcome.PrerequisiteSkipped = true
		outcome.PrerequisiteReason = reason
		return outcome, nil
	}
	outcome.CommandStarted = true
	if err := scenarioRunWailsDevProbe(desktopRoot); err != nil {
		outcome.CommandExitedCleanly = false
		return outcome, err
	}
	outcome.AppWindowOpened = true
	return outcome, nil
}

func runBuildScenario(desktopRoot string, outcome Outcome) (Outcome, error) {
	if reason := missingWailsPrerequisite(desktopRoot); reason != "" {
		outcome.PrerequisiteSkipped = true
		outcome.PrerequisiteReason = reason
		return outcome, nil
	}
	outcome.CommandStarted = true
	appBundle, err := scenarioRunWailsBuild(desktopRoot)
	if err != nil {
		outcome.CommandExitedCleanly = false
		return outcome, err
	}
	if filepath.Ext(appBundle) != ".app" {
		return outcome, fmt.Errorf("wails build completed but produced no macOS .app bundle")
	}
	outcome.CommandExitedCleanly = true
	outcome.MacOSAppBundlePath = appBundle
	return outcome, nil
}

func missingWailsPrerequisite(desktopRoot string) string {
	if scenarioGOOS() != "darwin" {
		return "macOS is required for Wails desktop app verification"
	}
	if _, err := scenarioLookPath("wails"); err != nil {
		return "Wails CLI is not installed or not on PATH"
	}
	if ok, reason := scenarioFrontendDependenciesAvailable(filepath.Join(desktopRoot, "frontend")); !ok {
		return reason
	}
	return ""
}

func frontendDependenciesAvailable(frontendRoot string) (bool, string) {
	if _, err := os.Stat(filepath.Join(frontendRoot, "node_modules")); err != nil {
		return false, "frontend dependencies are not installed; running Wails would require package installation"
	}
	return true, ""
}

func runWailsBuild(desktopRoot string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "wails", "build")
	cmd.Dir = desktopRoot
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("wails build failed: %w\n%s", err, string(output))
	}
	appBundle, err := findMacOSAppBundle(filepath.Join(desktopRoot, "build"))
	if err != nil {
		return "", err
	}
	return appBundle, nil
}

func runWailsDevProbe(desktopRoot string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "wails", "dev")
	cmd.Dir = desktopRoot
	outputPath := filepath.Join(os.TempDir(), "brian-crm-wails-dev-probe.log")
	output, _ := os.Create(outputPath)
	if output != nil {
		defer output.Close()
		cmd.Stdout = output
		cmd.Stderr = output
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start wails dev: %w", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("wails dev exited during bounded probe: %w", err)
		}
		return errors.New("wails dev exited before the bounded startup probe could observe a running app")
	case <-time.After(8 * time.Second):
		cancel()
		<-done
		return nil
	}
}

func findMacOSAppBundle(root string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && filepath.Ext(path) == ".app" {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("inspect Wails build output: %w", err)
	}
	if found == "" {
		return "", fmt.Errorf("no macOS .app bundle found under %s", root)
	}
	return found, nil
}

func resolveDesktopRoot(value string) (string, error) {
	if strings.TrimSpace(value) != "" {
		if filepath.IsAbs(value) {
			return requireDesktopRoot(value)
		}
		if root, err := requireDesktopRoot(value); err == nil {
			return root, nil
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	candidates := []string{"client/desktop", "desktop"}
	if strings.TrimSpace(value) != "" {
		candidates = append([]string{value}, candidates...)
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		for _, candidate := range candidates {
			root := filepath.Join(dir, candidate)
			if resolved, err := requireDesktopRoot(root); err == nil {
				return resolved, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", fmt.Errorf("could not locate client/desktop Wails project root from %q", cwd)
}

func requireDesktopRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(abs, "wails.json")); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(abs, "frontend", "package.json")); err != nil {
		return "", err
	}
	return abs, nil
}

func applyShellViewModel(outcome *Outcome, shell appui.ShellViewModel) {
	if shell.Title != "" {
		outcome.RenderedTexts = appendUnique(outcome.RenderedTexts, shell.Title)
	}
	for _, field := range shell.Fields {
		outcome.RenderedControls = appendUnique(outcome.RenderedControls, field.Label)
		outcome.RenderedTexts = appendUnique(outcome.RenderedTexts, field.Label, field.Value)
		if strings.Contains(strings.ToLower(field.Label), "connection") || strings.Contains(strings.ToLower(field.Label), "background") {
			outcome.RenderedStatuses = appendUnique(outcome.RenderedStatuses, field.Label, field.Value)
		}
	}
	for _, action := range shell.Actions {
		outcome.RenderedControls = appendUnique(outcome.RenderedControls, action.Label)
		outcome.RenderedTexts = appendUnique(outcome.RenderedTexts, action.Label)
	}
	outcome.RenderedStatuses = appendUnique(outcome.RenderedStatuses,
		"Connection",
		string(shell.Diagnostics.ConnectionState),
		string(shell.Diagnostics.BackgroundPreference),
	)
	appendDiagnostic(outcome, strings.Join([]string{
		shell.Diagnostics.APIURL,
		shell.Diagnostics.DeviceName,
		shell.Diagnostics.AppVersion,
		string(shell.Diagnostics.ConnectionState),
		string(shell.Diagnostics.LastCheckResult),
		shell.Diagnostics.LastSanitizedError,
		string(shell.Diagnostics.BackgroundPreference),
	}, "\n"))
	if shell.Diagnostics.ConnectionState == appstate.ConnectionStateRecoverableFailure || shell.Diagnostics.LastSanitizedError != "" {
		outcome.RecoverableStatusShown = true
	}
	if len(shell.ForbiddenViews) > 0 {
		outcome.CRMExperienceShown = true
		outcome.NavigationTargets = appendUnique(outcome.NavigationTargets, shell.ForbiddenViews...)
	}
}

func applyAccessViewModel(outcome *Outcome, access appui.AccessChecklistViewModel) {
	outcome.RenderedTexts = appendUnique(outcome.RenderedTexts, "Access", access.TopLevelStatus)
	outcome.RenderedControls = appendUnique(outcome.RenderedControls, "Check Access", "Open Full Disk Access Settings")
	outcome.RenderedStatuses = appendUnique(outcome.RenderedStatuses, "Access", access.TopLevelStatus)
	for _, source := range access.Sources {
		outcome.RenderedTexts = appendUnique(outcome.RenderedTexts, string(source.Source), string(source.State), source.AccessibilityLabel)
		outcome.RenderedControls = appendUnique(outcome.RenderedControls, source.Actions...)
	}
	appendDiagnostic(outcome, access.Diagnostics)
	if access.RecoverableError || access.Diagnostics != "" {
		outcome.RecoverableStatusShown = outcome.RecoverableStatusShown || access.RecoverableError
	}
}

func applyManualSyncResult(outcome *Outcome, result ManualSyncResult) {
	outcome.ManualSyncVisible = true
	outcome.ManualSyncPlaceholder = false
	outcome.ManualSyncStatus = string(result.Status)
	outcome.ManualSyncOutcome = string(result.Outcome)
	outcome.ManualSyncRejected = result.Rejected
	outcome.ManualSyncRequiresAction = result.RequiresAction
	outcome.ManualSyncProgressStatus = result.Progress.Status
	outcome.ManualSyncProgressAttempted = result.Progress.AttemptedCount
	outcome.ManualSyncLatestError = result.Progress.LatestError
	if result.RunStarted {
		outcome.CommandStarted = true
	}
	outcome.RenderedControls = appendUnique(outcome.RenderedControls, "Manual Sync")
	outcome.RenderedTexts = appendUnique(outcome.RenderedTexts,
		"Manual Sync",
		result.VisibleStatus,
		result.Progress.Status,
		result.Progress.LatestError,
		string(result.History.Outcome),
		result.History.Watermark,
	)
	outcome.RenderedStatuses = appendUnique(outcome.RenderedStatuses,
		"Manual Sync",
		result.VisibleStatus,
		result.Progress.Status,
	)
	appendDiagnostic(outcome, append(result.SanitizedDiagnostics, result.Progress.LatestError)...)
}

func recordScenarioError(outcome *Outcome, err error) {
	if err == nil {
		return
	}
	message := err.Error()
	outcome.RenderedErrors = appendUnique(outcome.RenderedErrors, message)
	appendDiagnostic(outcome, message)
	outcome.RecoverableStatusShown = true
}

func appendDiagnostic(outcome *Outcome, values ...string) {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if outcome.RenderedDiagnostics == "" {
			outcome.RenderedDiagnostics = value
		} else if !strings.Contains(outcome.RenderedDiagnostics, value) {
			outcome.RenderedDiagnostics += "\n" + value
		}
	}
}

func appendUnique(values []string, additions ...string) []string {
	for _, value := range additions {
		value = strings.TrimSpace(value)
		if value == "" || slices.Contains(values, value) {
			continue
		}
		values = append(values, value)
	}
	return values
}

func controlsRemainUsable(controls []string) bool {
	surface := strings.ToLower(strings.Join(controls, "\n"))
	for _, required := range []string{"cloud api url", "pairing code", "check connection", "disconnect"} {
		if !strings.Contains(surface, required) {
			return false
		}
	}
	return true
}

func containsForbiddenSurface(surfaces ...[]string) bool {
	for _, surface := range surfaces {
		lower := strings.ToLower(strings.Join(surface, "\n"))
		for _, forbidden := range []string{"dashboard", "deals", "customers", "cognito", "login"} {
			if strings.Contains(lower, forbidden) {
				return true
			}
		}
	}
	return false
}

func forbiddenReferenceValues(refs []ForbiddenReference) []string {
	values := make([]string, 0, len(refs))
	for _, ref := range refs {
		values = append(values, ref.Value)
	}
	return values
}

func uniqueScenarioName() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

type scenarioDelegationRecorder struct {
	presenterDelegations []string
	directUtilityActions []string
}

func (r *scenarioDelegationRecorder) RecordPresenterDelegation(_ string, target string) {
	r.presenterDelegations = append(r.presenterDelegations, target)
}

func (r *scenarioDelegationRecorder) RecordDirectUtilityAction(action string) {
	r.directUtilityActions = append(r.directUtilityActions, action)
}

type scenarioSensitivePresenter struct {
	sensitive      []string
	pairingCode    string
	deviceToken    string
	diagnosticText string
}

func (p scenarioSensitivePresenter) Render(context.Context) (appui.ShellViewModel, error) {
	return p.shell("startup"), nil
}

func (p scenarioSensitivePresenter) SaveAPIURL(context.Context, string) (appui.ShellViewModel, error) {
	return p.shell("save"), nil
}

func (p scenarioSensitivePresenter) PairDevice(context.Context, string) (appui.ShellViewModel, error) {
	return p.shell("pair " + p.pairingCode), nil
}

func (p scenarioSensitivePresenter) CheckConnection(context.Context) (appui.ShellViewModel, error) {
	return p.shell("check"), nil
}

func (p scenarioSensitivePresenter) StartBackgroundSync(context.Context) (appui.ShellViewModel, error) {
	return p.shell("start"), nil
}

func (p scenarioSensitivePresenter) StopBackgroundSync(context.Context) (appui.ShellViewModel, error) {
	return p.shell("stop"), nil
}

func (p scenarioSensitivePresenter) ManualSync(context.Context) (manualsync.Result, error) {
	return manualsync.Result{Status: manualsync.StatusBlocked, VisibleStatus: "Manual Sync blocked"}, nil
}

func (p scenarioSensitivePresenter) Disconnect(context.Context) (appui.ShellViewModel, error) {
	return p.shell("disconnect"), nil
}

func (p scenarioSensitivePresenter) CheckAccess(context.Context) (appui.AccessChecklistViewModel, error) {
	return appui.AccessChecklistViewModel{
		TopLevelStatus: "Ready",
		Diagnostics:    p.diagnosticText,
		ChecklistShown: true,
		Sources: []appui.AccessSourceRow{
			{Source: sourceaccess.SourceAppleMail, State: sourceaccess.StateReady, AccessibilityLabel: "Apple Mail " + p.deviceToken},
		},
	}, nil
}

func (p scenarioSensitivePresenter) OpenFullDiskAccessSettings(context.Context) (appui.AccessChecklistViewModel, error) {
	return p.CheckAccess(context.Background())
}

func (p scenarioSensitivePresenter) CopyAccessDiagnostics(context.Context) (string, error) {
	return "copy diagnostics " + p.diagnosticText, nil
}

func (p scenarioSensitivePresenter) shell(marker string) appui.ShellViewModel {
	return appui.ShellViewModel{
		Title: "Local Sync Utility",
		Fields: []appui.Field{
			{ID: "api_url", Label: "Cloud API URL", Value: "https://api.example.test", Editable: true},
			{ID: "pairing_code", Label: "Pairing Code", Value: p.pairingCode, Secret: true, Editable: true},
			{ID: "connection_state", Label: "Connection State", Value: string(appstate.ConnectionStateConnected)},
		},
		Actions: []appshell.Action{
			{ID: "save_api_url", Label: "Save API URL"},
			{ID: "pair_device", Label: "Pair Device"},
			{ID: "check_connection", Label: "Check Connection"},
			{ID: "disconnect", Label: "Disconnect"},
		},
		Diagnostics: appshell.Diagnostics{
			DeviceName:           p.deviceToken,
			ConnectionState:      appstate.ConnectionStateConnected,
			LastCheckResult:      appstate.CheckResultSuccess,
			LastSanitizedError:   marker + " " + p.diagnosticText,
			BackgroundPreference: appstate.BackgroundPreferencePaused,
		},
	}
}
