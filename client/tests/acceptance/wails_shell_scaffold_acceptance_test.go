package acceptance

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"salesdeal/client/internal/wailsshell"
)

const pendingWailsShellScaffold = "pending: Wails Shell Scaffold not yet implemented"

var errWailsShellScaffoldNotImplemented = wailsshell.ErrNotImplemented

type wailsShellAction string

const (
	wailsShellActionDev             wailsShellAction = "wails_dev"
	wailsShellActionBuild           wailsShellAction = "wails_build"
	wailsShellActionStartup         wailsShellAction = "startup"
	wailsShellActionUtilityAction   wailsShellAction = "utility_action"
	wailsShellActionManualSync      wailsShellAction = "manual_sync"
	wailsShellActionRenderFirstView wailsShellAction = "render_first_view"
	wailsShellActionFailureStartup  wailsShellAction = "failure_startup"
	wailsShellActionDiagnostics     wailsShellAction = "diagnostics"
)

type wailsShellScenario struct {
	Action               wailsShellAction
	DesktopRoot          string
	NoAPIURLConfigured   bool
	UtilityAction        string
	ForcedStartupError   string
	SensitiveValues      []string
	SubmittedPairingCode string
	DeviceToken          string
}

type wailsShellOutcome struct {
	CommandStarted         bool
	CommandExitedCleanly   bool
	PrerequisiteSkipped    bool
	PrerequisiteReason     string
	AppWindowOpened        bool
	MacOSAppBundlePath     string
	RenderedTexts          []string
	RenderedControls       []string
	RenderedStatuses       []string
	RenderedDiagnostics    string
	RenderedErrors         []string
	PresenterDelegations   []string
	DirectUtilityActions   []string
	ManualSyncVisible      bool
	ManualSyncPlaceholder  bool
	ScanWork               int
	ExtractWork            int
	UploadWork             int
	ScheduledSyncWork      int
	CompactUtilityLayout   bool
	CRMExperienceShown     bool
	NavigationTargets      []string
	Crashed                bool
	BlankWindow            bool
	RecoverableStatusShown bool
	ControlsRemainUsable   bool
}

func TestWailsShellAC1WailsDevOpens(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	outcome := mustRunWailsShellScenario(t, wailsShellScenario{
		Action:      wailsShellActionDev,
		DesktopRoot: "client/desktop",
	})
	skipWailsShellExternalPrerequisite(t, outcome)

	if !outcome.CommandStarted || !outcome.AppWindowOpened {
		t.Fatalf("dev command started=%v window opened=%v, want wails dev to open the desktop app", outcome.CommandStarted, outcome.AppWindowOpened)
	}
	assertWailsShellContainsAll(t, outcome.RenderedTexts, []string{
		"Cloud API URL",
		"Pairing code",
		"Connection",
		"Diagnostics",
	})
	assertWailsShellNoCRMExperience(t, outcome)
}

func TestWailsShellAC2WailsBuildProducesMacOSApp(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	outcome := mustRunWailsShellScenario(t, wailsShellScenario{
		Action:      wailsShellActionBuild,
		DesktopRoot: "client/desktop",
	})
	skipWailsShellExternalPrerequisite(t, outcome)

	if !outcome.CommandStarted || !outcome.CommandExitedCleanly {
		t.Fatalf("build command started=%v clean=%v, want successful wails build", outcome.CommandStarted, outcome.CommandExitedCleanly)
	}
	if outcome.MacOSAppBundlePath == "" || filepath.Ext(outcome.MacOSAppBundlePath) != ".app" {
		t.Fatalf("macOS app bundle path = %q, want .app bundle", outcome.MacOSAppBundlePath)
	}
}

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
	assertWailsShellContainsAll(t, outcome.RenderedStatuses, []string{
		"Connection",
		"Access",
	})
	if outcome.RenderedDiagnostics == "" {
		t.Fatalf("RenderedDiagnostics is empty, want startup diagnostics")
	}
}

func TestWailsShellAC4PresenterDelegation(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	tests := []struct {
		action         string
		wantDelegation string
	}{
		{action: "save_api_url", wantDelegation: "appui.Presenter.SaveAPIURL"},
		{action: "pair_device", wantDelegation: "appui.Presenter.PairDevice"},
		{action: "check_connection", wantDelegation: "appui.Presenter.CheckConnection"},
		{action: "start_background_sync", wantDelegation: "appui.Presenter.StartBackgroundSync"},
		{action: "stop_background_sync", wantDelegation: "appui.Presenter.StopBackgroundSync"},
		{action: "check_access", wantDelegation: "appui.AccessPresenter.CheckAccess"},
		{action: "open_full_disk_access_settings", wantDelegation: "appui.AccessPresenter.OpenFullDiskAccessSettings"},
		{action: "copy_diagnostics", wantDelegation: "appui.Presenter.Diagnostics"},
		{action: "disconnect", wantDelegation: "appui.Presenter.Disconnect"},
	}

	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			outcome := mustRunWailsShellScenario(t, wailsShellScenario{
				Action:        wailsShellActionUtilityAction,
				UtilityAction: tt.action,
			})

			if !slices.Contains(outcome.PresenterDelegations, tt.wantDelegation) {
				t.Fatalf("delegations = %#v, missing %q", outcome.PresenterDelegations, tt.wantDelegation)
			}
			if slices.Contains(outcome.DirectUtilityActions, tt.action) {
				t.Fatalf("action %q was handled directly instead of through presenter delegation", tt.action)
			}
		})
	}
}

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

func TestWailsShellAC6SeparateDesktopFrontend(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	frontendRoot := filepath.Join("..", "..", "desktop", "frontend")
	if _, err := os.Stat(frontendRoot); err != nil {
		t.Fatalf("desktop frontend root %q is not inspectable: %v", frontendRoot, err)
	}

	inspection, err := wailsshell.InspectDesktopFrontend(frontendRoot)
	if err != nil {
		expectWailsShellGoodRed(t, err)
	}
	if len(inspection.ForbiddenReferences) > 0 {
		t.Fatalf("desktop frontend contains forbidden references: %#v", inspection.ForbiddenReferences)
	}
}

func TestWailsShellAC7CompactUtilityScope(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	outcome := mustRunWailsShellScenario(t, wailsShellScenario{Action: wailsShellActionRenderFirstView})

	if !outcome.CompactUtilityLayout {
		t.Fatalf("CompactUtilityLayout = false, want first screen focused on local sync setup and status")
	}
	assertWailsShellContainsAll(t, outcome.RenderedControls, []string{
		"Cloud API URL",
		"Pairing code",
		"Check Connection",
		"Check Access",
		"Manual Sync",
		"Diagnostics",
	})
	assertWailsShellNoCRMExperience(t, outcome)
}

func TestWailsShellAC8RecoverableLocalFailures(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	for _, failure := range []string{
		"config_read_failed",
		"sqlite_open_failed",
		"keychain_read_failed",
		"access_check_failed",
	} {
		t.Run(failure, func(t *testing.T) {
			outcome := mustRunWailsShellScenario(t, wailsShellScenario{
				Action:             wailsShellActionFailureStartup,
				ForcedStartupError: failure,
			})

			if outcome.Crashed || outcome.BlankWindow {
				t.Fatalf("failure %s crashed=%v blank=%v, want recoverable UI", failure, outcome.Crashed, outcome.BlankWindow)
			}
			if !outcome.RecoverableStatusShown || !outcome.ControlsRemainUsable {
				t.Fatalf("failure %s recoverable=%v usable=%v, want status and usable controls", failure, outcome.RecoverableStatusShown, outcome.ControlsRemainUsable)
			}
			if outcome.RenderedDiagnostics == "" && len(outcome.RenderedErrors) == 0 {
				t.Fatalf("failure %s produced no diagnostic or visible error", failure)
			}
		})
	}
}

func TestWailsShellAC9NoSecretExposure(t *testing.T) {
	requireWailsShellScaffoldAcceptance(t)

	sensitive := []string{
		"PAIR-123456",
		"raw-device-token",
		"Bearer raw-device-token",
		"device-token-from-keychain",
	}
	outcome := mustRunWailsShellScenario(t, wailsShellScenario{
		Action:               wailsShellActionDiagnostics,
		SensitiveValues:      sensitive,
		SubmittedPairingCode: "PAIR-123456",
		DeviceToken:          "raw-device-token",
	})

	for _, surface := range append(append([]string{}, outcome.RenderedTexts...), outcome.RenderedErrors...) {
		assertWailsShellDoesNotLeak(t, surface, sensitive)
	}
	assertWailsShellDoesNotLeak(t, outcome.RenderedDiagnostics, sensitive)
}

func requireWailsShellScaffoldAcceptance(t *testing.T) {
	t.Helper()

	if os.Getenv("WAILS_SHELL_SCAFFOLD_ACCEPTANCE") != "1" {
		t.Skip(pendingWailsShellScaffold)
	}
}

func mustRunWailsShellScenario(t *testing.T, scenario wailsShellScenario) wailsShellOutcome {
	t.Helper()

	outcome, err := runWailsShellScenario(scenario)
	if err != nil {
		expectWailsShellGoodRed(t, err)
	}
	return outcome
}

func skipWailsShellExternalPrerequisite(t *testing.T, outcome wailsShellOutcome) {
	t.Helper()
	if outcome.PrerequisiteSkipped {
		t.Skipf("external Wails/macOS prerequisite not verified: %s", outcome.PrerequisiteReason)
	}
}

func runWailsShellScenario(scenario wailsShellScenario) (wailsShellOutcome, error) {
	if reason := wailsShellExternalPrerequisiteReason(scenario); reason != "" {
		return wailsShellOutcome{
			PrerequisiteSkipped: true,
			PrerequisiteReason:  reason,
		}, nil
	}
	outcome, err := wailsshell.RunScenario(wailsShellScenarioToScaffold(scenario))
	return wailsShellOutcomeFromScaffold(outcome), err
}

func wailsShellExternalPrerequisiteReason(scenario wailsShellScenario) string {
	if scenario.Action != wailsShellActionDev && scenario.Action != wailsShellActionBuild {
		return ""
	}
	cliVersion, ok := installedWailsCLIVersion()
	if !ok {
		return ""
	}
	moduleVersion, ok := projectWailsModuleVersion()
	if !ok {
		return ""
	}
	if compareWailsVersions(cliVersion, moduleVersion) < 0 {
		return "installed Wails CLI " + cliVersion + " is older than project Wails module " + moduleVersion + "; update Wails CLI before real wails dev/build verification"
	}
	return ""
}

func installedWailsCLIVersion() (string, bool) {
	if _, err := exec.LookPath("wails"); err != nil {
		return "", false
	}
	output, err := exec.Command("wails", "version").Output()
	if err != nil {
		return "", false
	}
	for _, field := range strings.Fields(string(output)) {
		version := normalizeWailsVersion(field)
		if version != "" {
			return version, true
		}
	}
	return "", false
}

func projectWailsModuleVersion() (string, bool) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		return "", false
	}
	fields := strings.Fields(string(raw))
	for i := 0; i < len(fields)-1; i++ {
		if fields[i] == "github.com/wailsapp/wails/v2" {
			version := normalizeWailsVersion(fields[i+1])
			return version, version != ""
		}
	}
	return "", false
}

func normalizeWailsVersion(value string) string {
	value = strings.Trim(strings.TrimSpace(value), ",;")
	value = strings.TrimPrefix(value, "v")
	if value == "" || value[0] < '0' || value[0] > '9' {
		return ""
	}
	return value
}

func compareWailsVersions(left string, right string) int {
	leftParts := parseWailsVersion(left)
	rightParts := parseWailsVersion(right)
	for i := range leftParts {
		if leftParts[i] < rightParts[i] {
			return -1
		}
		if leftParts[i] > rightParts[i] {
			return 1
		}
	}
	return 0
}

func parseWailsVersion(version string) [3]int {
	var parts [3]int
	fields := strings.Split(version, ".")
	for i := 0; i < len(parts) && i < len(fields); i++ {
		value, err := strconv.Atoi(fields[i])
		if err == nil {
			parts[i] = value
		}
	}
	return parts
}

func wailsShellScenarioToScaffold(scenario wailsShellScenario) wailsshell.Scenario {
	return wailsshell.Scenario{
		Action:               wailsshell.Action(scenario.Action),
		DesktopRoot:          scenario.DesktopRoot,
		NoAPIURLConfigured:   scenario.NoAPIURLConfigured,
		UtilityAction:        scenario.UtilityAction,
		ForcedStartupError:   scenario.ForcedStartupError,
		SensitiveValues:      append([]string(nil), scenario.SensitiveValues...),
		SubmittedPairingCode: scenario.SubmittedPairingCode,
		DeviceToken:          scenario.DeviceToken,
	}
}

func wailsShellOutcomeFromScaffold(outcome wailsshell.Outcome) wailsShellOutcome {
	return wailsShellOutcome{
		CommandStarted:         outcome.CommandStarted,
		CommandExitedCleanly:   outcome.CommandExitedCleanly,
		PrerequisiteSkipped:    outcome.PrerequisiteSkipped,
		PrerequisiteReason:     outcome.PrerequisiteReason,
		AppWindowOpened:        outcome.AppWindowOpened,
		MacOSAppBundlePath:     outcome.MacOSAppBundlePath,
		RenderedTexts:          append([]string(nil), outcome.RenderedTexts...),
		RenderedControls:       append([]string(nil), outcome.RenderedControls...),
		RenderedStatuses:       append([]string(nil), outcome.RenderedStatuses...),
		RenderedDiagnostics:    outcome.RenderedDiagnostics,
		RenderedErrors:         append([]string(nil), outcome.RenderedErrors...),
		PresenterDelegations:   append([]string(nil), outcome.PresenterDelegations...),
		DirectUtilityActions:   append([]string(nil), outcome.DirectUtilityActions...),
		ManualSyncVisible:      outcome.ManualSyncVisible,
		ManualSyncPlaceholder:  outcome.ManualSyncPlaceholder,
		ScanWork:               outcome.ScanWork,
		ExtractWork:            outcome.ExtractWork,
		UploadWork:             outcome.UploadWork,
		ScheduledSyncWork:      outcome.ScheduledSyncWork,
		CompactUtilityLayout:   outcome.CompactUtilityLayout,
		CRMExperienceShown:     outcome.CRMExperienceShown,
		NavigationTargets:      append([]string(nil), outcome.NavigationTargets...),
		Crashed:                outcome.Crashed,
		BlankWindow:            outcome.BlankWindow,
		RecoverableStatusShown: outcome.RecoverableStatusShown,
		ControlsRemainUsable:   outcome.ControlsRemainUsable,
	}
}

func expectWailsShellGoodRed(t *testing.T, err error) {
	t.Helper()
	if errors.Is(err, errWailsShellScaffoldNotImplemented) {
		t.Fatalf("wails shell scaffold reached good red: %v", err)
	}
	t.Fatalf("wails shell scaffold acceptance failed for the wrong reason: %v", err)
}

func isWailsShellFrontendSource(path string) bool {
	switch filepath.Ext(path) {
	case ".ts", ".tsx", ".js", ".jsx", ".html", ".css":
		return true
	default:
		return false
	}
}

func assertWailsShellContainsAll(t *testing.T, values []string, want []string) {
	t.Helper()

	joined := strings.ToLower(strings.Join(values, "\n"))
	for _, value := range want {
		if !strings.Contains(joined, strings.ToLower(value)) {
			t.Fatalf("values = %#v, missing %q", values, value)
		}
	}
}

func assertWailsShellNoCRMExperience(t *testing.T, outcome wailsShellOutcome) {
	t.Helper()

	if outcome.CRMExperienceShown {
		t.Fatalf("CRMExperienceShown = true, want local sync utility only")
	}
	forbidden := []string{"dashboard", "deals", "customers", "cognito", "login"}
	for _, surface := range []string{
		strings.Join(outcome.RenderedTexts, "\n"),
		strings.Join(outcome.NavigationTargets, "\n"),
	} {
		for _, value := range forbidden {
			if strings.Contains(strings.ToLower(surface), value) {
				t.Fatalf("surface contains forbidden CRM/web UI term %q: %q", value, surface)
			}
		}
	}
}

func assertWailsShellDoesNotLeak(t *testing.T, surface string, sensitive []string) {
	t.Helper()

	for _, value := range sensitive {
		if value != "" && strings.Contains(surface, value) {
			t.Fatalf("surface leaked sensitive value %q in %q", value, surface)
		}
	}
}
