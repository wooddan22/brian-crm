package manualsync

import (
	"context"
	"regexp"
	"strings"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

var manualSyncPathPattern = regexp.MustCompile(`(?:/Users/[^ \n\r\t]+|[A-Za-z]:\\[^ \n\r\t]+)`)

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
	APIURL           string
	DeviceToken      string
	SourceAccess     AccessState
	ActiveRun        bool
	CurrentWatermark string
	DiagnosticInputs []string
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
	Status                  Status
	Outcome                 Outcome
	VisibleStatus           string
	Progress                ProgressEvent
	History                 RunSummary
	RequiresAction          bool
	Blockers                []Blocker
	RecoveryActions         []string
	SanitizedDiagnostics    []string
	CurrentWatermark        string
	RunStarted              bool
	Rejected                bool
	SourceAccessRecoverable bool
}

// NewCommand returns a scaffold command with explicit dependencies.
func NewCommand(deps CommandDependencies) Command {
	return Command{Deps: deps}
}

// Run executes the Manual Sync command contract.
func (c Command) Run(ctx context.Context, req Request) (Result, error) {
	checker := c.Deps.Readiness
	if checker == nil {
		checker = DefaultReadinessChecker{}
	}
	readiness, err := checker.CheckReadiness(ctx, req)
	if err != nil {
		return Result{}, err
	}
	if !readiness.Ready {
		status := StatusBlocked
		visible := "Manual Sync blocked"
		if containsBlocker(readiness.Blockers, BlockerActiveRun) {
			status = StatusAlreadyRunning
			visible = "Manual Sync already running"
		} else if readiness.SourceAccessRecoverable {
			status = StatusSourceAccessRecovery
			visible = "Apple Mail access needs attention"
		}
		return Result{
			Status:                  status,
			VisibleStatus:           visible,
			Blockers:                append([]Blocker(nil), readiness.Blockers...),
			RecoveryActions:         append([]string(nil), readiness.RecoveryActions...),
			SanitizedDiagnostics:    append([]string(nil), readiness.SanitizedDiagnostics...),
			CurrentWatermark:        readiness.CurrentWatermark,
			Rejected:                true,
			RequiresAction:          readiness.SourceAccessRecoverable,
			SourceAccessRecoverable: readiness.SourceAccessRecoverable,
		}, nil
	}
	if c.Deps.Coordinator == nil {
		return Result{}, ErrNotImplemented
	}
	if c.Deps.SourceRunner == nil {
		return Result{}, ErrNotImplemented
	}
	runReq := syncengine.RunRequest{
		Trigger: syncengine.TriggerManual,
	}
	runReq.Sources = []syncengine.SourceRunner{c.Deps.SourceRunner}
	run, err := c.Deps.Coordinator.StartRun(ctx, runReq)
	if err != nil {
		return Result{}, err
	}
	if run.Rejected || run.Outcome == syncengine.OutcomeAlreadyRunning {
		return Result{
			Status:           StatusAlreadyRunning,
			VisibleStatus:    string(syncengine.VisibleAlreadyRunning),
			Blockers:         []Blocker{BlockerActiveRun},
			CurrentWatermark: readiness.CurrentWatermark,
			Rejected:         true,
		}, nil
	}
	watermark := run.DurableWatermark
	if watermark == "" {
		watermark = readiness.CurrentWatermark
	}
	return Result{
		Status:           StatusAccepted,
		Outcome:          OutcomeSucceeded,
		VisibleStatus:    "Manual Sync accepted",
		CurrentWatermark: watermark,
		RunStarted:       true,
		RequiresAction:   run.RequiresUserAction,
	}, nil
}

// DefaultReadinessChecker evaluates command-local readiness without invoking
// source runners, local scans, or cloud upload work.
type DefaultReadinessChecker struct{}

func (DefaultReadinessChecker) CheckReadiness(_ context.Context, req Request) (ReadinessResult, error) {
	result := ReadinessResult{Ready: true, CurrentWatermark: req.CurrentWatermark}
	if strings.TrimSpace(req.APIURL) == "" {
		result.Blockers = append(result.Blockers, BlockerMissingAPIURL)
	}
	if strings.TrimSpace(req.DeviceToken) == "" {
		result.Blockers = append(result.Blockers, BlockerMissingPairingToken)
	}
	if req.SourceAccess != AccessReady {
		result.Blockers = append(result.Blockers, BlockerSourceAccess)
		result.SourceAccessRecoverable = true
		result.RecoveryActions = recoveryActionsFor(req.SourceAccess)
		result.SanitizedDiagnostics = append(result.SanitizedDiagnostics, sourceAccessDiagnosticFor(req.SourceAccess))
		for _, diagnostic := range req.DiagnosticInputs {
			sanitized := sanitizeDiagnostic(diagnostic, req.DeviceToken)
			if sanitized != "" {
				result.SanitizedDiagnostics = append(result.SanitizedDiagnostics, sanitized)
			}
		}
	}
	if req.ActiveRun {
		result.Blockers = append(result.Blockers, BlockerActiveRun)
	}
	if len(result.Blockers) > 0 {
		result.Ready = false
	}
	return result, nil
}

func recoveryActionsFor(access AccessState) []string {
	switch access {
	case AccessUnsupportedLayout:
		return []string{"Review Apple Mail source support guidance", "Retry after Apple Mail finishes updating"}
	default:
		return []string{"Open Full Disk Access settings", "Grant access to the Brian CRM desktop app", "Retry Manual Sync"}
	}
}

func sourceAccessDiagnosticFor(access AccessState) string {
	switch access {
	case AccessUnsupportedLayout:
		return "Apple Mail source layout is unsupported"
	case AccessMissingFullDiskAccess:
		return "Apple Mail requires Full Disk Access"
	default:
		return "Apple Mail source access is not ready"
	}
}

func sanitizeDiagnostic(input string, deviceToken string) string {
	sanitized := strings.TrimSpace(input)
	if sanitized == "" {
		return ""
	}
	sanitized = regexp.MustCompile(`(?i)Authorization:\s*Bearer\s+[A-Za-z0-9._~+/=-]+`).ReplaceAllString(sanitized, "[redacted-authorization]")
	if deviceToken != "" {
		sanitized = strings.ReplaceAll(sanitized, deviceToken, "[redacted-token]")
	}
	sanitized = manualSyncPathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	sanitized = strings.ReplaceAll(sanitized, "Envelope Index.sqlite", "[redacted-file]")
	return sanitized
}

func containsBlocker(blockers []Blocker, want Blocker) bool {
	for _, blocker := range blockers {
		if blocker == want {
			return true
		}
	}
	return false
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
	APIURLProvider   APIURLProvider
	TokenProvider    cloudsync.TokenProvider
	WatermarkStore   watermark.Store
	ProgressReporter StatusRecorder
}

// APIURLProvider supplies the configured cloud API URL at run time.
type APIURLProvider interface {
	APIBaseURL(context.Context) (string, error)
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
