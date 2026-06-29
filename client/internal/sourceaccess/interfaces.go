package sourceaccess

import (
	"context"
	"time"
)

// Runner drives one feature scenario through the production seams used by the
// acceptance tests.
type Runner interface {
	RunScenario(context.Context, Scenario) (Outcome, error)
}

// Checker probes all configured local sources and returns evidence-based
// per-source access states without extracting or uploading messages.
type Checker interface {
	CheckAccess(context.Context, CheckRequest) (CheckResult, error)
}

// CheckRequest describes why an access check is being run and the previous
// source states available to the app.
type CheckRequest struct {
	Reason         Action
	PreviousStates map[SourceName]AccessState
	Now            time.Time
}

// CheckResult is the source-access result consumed by persistence, sync gating,
// and UI projection.
type CheckResult struct {
	States      map[SourceName]AccessState
	Probes      map[SourceName]ProbeResult
	CheckedAt   time.Time
	Elapsed     time.Duration
	Recoverable bool
}

// Store persists latest per-source state and a bounded access-check history.
type Store interface {
	SaveAccessResult(context.Context, CheckResult) error
	LoadAccessSnapshot(context.Context) (Snapshot, error)
	LoadAccessSummaries(context.Context, int) ([]Summary, error)
}

// Snapshot is the durable source-access state loaded at app startup and for
// support diagnostics.
type Snapshot struct {
	LatestStates        map[SourceName]AccessState
	LastSuccessfulCheck map[SourceName]time.Time
	Summaries           []Summary
}

// SettingsOpener opens the macOS Full Disk Access pane when supported or
// returns fallback instructions when it cannot.
type SettingsOpener interface {
	OpenFullDiskAccessSettings(context.Context) (SettingsOpenResult, error)
}

// SettingsOpenResult describes the observable result of a System Settings
// recovery action without claiming that permissions were changed.
type SettingsOpenResult struct {
	OpenedPane                  bool
	FallbackInstructionsShown   bool
	AttemptedPermissionMutation bool
	DeepLinkURL                 string
	FailureCategory             string
}

// SyncGate decides which sources may run after access checks complete.
type SyncGate interface {
	GateSync(context.Context, SyncGateRequest) (SyncGateResult, error)
}

// SyncGateRequest contains the trigger and source states needed before manual
// or scheduled sync work is admitted.
type SyncGateRequest struct {
	Action       Action
	SourceOrder  []SourceName
	SourceStates map[SourceName]AccessState
	Stale        bool
}

// SyncGateResult exposes ready sources, skipped sources, and top-level status
// without doing message extraction itself.
type SyncGateResult struct {
	CheckBeforeSync bool
	ReadySources    []SourceName
	SkippedSources  map[SourceName]string
	TopLevelStatus  string
}

// Projector maps source-access state into the presenter/Wails-facing checklist,
// actions, copy, diagnostics, and accessibility labels.
type Projector interface {
	Project(context.Context, ProjectRequest) (Outcome, error)
}

// ProjectRequest contains the state needed to render source-access UX.
type ProjectRequest struct {
	Configured                bool
	Paired                    bool
	FirstSync                 bool
	States                    map[SourceName]AccessState
	Diagnostics               string
	SettingsOpen              SettingsOpenResult
	Recoverable               bool
	RestartGuidance           bool
	VisibleStatusUpdatedAt    time.Time
	VisibleUpdateLatency      time.Duration
	LastSuccessfulAccessCheck map[SourceName]time.Time
	PersistedLatestStates     map[SourceName]AccessState
}
