package wailsshell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInspectDesktopFrontendFindsCompactUtilitySurface(t *testing.T) {
	t.Parallel()

	inspection, err := InspectDesktopFrontend(desktopFrontendRoot(t))
	if err != nil {
		t.Fatalf("InspectDesktopFrontend() error = %v", err)
	}

	if len(inspection.SourceFiles) == 0 {
		t.Fatal("SourceFiles is empty")
	}
	if len(inspection.ForbiddenReferences) != 0 {
		t.Fatalf("ForbiddenReferences = %#v, want none", inspection.ForbiddenReferences)
	}
	for _, label := range []string{
		"Cloud API URL",
		"Pairing code",
		"Connection",
		"Access",
		"Check Connection",
		"Check Access",
		"Manual Sync",
		"Start Background Sync",
		"Stop Background Sync",
		"Diagnostics",
		"Disconnect",
	} {
		if !slices.Contains(inspection.RequiredControls, label) {
			t.Fatalf("RequiredControls = %#v, missing %q", inspection.RequiredControls, label)
		}
	}
	if !inspection.CompactUtilityScope {
		t.Fatal("CompactUtilityScope = false, want compact first-view utility signal")
	}
}

func TestDesktopFrontendManualSyncUsesProductionBoundary(t *testing.T) {
	t.Parallel()

	raw := readFrontendSource(t, "src", "App.tsx")
	for _, want := range []string{
		"Manual Sync",
		"DesktopApp.ManualSync",
		"runManualSync",
		"manualSyncResult",
		"manualSyncGateBlockedReason",
		"manualSyncDisabled",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("App.tsx missing manual sync production signal %q", want)
		}
	}
	if strings.Count(raw, "DesktopApp.ManualSync()") != 1 {
		t.Fatalf("App.tsx should call DesktopApp.ManualSync() only from the user action, got %d calls", strings.Count(raw, "DesktopApp.ManualSync()"))
	}
	for _, forbidden := range []string{
		"manualSyncPlaceholder",
		"defaultManualSyncPlaceholder",
		"Manual Sync is a placeholder",
	} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("App.tsx still contains placeholder manual sync term %q", forbidden)
		}
	}
}

func TestDesktopFrontendManualSyncPreventsDuplicateRunsAndRendersProgress(t *testing.T) {
	t.Parallel()

	raw := readFrontendSource(t, "src", "App.tsx")
	for _, want := range []string{
		`busyAction === "Manual Sync"`,
		"manualSyncActiveRef",
		"manualSyncDisabled",
		"aria-busy={busyAction === \"Manual Sync\"}",
		"title={manualSyncGateBlockedReason}",
		`void runManualSync()`,
		"manual-sync-progress",
		"manual-sync-latest",
		"manualSyncStatusText",
		"manualSyncLatestError",
		"sanitizedDiagnostics",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("App.tsx missing Manual Sync UI behavior signal %q", want)
		}
	}
}

func TestDesktopFrontendManualSyncBindingNormalizesRealResult(t *testing.T) {
	t.Parallel()

	raw := readFrontendSource(t, "src", "wails-bindings.ts")
	for _, want := range []string{
		"export interface ManualSyncResult",
		"status: string",
		"outcome: string",
		"visibleStatus: string",
		"progress: ManualSyncProgressEvent",
		"history: ManualSyncRunSummary",
		"requiresAction: boolean",
		"blockers: string[]",
		"recoveryActions: string[]",
		"sanitizedDiagnostics: string[]",
		"currentWatermark: string",
		"runStarted: boolean",
		"rejected: boolean",
		"sourceAccessRecoverable: boolean",
		"deviceUnauthorized: boolean",
		"retryEligibleWork: string[]",
		"normalizeManualSyncProgress",
		"normalizeManualSyncHistory",
		"sanitizeManualSyncResult",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("wails-bindings.ts missing real Manual Sync result signal %q", want)
		}
	}
	for _, forbidden := range []string{"placeholder", "scanWork", "extractWork", "uploadWork", "scheduledSyncWork"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("wails-bindings.ts still contains placeholder Manual Sync field %q", forbidden)
		}
	}
}

func TestDesktopFrontendStartBackgroundSyncRemainsPreferenceOnly(t *testing.T) {
	t.Parallel()

	raw := readFrontendSource(t, "src", "App.tsx")
	for _, want := range []string{
		`runShellAction("Start Background Sync", DesktopApp.StartBackgroundSync)`,
		`runShellAction("Stop Background Sync", DesktopApp.StopBackgroundSync)`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("App.tsx missing background preference action %q", want)
		}
	}
	startIndex := strings.Index(raw, `runShellAction("Start Background Sync", DesktopApp.StartBackgroundSync)`)
	manualIndex := strings.Index(raw, "DesktopApp.ManualSync()")
	if startIndex == -1 || manualIndex == -1 {
		t.Fatalf("App.tsx missing Start Background Sync or Manual Sync call")
	}
	if strings.Contains(raw[startIndex:min(len(raw), startIndex+240)], "ManualSync") {
		t.Fatal("Start Background Sync UI path appears to call Manual Sync")
	}
}

func TestDesktopFrontendBindingCallShape(t *testing.T) {
	t.Parallel()

	raw := readFrontendSource(t, "src", "wails-bindings.ts")
	for _, call := range []string{
		"Startup()",
		"SaveAPIURL(rawURL)",
		"PairDevice(code)",
		"CheckConnection()",
		"StartBackgroundSync()",
		"StopBackgroundSync()",
		"CheckAccess()",
		"OpenFullDiskAccessSettings()",
		"CopyDiagnostics()",
		"Disconnect()",
		"ManualSync()",
	} {
		if !strings.Contains(raw, call) {
			t.Fatalf("wails-bindings.ts missing generated binding call shape %q", call)
		}
	}
}

func TestDesktopFrontendRedactsSecretsBeforeRenderingAndCopying(t *testing.T) {
	t.Parallel()

	appSource := readFrontendSource(t, "src", "App.tsx")
	bindingsSource := readFrontendSource(t, "src", "wails-bindings.ts")

	for _, want := range []string{
		`type="password"`,
		"setPairingCode(\"\")",
		"}, [pairingCode])",
		"sanitizeErrorMessage(error, sensitiveValues)",
		"sanitizeDisplayText(diagnostics)",
	} {
		if !strings.Contains(appSource, want) {
			t.Fatalf("App.tsx missing frontend secret-safety signal %q", want)
		}
	}

	for _, want := range []string{
		"export function sanitizeDisplayText",
		"export function sanitizeErrorMessage",
		"pairingCodePattern",
		"bearerTokenPattern",
		"tokenLikePattern",
		"sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().PairDevice(code)), [code])",
		"return sanitizeDisplayText(await generatedBoundApp().CopyDiagnostics())",
	} {
		if !strings.Contains(bindingsSource, want) {
			t.Fatalf("wails-bindings.ts missing frontend redaction signal %q", want)
		}
	}
}

func TestInspectDesktopFrontendReportsForbiddenReferences(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "App.tsx"), []byte(`
import Dashboard from "../../../frontend/src/Dashboard";
export function App() {
  return <main>CRM dashboard Cognito login customers deals</main>;
}
`), 0o644); err != nil {
		t.Fatalf("write App.tsx: %v", err)
	}

	inspection, err := InspectDesktopFrontend(root)
	if err != nil {
		t.Fatalf("InspectDesktopFrontend() error = %v", err)
	}
	if len(inspection.ForbiddenReferences) < 4 {
		t.Fatalf("ForbiddenReferences = %#v, want CRM/auth references reported", inspection.ForbiddenReferences)
	}
}

func desktopFrontendRoot(t *testing.T) string {
	t.Helper()
	return filepath.Clean(filepath.Join("..", "..", "desktop", "frontend"))
}

func readFrontendSource(t *testing.T, parts ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(append([]string{desktopFrontendRoot(t)}, parts...)...))
	if err != nil {
		t.Fatalf("read frontend source %v: %v", parts, err)
	}
	return string(raw)
}
