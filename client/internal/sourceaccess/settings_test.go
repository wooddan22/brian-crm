package sourceaccess

import (
	"context"
	"errors"
	"testing"
)

func TestServiceOpenSystemSettingsReportsDeepLinkAndFallback(t *testing.T) {
	tests := []struct {
		name             string
		result           SettingsOpenResult
		wantOpened       bool
		wantInstructions bool
	}{
		{
			name:       "deep link supported",
			result:     SettingsOpenResult{OpenedPane: true},
			wantOpened: true,
		},
		{
			name:             "fallback instructions",
			result:           SettingsOpenResult{FallbackInstructionsShown: true},
			wantInstructions: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opener := &recordingSettingsOpener{result: tt.result}
			outcome, err := Service{SettingsOpener: opener}.OpenSystemSettings(context.Background())
			if err != nil {
				t.Fatalf("OpenSystemSettings() error = %v", err)
			}
			if opener.calls != 1 {
				t.Fatalf("opener calls = %d, want 1", opener.calls)
			}
			if outcome.SettingsPaneOpened != tt.wantOpened {
				t.Fatalf("SettingsPaneOpened = %v, want %v", outcome.SettingsPaneOpened, tt.wantOpened)
			}
			if outcome.FallbackInstructionsShown != tt.wantInstructions {
				t.Fatalf("FallbackInstructionsShown = %v, want %v", outcome.FallbackInstructionsShown, tt.wantInstructions)
			}
			if outcome.RecoverableErrorShown || outcome.Crashed {
				t.Fatalf("recoverable=%v crashed=%v, want successful non-crashing result", outcome.RecoverableErrorShown, outcome.Crashed)
			}
		})
	}
}

func TestServiceOpenSystemSettingsFailureIsRecoverable(t *testing.T) {
	openErr := errors.New("open system settings failed")
	opener := &recordingSettingsOpener{
		result: SettingsOpenResult{FallbackInstructionsShown: true},
		err:    openErr,
	}

	outcome, err := Service{SettingsOpener: opener}.OpenSystemSettings(context.Background())
	if !errors.Is(err, openErr) {
		t.Fatalf("OpenSystemSettings() error = %v, want %v", err, openErr)
	}
	if opener.calls != 1 {
		t.Fatalf("opener calls = %d, want 1", opener.calls)
	}
	if !outcome.RecoverableErrorShown || outcome.Crashed {
		t.Fatalf("recoverable=%v crashed=%v, want recoverable non-crashing failure", outcome.RecoverableErrorShown, outcome.Crashed)
	}
	if !outcome.FallbackInstructionsShown {
		t.Fatalf("FallbackInstructionsShown = false, want fallback after opener failure")
	}
}

func TestServiceOpenSystemSettingsDoesNotMutatePrivacyPermissions(t *testing.T) {
	opener := &recordingSettingsOpener{result: SettingsOpenResult{
		OpenedPane:                  true,
		AttemptedPermissionMutation: false,
	}}

	outcome, err := Service{SettingsOpener: opener}.OpenSystemSettings(context.Background())
	if err != nil {
		t.Fatalf("OpenSystemSettings() error = %v", err)
	}
	if opener.permissionGrantAttempts != 0 || opener.permissionRequestAttempts != 0 || opener.permissionMutationAttempts != 0 {
		t.Fatalf("permission side effects grant=%d request=%d mutate=%d, want none",
			opener.permissionGrantAttempts,
			opener.permissionRequestAttempts,
			opener.permissionMutationAttempts)
	}
	if outcome.SettingsPaneOpened != true || outcome.FallbackInstructionsShown {
		t.Fatalf("settings outcome = %#v, want pane opened without fallback", outcome)
	}
}

func TestDefaultSettingsOpenerAttemptsFullDiskAccessDeepLinkOnly(t *testing.T) {
	var openedURLs []string
	opener := DefaultSettingsOpener{
		SupportsFullDiskAccessPane: true,
		OpenURL: func(_ context.Context, url string) error {
			openedURLs = append(openedURLs, url)
			return nil
		},
	}

	result, err := opener.OpenFullDiskAccessSettings(context.Background())
	if err != nil {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v", err)
	}
	if len(openedURLs) != 1 || openedURLs[0] != fullDiskAccessSettingsURL {
		t.Fatalf("opened URLs = %#v, want Full Disk Access deep-link %q", openedURLs, fullDiskAccessSettingsURL)
	}
	if !result.OpenedPane || result.FallbackInstructionsShown {
		t.Fatalf("settings result = %#v, want opened pane without fallback", result)
	}
	if result.AttemptedPermissionMutation {
		t.Fatalf("AttemptedPermissionMutation = true, want settings opener to avoid permission changes")
	}
}

func TestDefaultSettingsOpenerReturnsFallbackWhenPaneUnsupported(t *testing.T) {
	called := false
	opener := DefaultSettingsOpener{
		SupportsFullDiskAccessPane: false,
		OpenURL: func(context.Context, string) error {
			called = true
			return nil
		},
	}

	result, err := opener.OpenFullDiskAccessSettings(context.Background())
	if err != nil {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v", err)
	}
	if called {
		t.Fatalf("OpenURL called for unsupported pane, want manual fallback only")
	}
	if !result.FallbackInstructionsShown || result.OpenedPane {
		t.Fatalf("settings result = %#v, want fallback without opened pane", result)
	}
	if result.FailureCategory != settingsFailureUnsupportedPane {
		t.Fatalf("FailureCategory = %q, want %q", result.FailureCategory, settingsFailureUnsupportedPane)
	}
}

func TestDefaultSettingsOpenerClassifiesOpenFailure(t *testing.T) {
	openErr := errors.New("launch services denied")
	opener := DefaultSettingsOpener{
		SupportsFullDiskAccessPane: true,
		OpenURL: func(context.Context, string) error {
			return openErr
		},
	}

	result, err := opener.OpenFullDiskAccessSettings(context.Background())
	if !errors.Is(err, ErrSystemSettingsOpenFailed) {
		t.Fatalf("OpenFullDiskAccessSettings() error = %v, want %v", err, ErrSystemSettingsOpenFailed)
	}
	if !result.FallbackInstructionsShown || result.OpenedPane {
		t.Fatalf("settings result = %#v, want fallback after open failure", result)
	}
	if result.FailureCategory != settingsFailureOpenFailed {
		t.Fatalf("FailureCategory = %q, want %q", result.FailureCategory, settingsFailureOpenFailed)
	}
	if result.AttemptedPermissionMutation {
		t.Fatalf("AttemptedPermissionMutation = true, want no privacy mutation on failure")
	}
}

type recordingSettingsOpener struct {
	calls                      int
	result                     SettingsOpenResult
	err                        error
	permissionGrantAttempts    int
	permissionRequestAttempts  int
	permissionMutationAttempts int
}

func (o *recordingSettingsOpener) OpenFullDiskAccessSettings(context.Context) (SettingsOpenResult, error) {
	o.calls++
	return o.result, o.err
}
