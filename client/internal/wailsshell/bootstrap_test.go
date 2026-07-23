package wailsshell

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/syncengine"
)

func TestNewDesktopRuntimeBuildsPresenterWithTemporaryLocalBoundaries(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	statePath := filepath.Join(t.TempDir(), "state", "app-state.sqlite")
	runtime, err := NewDesktopRuntime(ctx, BootstrapOptions{
		AppName:          "Test Local Sync Utility",
		BundleIdentifier: "com.briancrm.localsync.test",
		ConfigDir:        filepath.Join(t.TempDir(), "config"),
		StatePath:        statePath,
		UseKeychain:      false,
	})
	if err != nil {
		t.Fatalf("NewDesktopRuntime() error = %v", err)
	}
	if runtime == nil {
		t.Fatal("NewDesktopRuntime() returned nil runtime")
	}
	if runtime.Presenter.App == nil {
		t.Fatal("runtime presenter has nil app facade")
	}

	shell, err := runtime.Presenter.Render(ctx)
	if err != nil {
		t.Fatalf("Presenter.Render() error = %v", err)
	}
	if shell.Diagnostics.ConnectionState != appstate.ConnectionStateNotConfigured {
		t.Fatalf("ConnectionState = %q, want %q", shell.Diagnostics.ConnectionState, appstate.ConnectionStateNotConfigured)
	}
	if !shellHasField(shell.Fields, "api_url", "Cloud API URL") {
		t.Fatalf("shell fields = %#v, missing Cloud API URL", shell.Fields)
	}
	if !shellHasField(shell.Fields, "pairing_code", "Pairing Code") {
		t.Fatalf("shell fields = %#v, missing Pairing Code", shell.Fields)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("state sqlite path was not initialized at %q: %v", statePath, err)
	}
}

func TestNewDesktopRuntimeIncludesExactlyOneAppleMailManualSyncSourceRunner(t *testing.T) {
	t.Parallel()

	runtime, err := NewDesktopRuntime(context.Background(), BootstrapOptions{
		ConfigDir:   filepath.Join(t.TempDir(), "config"),
		StatePath:   filepath.Join(t.TempDir(), "state", "app-state.sqlite"),
		UseKeychain: false,
	})
	if err != nil {
		t.Fatalf("NewDesktopRuntime() error = %v", err)
	}

	evidence := runtime.ManualSyncWiringEvidence()
	if evidence.SourceRunnerCount != 1 {
		t.Fatalf("SourceRunnerCount = %d, want 1", evidence.SourceRunnerCount)
	}
	if !reflect.DeepEqual(evidence.SourceNames, []syncengine.SourceName{syncengine.SourceAppleMail}) {
		t.Fatalf("SourceNames = %#v, want Apple Mail only", evidence.SourceNames)
	}
}

func TestNewDesktopRuntimeManualSyncWiringEvidenceUsesProductionDependencies(t *testing.T) {
	t.Parallel()

	runtime, err := NewDesktopRuntime(context.Background(), BootstrapOptions{
		ConfigDir:   filepath.Join(t.TempDir(), "config"),
		StatePath:   filepath.Join(t.TempDir(), "state", "app-state.sqlite"),
		UseKeychain: false,
	})
	if err != nil {
		t.Fatalf("NewDesktopRuntime() error = %v", err)
	}

	evidence := runtime.ManualSyncWiringEvidence()
	want := manualsync.Wiring{
		SourceRunnerFactory: "syncengine.NewAppleMailSourceAdapter",
		AppleMailAdapter:    "production",
		CloudSyncClient:     "production",
		APIURLConfig:        "production",
		TokenStore:          "production",
		WatermarkStore:      "durable",
	}
	if evidence.Wiring != want {
		t.Fatalf("Wiring = %#v, want %#v", evidence.Wiring, want)
	}
	if !evidence.BuiltWithAPIURLConfig || !evidence.BuiltWithTokenProvider ||
		!evidence.BuiltWithCloudSyncClient || !evidence.BuiltWithDurableWatermarkStore {
		t.Fatalf("Evidence = %#v, want production API URL, token, cloud, and durable watermark evidence", evidence)
	}
}

func TestNewDesktopRuntimeProjectsLocalStartupFailuresAsRecoverablePresenterState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		forcedFailure  string
		wantDiagnostic string
	}{
		{name: "config", forcedFailure: "config_read_failed", wantDiagnostic: "config read failed"},
		{name: "sqlite", forcedFailure: "sqlite_open_failed", wantDiagnostic: "sqlite read failed"},
		{name: "keychain", forcedFailure: "keychain_read_failed", wantDiagnostic: "keychain read failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			runtime, err := NewDesktopRuntime(ctx, BootstrapOptions{
				ConfigDir:            filepath.Join(t.TempDir(), "config"),
				StatePath:            filepath.Join(t.TempDir(), "state", "app-state.sqlite"),
				UseKeychain:          false,
				ForcedStartupFailure: tt.forcedFailure,
			})
			if err != nil {
				t.Fatalf("NewDesktopRuntime() error = %v", err)
			}

			shell, err := runtime.Presenter.Render(ctx)
			if err == nil {
				t.Fatal("Presenter.Render() error = nil, want recoverable startup error")
			}
			if shell.Diagnostics.ConnectionState != appstate.ConnectionStateRecoverableFailure {
				t.Fatalf("ConnectionState = %q, want %q", shell.Diagnostics.ConnectionState, appstate.ConnectionStateRecoverableFailure)
			}
			if !strings.Contains(shell.Diagnostics.LastSanitizedError, tt.wantDiagnostic) {
				t.Fatalf("LastSanitizedError = %q, want it to contain %q", shell.Diagnostics.LastSanitizedError, tt.wantDiagnostic)
			}
		})
	}
}

func TestBoundDesktopRuntimeProjectsStartupFailuresAsRecoverableUsableState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		forcedFailure  string
		accessFailure  bool
		wantDiagnostic string
	}{
		{
			name:           "config read",
			forcedFailure:  "config_read_failed",
			wantDiagnostic: "config read failed",
		},
		{
			name:           "sqlite read",
			forcedFailure:  "sqlite_open_failed",
			wantDiagnostic: "sqlite read failed",
		},
		{
			name:           "keychain read",
			forcedFailure:  "keychain_read_failed",
			wantDiagnostic: "keychain read failed",
		},
		{
			name:           "access check",
			forcedFailure:  "access_check_failed",
			accessFailure:  true,
			wantDiagnostic: "access check failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			runtime, err := NewDesktopRuntime(ctx, BootstrapOptions{
				ConfigDir:            filepath.Join(t.TempDir(), "config"),
				StatePath:            filepath.Join(t.TempDir(), "state", "app-state.sqlite"),
				UseKeychain:          false,
				ForcedStartupFailure: tt.forcedFailure,
			})
			if err != nil {
				t.Fatalf("NewDesktopRuntime() error = %v", err)
			}
			app, err := NewBoundApp(BindingOptions{
				ShellPresenter:  runtime.Presenter,
				AccessPresenter: runtime.Presenter,
			})
			if err != nil {
				t.Fatalf("NewBoundApp() error = %v", err)
			}

			var surface string
			var actionErr error
			if tt.accessFailure {
				shell, shellErr := app.Startup()
				if shellErr != nil {
					t.Fatalf("Startup() error = %v, want shell usable while access check reports separately", shellErr)
				}
				assertShellControlsRemainUsable(t, shell)
				access, err := app.CheckAccess()
				if !access.RecoverableError {
					t.Fatalf("RecoverableError = false, want true")
				}
				surface = access.Diagnostics
				actionErr = err
			} else {
				shell, err := app.Startup()
				if shell.Diagnostics.ConnectionState != appstate.ConnectionStateRecoverableFailure {
					t.Fatalf("ConnectionState = %q, want %q", shell.Diagnostics.ConnectionState, appstate.ConnectionStateRecoverableFailure)
				}
				assertShellControlsRemainUsable(t, shell)
				surface = strings.Join(shellSurface(shell), "\n")
				actionErr = err
			}
			if actionErr == nil {
				t.Fatalf("bound action error = nil, want recoverable startup error")
			}
			if !strings.Contains(surface, tt.wantDiagnostic) {
				t.Fatalf("surface = %q, want diagnostic %q", surface, tt.wantDiagnostic)
			}
		})
	}
}

func TestWailsProjectMetadataUsesDesktopFrontendRoot(t *testing.T) {
	t.Parallel()

	desktopRoot := filepath.Clean(filepath.Join("..", "..", "desktop"))
	wailsConfigPath := filepath.Join(desktopRoot, "wails.json")
	raw, err := os.ReadFile(wailsConfigPath)
	if err != nil {
		t.Fatalf("read wails.json: %v", err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatalf("parse wails.json: %v", err)
	}

	if got := strings.TrimSpace(stringValue(config["name"])); got == "" {
		t.Fatal("wails.json name is empty")
	}
	for _, key := range []string{"frontend:install", "frontend:build", "frontend:dev:watcher"} {
		command := stringValue(config[key])
		if command == "" {
			t.Fatalf("wails.json %q is empty", key)
		}
		lower := strings.ToLower(command)
		if strings.Contains(lower, "../") || strings.Contains(lower, "client/frontend") || strings.Contains(lower, "dashboard") {
			t.Fatalf("wails.json %q = %q, want command scoped to client/desktop/frontend", key, command)
		}
	}
	if _, err := os.Stat(filepath.Join(desktopRoot, "frontend", "package.json")); err != nil {
		t.Fatalf("desktop frontend package is missing: %v", err)
	}
}

func shellHasField(fields []appui.Field, id string, label string) bool {
	for _, field := range fields {
		if field.ID == id && field.Label == label {
			return true
		}
	}
	return false
}

func assertShellControlsRemainUsable(t *testing.T, shell appui.ShellViewModel) {
	t.Helper()
	for _, field := range []struct {
		id    string
		label string
	}{
		{id: "api_url", label: "Cloud API URL"},
		{id: "pairing_code", label: "Pairing Code"},
	} {
		if !shellHasEditableField(shell.Fields, field.id, field.label) {
			t.Fatalf("shell fields = %#v, missing editable %q", shell.Fields, field.label)
		}
	}
	for _, action := range []string{"save_api_url", "pair_device", "check_connection", "disconnect"} {
		if !shellHasAction(shell.Actions, action) {
			t.Fatalf("shell actions = %#v, missing usable action %q", shell.Actions, action)
		}
	}
}

func shellHasEditableField(fields []appui.Field, id string, label string) bool {
	for _, field := range fields {
		if field.ID == id && field.Label == label && field.Editable {
			return true
		}
	}
	return false
}

func shellHasAction(actions []appshell.Action, id string) bool {
	for _, action := range actions {
		if action.ID == id {
			return true
		}
	}
	return false
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
