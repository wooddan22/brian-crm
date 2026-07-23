package wailsshell

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appshell"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/appui"
	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"

	"github.com/wailsapp/wails/v2"
	wailsoptions "github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// BootstrapOptions contains native-app startup inputs that are allowed to vary
// between production, tests, and acceptance harness scenarios.
type BootstrapOptions struct {
	AppName              string
	BundleIdentifier     string
	ConfigDir            string
	StatePath            string
	FrontendAssets       fs.FS
	UseKeychain          bool
	ForcedStartupFailure string
}

// DesktopRuntime is the native shell runtime surface that Wails `main.go` and
// the acceptance harness both depend on.
type DesktopRuntime struct {
	Presenter                appui.Presenter
	Options                  BootstrapOptions
	manualSyncWiringEvidence manualsync.ProductionWiringEvidence
}

// NewDesktopRuntime constructs the native utility runtime around the real
// local config, SQLite app-state, Keychain, source-access, and presenter seams.
func NewDesktopRuntime(ctx context.Context, options BootstrapOptions) (*DesktopRuntime, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	normalized, err := normalizeBootstrapOptions(options)
	if err != nil {
		return nil, err
	}

	configStore := appsettings.Store(appsettings.NewFileStore(filepath.Join(normalized.ConfigDir, "config.json")))
	stateSQLite := appstate.NewSQLiteStore(normalized.StatePath)
	stateStore := appstate.Store(stateSQLite)
	sourceStore := sourceaccess.Store(stateSQLite)
	tokenStore := tokenStoreFor(normalized)
	accessChecker := sourceaccess.Checker(sourceaccess.ProbeChecker{})
	watermarkStore := watermark.NewSQLiteStore(normalized.ConfigDir)

	switch normalizeStartupFailure(normalized.ForcedStartupFailure) {
	case "config":
		configStore = failingConfigStore{err: errors.New("config read failed")}
	case "sqlite":
		failing := failingStateStore{err: errors.New("sqlite open failed")}
		stateStore = failing
		sourceStore = failing
	case "keychain":
		tokenStore = failingTokenStore{err: errors.New("keychain read failed")}
	case "access":
		accessChecker = failingAccessChecker{err: errors.New("access check failed")}
	}

	manualSyncSource, err := manualsync.NewProductionAppleMailSourceRunner(manualsync.ProductionAppleMailSourceDependencies{
		APIURLProvider: configAPIURLProvider{store: configStore},
		TokenProvider:  tokenStore,
		WatermarkStore: watermarkStore,
	})
	if err != nil {
		return nil, err
	}

	app := appshell.NewApp(appshell.Dependencies{
		ConfigStore: configStore,
		StateStore:  stateStore,
		TokenStore:  tokenStore,
		SourceAccess: sourceaccess.Service{
			Checker:        accessChecker,
			Store:          sourceStore,
			SettingsOpener: sourceaccess.NewDefaultSettingsOpener(),
		},
		SyncSources: []syncengine.SourceRunner{manualSyncSource.Runner},
		AppVersion:  normalized.AppName,
	})

	return &DesktopRuntime{
		Presenter:                appui.Presenter{App: app, AccessApp: app},
		Options:                  normalized,
		manualSyncWiringEvidence: manualSyncSource.Evidence,
	}, nil
}

// ManualSyncWiringEvidence reports how production Manual Sync was wired without
// exposing private bootstrap helpers or sensitive values.
func (r *DesktopRuntime) ManualSyncWiringEvidence() manualsync.ProductionWiringEvidence {
	if r == nil {
		return manualsync.ProductionWiringEvidence{}
	}
	return r.manualSyncWiringEvidence
}

// RunDesktopApp starts the Wails desktop app using the configured runtime.
func RunDesktopApp(ctx context.Context, options BootstrapOptions) error {
	runtime, err := NewDesktopRuntime(ctx, options)
	if err != nil {
		return err
	}
	boundApp, err := NewBoundApp(BindingOptions{
		ShellPresenter:  runtime.Presenter,
		AccessPresenter: runtime.Presenter,
	})
	if err != nil {
		return err
	}
	return wails.Run(&wailsoptions.App{
		Title:  runtime.Options.AppName,
		Width:  920,
		Height: 720,
		AssetServer: &assetserver.Options{
			Assets: runtime.Options.FrontendAssets,
		},
		BackgroundColour: wailsoptions.NewRGB(248, 250, 252),
		Bind: []interface{}{
			boundApp,
		},
	})
}

func normalizeBootstrapOptions(options BootstrapOptions) (BootstrapOptions, error) {
	if strings.TrimSpace(options.AppName) == "" {
		options.AppName = "Local Sync Utility"
	}
	if strings.TrimSpace(options.BundleIdentifier) == "" {
		options.BundleIdentifier = "com.briancrm.localsync"
	}
	if strings.TrimSpace(options.ConfigDir) == "" {
		userConfigDir, err := os.UserConfigDir()
		if err != nil {
			return BootstrapOptions{}, fmt.Errorf("resolve user config dir: %w", err)
		}
		options.ConfigDir = filepath.Join(userConfigDir, "Brian CRM", "Local Sync Utility")
	}
	if strings.TrimSpace(options.StatePath) == "" {
		options.StatePath = filepath.Join(options.ConfigDir, "app-state.sqlite")
	}
	if options.FrontendAssets == nil {
		options.FrontendAssets = os.DirFS(filepath.Join("frontend", "dist"))
	}
	return options, nil
}

func tokenStoreFor(options BootstrapOptions) auth.TokenStore {
	if !options.UseKeychain {
		return missingTokenStore{}
	}
	return auth.KeychainTokenStore{
		Service: options.BundleIdentifier,
		Account: "device-token",
	}
}

func normalizeStartupFailure(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "config", "config_read_failed", "config read failed":
		return "config"
	case "sqlite", "sqlite_open_failed", "sqlite open failed", "sqlite_read_failed", "sqlite read failed":
		return "sqlite"
	case "keychain", "keychain_read_failed", "keychain read failed":
		return "keychain"
	case "access", "access_check_failed", "access check failed":
		return "access"
	default:
		return ""
	}
}

type missingTokenStore struct{}

func (missingTokenStore) SaveDeviceToken(string) error {
	return auth.ErrUnsupportedTokenStore
}

func (missingTokenStore) DeviceToken() (string, error) {
	return "", auth.ErrDeviceTokenNotFound
}

func (missingTokenStore) DeleteDeviceToken() error {
	return auth.ErrDeviceTokenNotFound
}

type configAPIURLProvider struct {
	store appsettings.Store
}

func (p configAPIURLProvider) APIBaseURL(ctx context.Context) (string, error) {
	if p.store == nil {
		return "", nil
	}
	cfg, err := p.store.Load(ctx)
	if err != nil {
		return "", err
	}
	return cfg.APIURL, nil
}

type failingConfigStore struct {
	err error
}

func (s failingConfigStore) Load(context.Context) (appsettings.Config, error) {
	return appsettings.Config{}, s.err
}

func (s failingConfigStore) Save(context.Context, appsettings.Config) error {
	return s.err
}

type failingTokenStore struct {
	err error
}

func (s failingTokenStore) SaveDeviceToken(string) error {
	return s.err
}

func (s failingTokenStore) DeviceToken() (string, error) {
	return "", s.err
}

func (s failingTokenStore) DeleteDeviceToken() error {
	return s.err
}

type failingStateStore struct {
	err error
}

func (s failingStateStore) LoadSnapshot(context.Context) (appstate.Snapshot, error) {
	return appstate.Snapshot{}, s.err
}

func (s failingStateStore) SaveBackgroundPreference(context.Context, appstate.BackgroundPreference) error {
	return s.err
}

func (s failingStateStore) AppendStatus(context.Context, appstate.StatusRecord) error {
	return s.err
}

func (s failingStateStore) ListStatusHistory(context.Context, int) ([]appstate.StatusRecord, error) {
	return nil, s.err
}

func (s failingStateStore) SaveSyncBookkeeping(context.Context, appstate.SyncBookkeeping) error {
	return s.err
}

func (s failingStateStore) SaveAccessResult(context.Context, sourceaccess.CheckResult) error {
	return s.err
}

func (s failingStateStore) LoadAccessSnapshot(context.Context) (sourceaccess.Snapshot, error) {
	return sourceaccess.Snapshot{}, s.err
}

func (s failingStateStore) LoadAccessSummaries(context.Context, int) ([]sourceaccess.Summary, error) {
	return nil, s.err
}

type failingAccessChecker struct {
	err error
}

func (c failingAccessChecker) CheckAccess(context.Context, sourceaccess.CheckRequest) (sourceaccess.CheckResult, error) {
	return sourceaccess.CheckResult{Recoverable: true}, c.err
}
