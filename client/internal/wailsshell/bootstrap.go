package wailsshell

import (
	"context"

	"salesdeal/client/internal/appui"
)

// BootstrapOptions contains native-app startup inputs that are allowed to vary
// between production, tests, and acceptance harness scenarios.
type BootstrapOptions struct {
	AppName              string
	BundleIdentifier     string
	ConfigDir            string
	StatePath            string
	UseKeychain          bool
	ForcedStartupFailure string
}

// DesktopRuntime is the native shell runtime surface that Wails `main.go` and
// the acceptance harness both depend on.
type DesktopRuntime struct {
	Presenter appui.Presenter
	Options   BootstrapOptions
}

// NewDesktopRuntime constructs the native utility runtime around the real
// local config, SQLite app-state, Keychain, source-access, and presenter seams.
func NewDesktopRuntime(ctx context.Context, options BootstrapOptions) (*DesktopRuntime, error) {
	return nil, ErrNotImplemented
}

// RunDesktopApp starts the Wails desktop app using the configured runtime.
func RunDesktopApp(ctx context.Context, options BootstrapOptions) error {
	return ErrNotImplemented
}
