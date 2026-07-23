package wailsshell

import "salesdeal/client/internal/manualsync"

// Action identifies a Wails shell acceptance or harness scenario.
type Action string

const (
	ActionDev             Action = "wails_dev"
	ActionBuild           Action = "wails_build"
	ActionStartup         Action = "startup"
	ActionUtilityAction   Action = "utility_action"
	ActionManualSync      Action = "manual_sync"
	ActionRenderFirstView Action = "render_first_view"
	ActionFailureStartup  Action = "failure_startup"
	ActionDiagnostics     Action = "diagnostics"
)

// Scenario is the acceptance-visible request used to exercise the desktop
// shell without coupling tests to Wails internals or React component internals.
type Scenario struct {
	Action               Action
	DesktopRoot          string
	NoAPIURLConfigured   bool
	UtilityAction        string
	ForcedStartupError   string
	SensitiveValues      []string
	SubmittedPairingCode string
	DeviceToken          string
}

// Outcome is the observable desktop-shell result used by acceptance tests.
// Surfaces in this type must be sanitized before they are returned.
type Outcome struct {
	CommandStarted              bool
	CommandExitedCleanly        bool
	PrerequisiteSkipped         bool
	PrerequisiteReason          string
	AppWindowOpened             bool
	MacOSAppBundlePath          string
	RenderedTexts               []string
	RenderedControls            []string
	RenderedStatuses            []string
	RenderedDiagnostics         string
	RenderedErrors              []string
	PresenterDelegations        []string
	DirectUtilityActions        []string
	ManualSyncVisible           bool
	ManualSyncPlaceholder       bool
	ManualSyncStatus            string
	ManualSyncOutcome           string
	ManualSyncRejected          bool
	ManualSyncRequiresAction    bool
	ManualSyncProgressStatus    string
	ManualSyncProgressAttempted int
	ManualSyncLatestError       string
	ScanWork                    int
	ExtractWork                 int
	UploadWork                  int
	ScheduledSyncWork           int
	CompactUtilityLayout        bool
	CRMExperienceShown          bool
	NavigationTargets           []string
	Crashed                     bool
	BlankWindow                 bool
	RecoverableStatusShown      bool
	ControlsRemainUsable        bool
}

// ManualSyncResult is the Wails-visible Manual Sync command result.
type ManualSyncResult = manualsync.Result

// FrontendInspection reports desktop frontend source-scope findings.
type FrontendInspection struct {
	SourceFiles         []string
	ForbiddenReferences []ForbiddenReference
	RequiredControls    []string
	CompactUtilityScope bool
}

// ForbiddenReference identifies a desktop frontend source reference that would
// pull the native app outside the local sync utility scope.
type ForbiddenReference struct {
	Path  string
	Value string
}
