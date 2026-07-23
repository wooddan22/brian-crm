package syncengine

import "time"

const (
	// DefaultInterval is the production v1 recurring sync cadence.
	DefaultInterval = 5 * time.Minute
)

// Action identifies a command or lifecycle event handled by the orchestrator.
type Action string

const (
	ActionStart           Action = "start"
	ActionStartup         Action = "startup"
	ActionWake            Action = "wake"
	ActionResume          Action = "resume"
	ActionScheduledTick   Action = "scheduled_tick"
	ActionManual          Action = "manual"
	ActionRun             Action = "run"
	ActionRunCompleted    Action = "run_completed"
	ActionStop            Action = "stop"
	ActionStatus          Action = "status"
	ActionLoadDiagnostics Action = "load_diagnostics"
	ActionSchedule        Action = "schedule"
)

// Trigger identifies the cause of one admitted global sync run.
type Trigger string

const (
	TriggerManual    Trigger = "manual"
	TriggerScheduled Trigger = "scheduled"
	TriggerStartup   Trigger = "startup"
	TriggerWake      Trigger = "wake"
)

// SourceName identifies one orchestrated local source.
type SourceName string

const (
	SourceAppleMail SourceName = "apple_mail"
	SourceIMessage  SourceName = "imessage"
)

// SourceStatus is the terminal status for one source inside a global run.
type SourceStatus string

const (
	SourceSucceeded      SourceStatus = "succeeded"
	SourcePartialFailure SourceStatus = "partial_failure"
	SourceFailed         SourceStatus = "failed"
	SourceSkipped        SourceStatus = "skipped"
	SourceCanceled       SourceStatus = "canceled"
)

// Outcome is the terminal outcome for a global sync run or rejected trigger.
type Outcome string

const (
	OutcomeSucceeded      Outcome = "full success"
	OutcomePartialFailure Outcome = "partial failure"
	OutcomeFailed         Outcome = "failure"
	OutcomeCanceled       Outcome = "cancellation"
	OutcomeSkipped        Outcome = "skipped"
	OutcomeAlreadyRunning Outcome = "already running"
	OutcomeBlocked        Outcome = "shared blocker"
)

// VisibleStatus is the compact app-facing status for command feedback.
type VisibleStatus string

const (
	VisibleAlreadyRunning VisibleStatus = "already running"
	VisibleCanceling      VisibleStatus = "canceling"
)

// RunState is the app-facing state label for a running global sync.
type RunState string

const (
	RunStateSyncing RunState = "Syncing"
)

// FailureKind distinguishes source-specific failure classes from shared blockers.
type FailureKind string

const (
	FailureReader     FailureKind = "reader"
	FailurePermission FailureKind = "permission"
	FailureUpload     FailureKind = "upload"
)

// SharedBlocker identifies a condition that prevents or stops the whole run.
type SharedBlocker string

const (
	BlockerMissingAPIURL         SharedBlocker = "missing_api_url"
	BlockerMissingToken          SharedBlocker = "missing_token"
	BlockerUnauthorized          SharedBlocker = "unauthorized"
	BlockerCorruptState          SharedBlocker = "corrupt_state"
	BlockerDependencyUnavailable SharedBlocker = "dependency_unavailable"
	BlockerCancellation          SharedBlocker = "cancellation"
)

// Scenario is the acceptance-facing projection of orchestration inputs. It is
// intentionally explicit so phase tests can script trigger, source, blocker,
// cancellation, scheduling, and diagnostics behavior without real timers or IO.
type Scenario struct {
	Action              Action
	Trigger             Trigger
	Configured          bool
	Paired              bool
	BackgroundEnabled   bool
	BackgroundPaused    bool
	PreviouslyEnabled   bool
	ActiveRun           bool
	ActiveTrigger       Trigger
	StartedAt           time.Time
	CompletedAt         time.Time
	Now                 time.Time
	LastCompletion      time.Time
	MissedIntervals     int
	Sources             []SourceScript
	SharedBlocker       SharedBlocker
	CloudResponseCode   int
	RevokedDeviceState  bool
	CancelAfterSafeWork bool
	SafeWatermarkBefore string
	ProvenSafeWatermark string
	UnfinishedWork      []string
	ActiveSource        SourceName
	History             []RunSummary
	ErrorDetails        []string
	IntervalOverride    time.Duration
	InternalOverride    bool
}

// OutcomeRecord is the acceptance-facing projection of observable orchestration
// effects. Implementations must populate only sanitized diagnostic fields.
type OutcomeRecord struct {
	BackgroundEnabled                bool
	RunStarts                        int
	CatchUpRuns                      int
	QueuedRuns                       int
	Trigger                          Trigger
	ScheduledAfter                   time.Time
	ScheduledInterval                time.Duration
	Rejected                         bool
	VisibleStatus                    VisibleStatus
	MailScans                        int
	IMessageScans                    int
	Uploads                          int
	SourceOrder                      []SourceName
	IMessageStartedAfterMailFinished bool
	OverallOutcome                   Outcome
	SourceSummaries                  []SourceSummary
	FutureScheduledPaused            bool
	UserActionRequired               bool
	CancellationRequested            bool
	DurableWatermark                 string
	RetryEligibleWork                []string
	Status                           StatusSnapshot
	Diagnostics                      DiagnosticsSnapshot
	Logs                             []string
	UIStrings                        []string
	PersistedSummaries               []string
	OverlappedWatermarkWork          bool
}

// AllDiagnosticSurfaces returns every diagnostic string surfaced by an outcome.
func (o OutcomeRecord) AllDiagnosticSurfaces() []string {
	surfaces := make([]string, 0, len(o.Logs)+len(o.UIStrings)+len(o.PersistedSummaries)+len(o.SourceSummaries)+1)
	surfaces = append(surfaces, o.Status.LatestError)
	surfaces = append(surfaces, o.Logs...)
	surfaces = append(surfaces, o.UIStrings...)
	surfaces = append(surfaces, o.PersistedSummaries...)
	for _, summary := range o.SourceSummaries {
		surfaces = append(surfaces, summary.Diagnostic)
	}
	return surfaces
}

// SourceScript describes one fake source outcome for deterministic tests.
type SourceScript struct {
	Name       SourceName
	Status     SourceStatus
	Failure    FailureKind
	Diagnostic string
}

// SourceSummary is the persisted and app-visible terminal status for one source.
type SourceSummary struct {
	Name       SourceName
	Status     SourceStatus
	Diagnostic string
}

// RunSummary is the support-history view for one completed global run.
type RunSummary struct {
	ID      string
	Outcome Outcome
	Sources []SourceSummary
}

// StatusSnapshot is the app-visible state while a global run is active.
type StatusSnapshot struct {
	State        RunState
	Trigger      Trigger
	StartedAt    time.Time
	ActiveSource SourceName
	Attempted    int
	Created      int
	Duplicate    int
	Invalid      int
	Quarantined  int
	Errors       int
	LatestError  string
	Sources      []SourceSummary
}

// DiagnosticsSnapshot is the bounded support-diagnostics view.
type DiagnosticsSnapshot struct {
	Status StatusSnapshot
	Latest RunSummary
	Runs   []RunSummary
}
