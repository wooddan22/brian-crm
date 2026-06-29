package sourceaccess

import "time"

// SourceName identifies one local macOS data source whose access is checked
// independently from every other source.
type SourceName string

const (
	SourceAppleMail SourceName = "Apple Mail"
	SourceMessages  SourceName = "Messages"
)

// AccessState is the evidence-based state exposed for one local source.
type AccessState string

const (
	StateNotChecked              AccessState = "Not checked"
	StateChecking                AccessState = "Checking"
	StateReady                   AccessState = "Ready"
	StateNeedsFullDiskAccess     AccessState = "Needs Full Disk Access"
	StateSourceDataUnavailable   AccessState = "Source data unavailable"
	StateUnsupportedSourceLayout AccessState = "Unsupported source layout"
	StateTemporarilyUnavailable  AccessState = "Temporarily unavailable"
	StateError                   AccessState = "Error"
)

// Action identifies the app event or user command being exercised by the
// acceptance harness.
type Action string

const (
	ActionStartup          Action = "startup"
	ActionBeforeManualSync Action = "before_manual_sync"
	ActionBeforeScheduled  Action = "before_scheduled_sync"
	ActionForeground       Action = "foreground"
	ActionRetry            Action = "retry"
	ActionRenderChecklist  Action = "render_checklist"
	ActionCheckAccess      Action = "check_access"
	ActionRenderSource     Action = "render_source"
	ActionOpenSettings     Action = "open_settings"
	ActionRunSync          Action = "run_sync"
	ActionDiagnostics      Action = "diagnostics"
	ActionAccessCheck      Action = "access_check"
	ActionHandleFailure    Action = "handle_failure"
)

// ProbeResult captures metadata-only evidence from a read-only source probe.
// Message content, row data, and private filesystem paths must not be included.
type ProbeResult struct {
	State                  AccessState
	CanOpenReadOnly        bool
	RequiredSchemaPresent  bool
	SourceDataPresent      bool
	TransientFailure       bool
	UnexpectedFailure      bool
	ReadOnlyOpenAttempted  bool
	GlobalPermissionClaim  bool
	ScannedRows            int
	CountedRows            int
	ExtractedRows          int
	DisplayedContentRows   int
	UploadedRows           int
	ModifiedSourceDatabase bool
	FailureCategory        string
	ExpectedPathCategory   string
	Diagnostics            []string
}

// Scenario is the acceptance-facing input used to drive access checks, UI
// projection, System Settings recovery, diagnostics, and pre-sync gating.
type Scenario struct {
	Action                     Action
	Configured                 bool
	Paired                     bool
	FirstSync                  bool
	StaleAccessState           bool
	ReturnedToForeground       bool
	MacSupportsSettingsPane    bool
	ForcedFailure              string
	Now                        time.Time
	Elapsed                    time.Duration
	ExistingSummaries          int
	SourceStates               map[SourceName]AccessState
	ProbeResults               map[SourceName]ProbeResult
	SensitiveValues            []string
	SystemSettingsOpenFailures []string
	LocalPersistenceFailures   []string
}

// Summary is the durable, sanitized record for one access check outcome.
type Summary struct {
	Source               SourceName
	State                AccessState
	CheckedAt            time.Time
	FailureCategory      string
	ExpectedPathCategory string
}

// Outcome is the acceptance-facing projection of all observable feature
// effects. Implementations must populate it without leaking private content.
type Outcome struct {
	SourceStates                  map[SourceName]AccessState
	ProbeResults                  map[SourceName]ProbeResult
	VisibleCopy                   map[SourceName][]string
	SourceActions                 map[SourceName][]string
	TopLevelStatus                string
	CheckStarted                  bool
	CheckFinished                 bool
	CheckBeforeSync               bool
	CheckBeforePairing            bool
	ChecklistShown                bool
	NetworkCalls                  int
	CloudConfigRequired           bool
	ExtractionWork                int
	UploadWork                    int
	SyncedSources                 []SourceName
	SkippedSources                map[SourceName]string
	SettingsPaneOpened            bool
	FallbackInstructionsShown     bool
	RestartGuidanceShown          bool
	RecoverableErrorShown         bool
	Crashed                       bool
	VisibleStatusUpdatedAt        time.Time
	VisibleUpdateLatency          time.Duration
	LastSuccessfulAccessCheckTime map[SourceName]time.Time
	PersistedLatestStates         map[SourceName]AccessState
	PersistedAccessCheckSummaries []Summary
	Diagnostics                   string
	AccessibilityLabels           []string
}

// Elapsed returns the app-observed latency for status updates.
func (outcome Outcome) Elapsed() time.Duration {
	return outcome.VisibleUpdateLatency
}
