package wailsshell

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunScenarioHandlesEveryWailsShellAction(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		assert   func(*testing.T, Outcome)
	}{
		{
			name:     "startup",
			scenario: Scenario{Action: ActionStartup, NoAPIURLConfigured: true},
			assert: func(t *testing.T, outcome Outcome) {
				assertScenarioControls(t, outcome, "Cloud API URL", "Pairing code", "Check Connection", "Manual Sync", "Disconnect")
				if outcome.Crashed || outcome.BlankWindow {
					t.Fatalf("startup crashed=%v blank=%v, want recoverable utility state", outcome.Crashed, outcome.BlankWindow)
				}
			},
		},
		{
			name:     "utility action",
			scenario: Scenario{Action: ActionUtilityAction, UtilityAction: "check_connection"},
			assert: func(t *testing.T, outcome Outcome) {
				if !slices.Contains(outcome.PresenterDelegations, "appui.Presenter.CheckConnection") {
					t.Fatalf("delegations = %#v, missing CheckConnection", outcome.PresenterDelegations)
				}
			},
		},
		{
			name:     "manual sync",
			scenario: Scenario{Action: ActionManualSync},
			assert: func(t *testing.T, outcome Outcome) {
				if !outcome.ManualSyncVisible || outcome.ManualSyncPlaceholder {
					t.Fatalf("manual sync = visible:%v placeholder:%v, want visible real command result", outcome.ManualSyncVisible, outcome.ManualSyncPlaceholder)
				}
				if outcome.ManualSyncStatus == "" || !outcome.ManualSyncRejected {
					t.Fatalf("manual sync status=%q rejected=%v, want real blocked command result", outcome.ManualSyncStatus, outcome.ManualSyncRejected)
				}
				if outcome.ScanWork != 0 || outcome.ExtractWork != 0 || outcome.UploadWork != 0 || outcome.ScheduledSyncWork != 0 {
					t.Fatalf("manual sync work counters = %#v, want all zero", outcome)
				}
			},
		},
		{
			name:     "render first view",
			scenario: Scenario{Action: ActionRenderFirstView},
			assert: func(t *testing.T, outcome Outcome) {
				if !outcome.CompactUtilityLayout {
					t.Fatalf("CompactUtilityLayout = false, want compact utility layout")
				}
				if outcome.CRMExperienceShown {
					t.Fatalf("CRMExperienceShown = true, want utility-only shell")
				}
			},
		},
		{
			name:     "failure startup",
			scenario: Scenario{Action: ActionFailureStartup, ForcedStartupError: "sqlite_open_failed"},
			assert: func(t *testing.T, outcome Outcome) {
				if !outcome.RecoverableStatusShown || !outcome.ControlsRemainUsable {
					t.Fatalf("recoverable=%v usable=%v, want recoverable usable failure surface", outcome.RecoverableStatusShown, outcome.ControlsRemainUsable)
				}
				if !strings.Contains(outcome.RenderedDiagnostics, "sqlite") {
					t.Fatalf("diagnostics = %q, want sqlite failure evidence", outcome.RenderedDiagnostics)
				}
			},
		},
		{
			name: "diagnostics",
			scenario: Scenario{
				Action:               ActionDiagnostics,
				SensitiveValues:      []string{"PAIR-123456", "raw-device-token", "Bearer raw-device-token", "device-token-from-keychain"},
				SubmittedPairingCode: "PAIR-123456",
				DeviceToken:          "raw-device-token",
			},
			assert: func(t *testing.T, outcome Outcome) {
				surface := strings.Join(append(append([]string{}, outcome.RenderedTexts...), outcome.RenderedErrors...), "\n") + "\n" + outcome.RenderedDiagnostics
				for _, secret := range []string{"PAIR-123456", "raw-device-token", "Bearer raw-device-token", "device-token-from-keychain"} {
					if strings.Contains(surface, secret) {
						t.Fatalf("surface leaked %q in %q", secret, surface)
					}
				}
				if !strings.Contains(surface, "[REDACTED]") {
					t.Fatalf("surface = %q, want redaction evidence", surface)
				}
			},
		},
		{
			name:     "dev prerequisite skip",
			scenario: Scenario{Action: ActionDev, DesktopRoot: testDesktopRoot(t)},
			assert: func(t *testing.T, outcome Outcome) {
				if !outcome.PrerequisiteSkipped || outcome.PrerequisiteReason == "" {
					t.Fatalf("dev prereq skipped=%v reason=%q, want explicit skip evidence", outcome.PrerequisiteSkipped, outcome.PrerequisiteReason)
				}
				assertScenarioControls(t, outcome, "Cloud API URL", "Diagnostics")
			},
		},
		{
			name:     "build prerequisite skip",
			scenario: Scenario{Action: ActionBuild, DesktopRoot: testDesktopRoot(t)},
			assert: func(t *testing.T, outcome Outcome) {
				if !outcome.PrerequisiteSkipped || outcome.PrerequisiteReason == "" {
					t.Fatalf("build prereq skipped=%v reason=%q, want explicit skip evidence", outcome.PrerequisiteSkipped, outcome.PrerequisiteReason)
				}
				assertScenarioControls(t, outcome, "Cloud API URL", "Diagnostics")
			},
		},
	}

	withScenarioCLIPrerequisites(t, scenarioCLIFakes{
		goos:                 "darwin",
		wailsPath:            "/usr/local/bin/wails",
		frontendDependencies: false,
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome, err := RunScenario(tt.scenario)
			if err != nil {
				t.Fatalf("RunScenario() error = %v", err)
			}
			tt.assert(t, outcome)
		})
	}
}

func TestRunScenarioRecordsPresenterDelegationAndNoDirectUtilityAction(t *testing.T) {
	tests := map[string]string{
		"save_api_url":                   "appui.Presenter.SaveAPIURL",
		"pair_device":                    "appui.Presenter.PairDevice",
		"check_connection":               "appui.Presenter.CheckConnection",
		"start_background_sync":          "appui.Presenter.StartBackgroundSync",
		"stop_background_sync":           "appui.Presenter.StopBackgroundSync",
		"check_access":                   "appui.AccessPresenter.CheckAccess",
		"open_full_disk_access_settings": "appui.AccessPresenter.OpenFullDiskAccessSettings",
		"copy_diagnostics":               "appui.Presenter.Diagnostics",
		"disconnect":                     "appui.Presenter.Disconnect",
	}

	for action, want := range tests {
		t.Run(action, func(t *testing.T) {
			outcome, err := RunScenario(Scenario{Action: ActionUtilityAction, UtilityAction: action})
			if err != nil {
				t.Fatalf("RunScenario() error = %v", err)
			}
			if !slices.Contains(outcome.PresenterDelegations, want) {
				t.Fatalf("delegations = %#v, missing %q", outcome.PresenterDelegations, want)
			}
			if slices.Contains(outcome.DirectUtilityActions, action) {
				t.Fatalf("direct utility actions = %#v, want no direct handling for %q", outcome.DirectUtilityActions, action)
			}
		})
	}
}

func TestRunScenarioExecutesWailsCLIWhenPrerequisitesAreAvailable(t *testing.T) {
	var buildRoot string
	var devRoot string
	withScenarioCLIPrerequisites(t, scenarioCLIFakes{
		goos:                 "darwin",
		wailsPath:            "/opt/homebrew/bin/wails",
		frontendDependencies: true,
		build: func(root string) (string, error) {
			buildRoot = root
			return filepath.Join(root, "build", "bin", "Local Sync Utility.app"), nil
		},
		dev: func(root string) error {
			devRoot = root
			return nil
		},
	})

	desktopRoot := testDesktopRoot(t)
	build, err := RunScenario(Scenario{Action: ActionBuild, DesktopRoot: desktopRoot})
	if err != nil {
		t.Fatalf("build RunScenario() error = %v", err)
	}
	if !build.CommandStarted || !build.CommandExitedCleanly || filepath.Ext(build.MacOSAppBundlePath) != ".app" {
		t.Fatalf("build outcome = %#v, want successful app bundle check", build)
	}
	if buildRoot == "" {
		t.Fatal("fake build command was not invoked")
	}

	dev, err := RunScenario(Scenario{Action: ActionDev, DesktopRoot: desktopRoot})
	if err != nil {
		t.Fatalf("dev RunScenario() error = %v", err)
	}
	if !dev.CommandStarted || !dev.AppWindowOpened {
		t.Fatalf("dev outcome = %#v, want started/opened probe", dev)
	}
	if devRoot == "" {
		t.Fatal("fake dev command was not invoked")
	}
}

type scenarioCLIFakes struct {
	goos                 string
	wailsPath            string
	frontendDependencies bool
	build                func(string) (string, error)
	dev                  func(string) error
}

func withScenarioCLIPrerequisites(t *testing.T, fakes scenarioCLIFakes) {
	t.Helper()

	previousGOOS := scenarioGOOS
	previousLookPath := scenarioLookPath
	previousFrontendDeps := scenarioFrontendDependenciesAvailable
	previousBuild := scenarioRunWailsBuild
	previousDev := scenarioRunWailsDevProbe

	scenarioGOOS = func() string { return fakes.goos }
	scenarioLookPath = func(string) (string, error) { return fakes.wailsPath, nil }
	scenarioFrontendDependenciesAvailable = func(string) (bool, string) {
		if fakes.frontendDependencies {
			return true, ""
		}
		return false, "frontend dependencies are not installed"
	}
	if fakes.build != nil {
		scenarioRunWailsBuild = fakes.build
	}
	if fakes.dev != nil {
		scenarioRunWailsDevProbe = fakes.dev
	}

	t.Cleanup(func() {
		scenarioGOOS = previousGOOS
		scenarioLookPath = previousLookPath
		scenarioFrontendDependenciesAvailable = previousFrontendDeps
		scenarioRunWailsBuild = previousBuild
		scenarioRunWailsDevProbe = previousDev
	})
}

func assertScenarioControls(t *testing.T, outcome Outcome, want ...string) {
	t.Helper()

	surface := strings.ToLower(strings.Join(outcome.RenderedControls, "\n"))
	for _, control := range want {
		if !strings.Contains(surface, strings.ToLower(control)) {
			t.Fatalf("controls = %#v, missing %q", outcome.RenderedControls, control)
		}
	}
}

func testDesktopRoot(t *testing.T) string {
	t.Helper()
	root, err := resolveDesktopRoot("")
	if err != nil {
		t.Fatalf("resolveDesktopRoot() error = %v", err)
	}
	return root
}
