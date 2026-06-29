package sourceaccess

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

const fullDiskAccessSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

const (
	settingsFailureUnsupportedPane = "settings_pane_unavailable"
	settingsFailureOpenFailed      = "system_settings_open_failed"
)

// SettingsURLRunner opens a System Settings URL. Tests inject a deterministic
// runner so the OS is never touched.
type SettingsURLRunner func(context.Context, string) error

// DefaultSettingsOpener opens the macOS Full Disk Access pane by URL when this
// platform can support it, otherwise it reports fallback instructions.
type DefaultSettingsOpener struct {
	SupportsFullDiskAccessPane bool
	OpenURL                    SettingsURLRunner
}

// NewDefaultSettingsOpener returns the production opener boundary. Permission
// changes still happen only through System Settings; this opener never grants,
// requests, or mutates privacy permissions.
func NewDefaultSettingsOpener() DefaultSettingsOpener {
	return DefaultSettingsOpener{
		SupportsFullDiskAccessPane: runtime.GOOS == "darwin",
		OpenURL:                    openSystemSettingsURL,
	}
}

// OpenFullDiskAccessSettings attempts the Full Disk Access pane deep-link and
// falls back to manual instructions when unsupported or when the OS action
// fails.
func (o DefaultSettingsOpener) OpenFullDiskAccessSettings(ctx context.Context) (SettingsOpenResult, error) {
	result := SettingsOpenResult{DeepLinkURL: fullDiskAccessSettingsURL}
	if !o.SupportsFullDiskAccessPane {
		result.FallbackInstructionsShown = true
		result.FailureCategory = settingsFailureUnsupportedPane
		return result, nil
	}
	openURL := o.OpenURL
	if openURL == nil {
		openURL = openSystemSettingsURL
	}
	if err := openURL(ctx, fullDiskAccessSettingsURL); err != nil {
		result.FallbackInstructionsShown = true
		result.FailureCategory = settingsFailureOpenFailed
		return result, fmt.Errorf("%w: %v", ErrSystemSettingsOpenFailed, err)
	}
	result.OpenedPane = true
	return result, nil
}

func openSystemSettingsURL(ctx context.Context, url string) error {
	if runtime.GOOS != "darwin" {
		return ErrSystemSettingsPaneUnavailable
	}
	return exec.CommandContext(ctx, "open", url).Run()
}
