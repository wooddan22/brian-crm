package syncengine

import (
	"context"
	"time"
)

// Clock supplies deterministic orchestration time for tests and production.
type Clock interface {
	Now() time.Time
}

// BackgroundPreferenceStore persists whether recurring background sync is
// enabled without deciding when a run starts.
type BackgroundPreferenceStore interface {
	LoadBackgroundEnabled(context.Context) (bool, error)
	SaveBackgroundEnabled(context.Context, bool) error
}

// TokenState reports whether the app has device credentials available for sync.
type TokenState interface {
	HasDeviceToken(context.Context) (bool, error)
}

// ConfigState reports whether required non-secret sync configuration exists.
type ConfigState interface {
	HasAPIBaseURL(context.Context) (bool, error)
}

// CoordinatorDependencies groups the external seams used by the coordinator.
type CoordinatorDependencies struct {
	Clock                 Clock
	BackgroundStore       BackgroundPreferenceStore
	ConfigState           ConfigState
	TokenState            TokenState
	Scheduler             Scheduler
	Sources               []SourceRunner
	StatusStore           StatusStore
	DiagnosticSanitizer   DiagnosticSanitizer
	InternalInterval      time.Duration
	AllowIntervalOverride bool
}

// Coordinator owns global run admission, trigger handling, source sequencing,
// cancellation, and status recording.
type Coordinator struct {
	deps CoordinatorDependencies
}

// NewCoordinator constructs the orchestration facade around explicit seams.
func NewCoordinator(deps CoordinatorDependencies) *Coordinator {
	return &Coordinator{deps: deps}
}

// HandleAction applies one app command or lifecycle event and returns the
// observable orchestration outcome. Until implemented, it fails loudly.
func (c *Coordinator) HandleAction(context.Context, Scenario) (OutcomeRecord, error) {
	return OutcomeRecord{}, ErrNotImplemented
}

// StartRun admits one global run for the requested trigger or reports an
// already-running/skipped outcome before source or upload side effects occur.
func (c *Coordinator) StartRun(context.Context, RunRequest) (RunResult, error) {
	return RunResult{}, ErrNotImplemented
}

// Stop disables future scheduled runs and asks any active global run to cancel
// gracefully.
func (c *Coordinator) Stop(context.Context) (OutcomeRecord, error) {
	return OutcomeRecord{}, ErrNotImplemented
}

// Status returns the latest sanitized active-run snapshot.
func (c *Coordinator) Status(context.Context) (StatusSnapshot, error) {
	return StatusSnapshot{}, ErrNotImplemented
}

// Diagnostics returns the latest status and bounded support history.
func (c *Coordinator) Diagnostics(context.Context) (DiagnosticsSnapshot, error) {
	return DiagnosticsSnapshot{}, ErrNotImplemented
}

// RunRequest describes one requested global sync run.
type RunRequest struct {
	Trigger Trigger
	Now     time.Time
	Sources []SourceRunner
}

// RunResult is the coordinator-facing terminal result for one global sync run.
type RunResult struct {
	Outcome            Outcome
	Trigger            Trigger
	StartedAt          time.Time
	FinishedAt         time.Time
	SourceSummaries    []SourceSummary
	RequiresUserAction bool
	RetryEligibleWork  []string
}
