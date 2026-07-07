package manualsync

import (
	"context"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

// Command runs the desktop Manual Sync action from the app-shell boundary.
// Implementations must complete readiness gates before any scan or upload work.
type Command struct {
	Deps CommandDependencies
}

// CommandDependencies are the external seams required by the Manual Sync
// command boundary.
type CommandDependencies struct {
	Readiness      ReadinessChecker
	Coordinator    SyncCoordinator
	SourceRunner   syncengine.SourceRunner
	StatusRecorder StatusRecorder
}

// ReadinessChecker evaluates Manual Sync prerequisites without scanning local
// sources or uploading messages.
type ReadinessChecker interface {
	CheckReadiness(context.Context, Request) (ReadinessResult, error)
}

// SyncCoordinator admits a Manual Sync run and prevents overlaps.
type SyncCoordinator interface {
	StartRun(context.Context, syncengine.RunRequest) (syncengine.RunResult, error)
	Status(context.Context) (syncengine.StatusSnapshot, error)
	Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error)
}

// StatusRecorder persists sanitized Manual Sync progress and history.
type StatusRecorder interface {
	RecordProgress(context.Context, ProgressEvent) error
	RecordRunSummary(context.Context, RunSummary) error
}

// Request describes one user-initiated Manual Sync command.
type Request struct {
	APIURL       string
	DeviceToken  string
	SourceAccess AccessState
	ActiveRun    bool
}

// ReadinessResult reports whether Manual Sync may proceed.
type ReadinessResult struct {
	Ready                   bool
	Blockers                []Blocker
	RecoveryActions         []string
	SanitizedDiagnostics    []string
	CurrentWatermark        string
	SourceAccessRecoverable bool
}

// Result is the app-shell result for one Manual Sync command.
type Result struct {
	Outcome        Outcome
	VisibleStatus  string
	Progress       ProgressEvent
	History        RunSummary
	RequiresAction bool
}

// NewCommand returns a scaffold command with explicit dependencies.
func NewCommand(deps CommandDependencies) Command {
	return Command{Deps: deps}
}

// Run executes the Manual Sync command contract.
func (c Command) Run(context.Context, Request) (Result, error) {
	return Result{}, ErrNotImplemented
}

// AppleMailSourceRunner adapts production Apple Mail scan/upload behavior to
// the syncengine SourceRunner contract.
type AppleMailSourceRunner struct {
	Deps AppleMailSourceDependencies
}

// AppleMailSourceDependencies are the production seams owned by the source
// runner. Tests may replace them with fakes during implementation phases.
type AppleMailSourceDependencies struct {
	Adapter          AppleMailAdapter
	CloudSync        CloudSyncRunner
	WatermarkStore   watermark.Store
	ProgressReporter StatusRecorder
}

// AppleMailAdapter is the Apple Mail scan surface used by Manual Sync.
type AppleMailAdapter interface {
	DiscoverAndScan(context.Context, AppleMailDiscoverRequest) (AppleMailScanResult, error)
}

// AppleMailDiscoverRequest scopes default Apple Mail discovery for Manual Sync.
type AppleMailDiscoverRequest struct {
	DefaultRoot  string
	OverrideRoot string
	BatchSize    int
}

// AppleMailScanResult is the runner-facing projection of adapter scan output.
type AppleMailScanResult struct {
	Streams                     []Stream
	Diagnostics                 []string
	PeakBufferedMessages        int
	LoadedFullMailboxBeforeEmit bool
}

// CloudSyncRunner uploads normalized source-stream messages and manages cloud
// retry, verification, and durable progress.
type CloudSyncRunner interface {
	Run(context.Context, cloudsync.RunRequest) (cloudsync.RunResult, error)
}

// NewAppleMailSourceRunner returns a scaffold Apple Mail source runner.
func NewAppleMailSourceRunner(deps AppleMailSourceDependencies) AppleMailSourceRunner {
	return AppleMailSourceRunner{Deps: deps}
}

// Name identifies this source for syncengine orchestration.
func (r AppleMailSourceRunner) Name() syncengine.SourceName {
	return syncengine.SourceAppleMail
}

// RunSource executes one Apple Mail source run.
func (r AppleMailSourceRunner) RunSource(context.Context, syncengine.SourceRunRequest) (syncengine.SourceRunResult, error) {
	return syncengine.SourceRunResult{}, ErrNotImplemented
}
