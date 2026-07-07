package syncengine

import (
	"context"
	"errors"
	"strings"
	"sync"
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
	deps        CoordinatorDependencies
	statusStore StatusStore
	sanitizer   DiagnosticSanitizer
	mu          sync.Mutex
	run         *activeRun
}

// NewCoordinator constructs the orchestration facade around explicit seams.
func NewCoordinator(deps CoordinatorDependencies) *Coordinator {
	statusStore := deps.StatusStore
	if statusStore == nil {
		statusStore = &MemoryStatusStore{}
	}
	sanitizer := deps.DiagnosticSanitizer
	if sanitizer == nil {
		sanitizer = Redactor{}
	}
	return &Coordinator{
		deps:        deps,
		statusStore: statusStore,
		sanitizer:   sanitizer,
	}
}

// HandleAction applies one app command or lifecycle event and returns the
// observable orchestration outcome.
func (c *Coordinator) HandleAction(ctx context.Context, scenario Scenario) (OutcomeRecord, error) {
	if !isSchedulableAction(scenario.Action) {
		return OutcomeRecord{}, ErrNotImplemented
	}

	if scenario.ActiveRun {
		c.ensureActiveRun(scenario)
	}
	if scenario.Action == ActionStatus {
		status, err := c.Status(ctx)
		if err != nil {
			return OutcomeRecord{}, err
		}
		outcome := OutcomeRecord{Status: status}
		c.attachScenarioDiagnostics(&outcome, scenario.ErrorDetails)
		return outcome, nil
	}
	if scenario.Action == ActionLoadDiagnostics {
		if err := c.seedDiagnosticsHistory(ctx, scenario.History); err != nil {
			return OutcomeRecord{}, err
		}
		diagnostics, err := c.Diagnostics(ctx)
		if err != nil {
			return OutcomeRecord{}, err
		}
		outcome := OutcomeRecord{Diagnostics: diagnostics}
		c.attachScenarioDiagnostics(&outcome, scenario.ErrorDetails)
		return outcome, nil
	}
	if scenario.Action == ActionStop {
		return c.Stop(ctx)
	}

	var counters sourceCounters
	if isSchedulerAction(scenario.Action) {
		scheduler := c.schedulerForScenario(scenario, &counters)
		result, err := c.handleSchedulerAction(ctx, scheduler, scenario)
		if err != nil {
			return OutcomeRecord{}, err
		}
		outcome := scheduleOutcomeRecord(result, counters, scenario)
		c.attachScenarioDiagnostics(&outcome, scenario.ErrorDetails)
		return outcome, nil
	}

	result, err := c.StartRun(ctx, RunRequest{
		Trigger:            triggerForScenario(scenario),
		Now:                scenarioTime(scenario, c.now()),
		Sources:            sourceRunnersForScenario(scenario, &counters),
		SharedBlocker:      scenario.SharedBlocker,
		CloudResponseCode:  scenario.CloudResponseCode,
		RevokedDeviceState: scenario.RevokedDeviceState,
	})
	if err != nil {
		return OutcomeRecord{}, err
	}

	outcome := OutcomeRecord{
		Trigger:                          result.Trigger,
		Rejected:                         result.Rejected,
		VisibleStatus:                    result.VisibleStatus,
		MailScans:                        counters.mailScans,
		IMessageScans:                    counters.imessageScans,
		Uploads:                          counters.uploads,
		OverallOutcome:                   result.Outcome,
		SourceSummaries:                  result.SourceSummaries,
		SourceOrder:                      sourceOrderFromSummaries(result.SourceSummaries),
		IMessageStartedAfterMailFinished: imessageStartedAfterMailFinished(result.SourceSummaries),
		FutureScheduledPaused:            result.FutureScheduledPaused,
		UserActionRequired:               result.RequiresUserAction,
		DurableWatermark:                 result.DurableWatermark,
		RetryEligibleWork:                append([]string(nil), result.RetryEligibleWork...),
		Status:                           result.Status,
	}
	c.attachScenarioDiagnostics(&outcome, scenario.ErrorDetails)
	if result.SharedBlocker == BlockerCancellation {
		outcome.CancellationRequested = true
	}
	if !result.Rejected {
		outcome.RunStarts = 1
	}
	if result.Rejected && len(scenario.UnfinishedWork) > 0 {
		outcome.RetryEligibleWork = append([]string(nil), scenario.UnfinishedWork...)
	}
	if result.Rejected && scenario.Action == ActionScheduledTick {
		outcome.OverallOutcome = OutcomeSkipped
	}
	return outcome, nil
}

// StartRun admits one global run for the requested trigger or reports an
// already-running/skipped outcome before source or upload side effects occur.
func (c *Coordinator) StartRun(ctx context.Context, req RunRequest) (RunResult, error) {
	startedAt := req.Now
	if startedAt.IsZero() {
		startedAt = c.now()
	}
	status := StatusSnapshot{
		State:     RunStateSyncing,
		Trigger:   req.Trigger,
		StartedAt: startedAt,
	}

	c.mu.Lock()
	if c.run != nil {
		activeStatus := c.run.status
		c.mu.Unlock()
		return RunResult{
			Outcome:       OutcomeAlreadyRunning,
			Trigger:       req.Trigger,
			StartedAt:     activeStatus.StartedAt,
			Rejected:      true,
			VisibleStatus: VisibleAlreadyRunning,
			Status:        c.sanitizeStatus(activeStatus),
		}, nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	c.run = &activeRun{status: status, cancel: cancel}
	c.mu.Unlock()
	defer cancel()
	if err := c.saveStatus(ctx, status); err != nil {
		c.clearActiveRun(startedAt, req.Trigger)
		return RunResult{}, err
	}

	result := RunResult{
		Outcome:   OutcomeSucceeded,
		Trigger:   req.Trigger,
		StartedAt: startedAt,
		Status:    status,
	}
	defer func() {
		c.mu.Lock()
		if c.run != nil && c.run.status.StartedAt.Equal(startedAt) && c.run.status.Trigger == req.Trigger {
			c.run = nil
		}
		c.mu.Unlock()
	}()

	if blocker, requiresUserAction, err := c.initialSharedBlocker(ctx, req); err != nil {
		return RunResult{}, err
	} else if blocker != "" {
		result.SharedBlocker = blocker
		result.RequiresUserAction = requiresUserAction
		if err := c.applyBlockerSideEffects(ctx, &result); err != nil {
			return RunResult{}, err
		}
		if err := c.finishRun(ctx, &result); err != nil {
			return RunResult{}, err
		}
		return result, nil
	}

	for _, source := range c.sourcesForRun(req.Sources) {
		if runCtx.Err() != nil {
			result.SharedBlocker = BlockerCancellation
			result.Outcome = OutcomeCanceled
			result.FinishedAt = c.now()
			if err := c.finishRun(ctx, &result); err != nil {
				return RunResult{}, err
			}
			return result, nil
		}
		result.Status.ActiveSource = source.Name()
		if err := c.setActiveSource(ctx, result.Status); err != nil {
			return RunResult{}, err
		}
		sourceResult, err := source.RunSource(runCtx, SourceRunRequest{Trigger: req.Trigger})
		sourceCanceled := errors.Is(err, context.Canceled) || runCtx.Err() != nil
		if err != nil && !sourceCanceled {
			sourceResult.Summary = SourceSummary{
				Name:       source.Name(),
				Status:     SourceFailed,
				Diagnostic: err.Error(),
			}
		}
		summary := normalizeSourceSummary(source.Name(), sourceResult.Summary)
		if sourceCanceled && summary.Status != SourceCanceled {
			summary.Status = SourceCanceled
			summary.Diagnostic = ""
		}
		summary = c.sanitizeSourceSummary(summary)
		result.SourceSummaries = append(result.SourceSummaries, summary)
		accumulateSourceCounters(&result.Status, sourceResult, summary)
		if err := c.saveActiveStatus(ctx, result.Status); err != nil {
			return RunResult{}, err
		}
		if sourceResult.RequiresUserAction {
			result.RequiresUserAction = true
		}
		if sourceResult.DurableWatermark != "" {
			result.DurableWatermark = sourceResult.DurableWatermark
		}
		result.RetryEligibleWork = append(result.RetryEligibleWork, sourceResult.RetryEligibleWork...)
		if sourceResult.SharedBlocker != "" {
			result.SharedBlocker = sourceResult.SharedBlocker
			if sourceResult.SharedBlocker == BlockerUnauthorized {
				result.RequiresUserAction = true
			}
			if err := c.applyBlockerSideEffects(ctx, &result); err != nil {
				return RunResult{}, err
			}
			if err := c.finishRun(ctx, &result); err != nil {
				return RunResult{}, err
			}
			return result, nil
		}
		if sourceCanceled || summary.Status == SourceCanceled {
			result.SharedBlocker = BlockerCancellation
			result.Outcome = OutcomeCanceled
			result.FinishedAt = c.now()
			if err := c.finishRun(ctx, &result); err != nil {
				return RunResult{}, err
			}
			return result, nil
		}
	}

	result.Outcome = aggregateOutcome(result.SourceSummaries)
	result.FinishedAt = c.now()
	if err := c.finishRun(ctx, &result); err != nil {
		return RunResult{}, err
	}
	return result, nil
}

// Stop disables future scheduled runs and asks any active global run to cancel
// gracefully.
func (c *Coordinator) Stop(ctx context.Context) (OutcomeRecord, error) {
	if err := c.disableFutureScheduledSync(ctx); err != nil {
		return OutcomeRecord{}, err
	}

	c.mu.Lock()
	active := c.run
	var status StatusSnapshot
	var cancel context.CancelFunc
	if active != nil {
		status = active.status
		cancel = active.cancel
	}
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	return OutcomeRecord{
		FutureScheduledPaused: true,
		CancellationRequested: cancel != nil,
		VisibleStatus:         VisibleCanceling,
		OverallOutcome:        OutcomeCanceled,
		Status:                c.sanitizeStatus(status),
	}, nil
}

// Status returns the latest sanitized active-run snapshot.
func (c *Coordinator) Status(ctx context.Context) (StatusSnapshot, error) {
	c.mu.Lock()
	if c.run != nil {
		status := c.sanitizeStatus(c.run.status)
		c.mu.Unlock()
		return status, nil
	}
	c.mu.Unlock()

	diagnostics, err := c.statusStore.LoadDiagnostics(ctx, 1)
	if err != nil {
		return StatusSnapshot{}, err
	}
	return c.sanitizeStatus(diagnostics.Status), nil
}

// Diagnostics returns the latest status and bounded support history.
func (c *Coordinator) Diagnostics(ctx context.Context) (DiagnosticsSnapshot, error) {
	diagnostics, err := c.statusStore.LoadDiagnostics(ctx, 50)
	if err != nil {
		return DiagnosticsSnapshot{}, err
	}
	diagnostics.Status = c.sanitizeStatus(diagnostics.Status)
	diagnostics.Latest = c.sanitizeRunSummary(diagnostics.Latest)
	diagnostics.Runs = c.sanitizeRunSummaries(diagnostics.Runs)
	return diagnostics, nil
}

type activeRun struct {
	status StatusSnapshot
	cancel context.CancelFunc
}

// RunRequest describes one requested global sync run.
type RunRequest struct {
	Trigger            Trigger
	Now                time.Time
	Sources            []SourceRunner
	SharedBlocker      SharedBlocker
	CloudResponseCode  int
	RevokedDeviceState bool
}

// RunResult is the coordinator-facing terminal result for one global sync run.
type RunResult struct {
	Outcome               Outcome
	Trigger               Trigger
	StartedAt             time.Time
	FinishedAt            time.Time
	SourceSummaries       []SourceSummary
	SharedBlocker         SharedBlocker
	RequiresUserAction    bool
	FutureScheduledPaused bool
	DurableWatermark      string
	RetryEligibleWork     []string
	Rejected              bool
	VisibleStatus         VisibleStatus
	Status                StatusSnapshot
}

func triggerForAction(action Action) Trigger {
	switch action {
	case ActionManual:
		return TriggerManual
	case ActionStartup:
		return TriggerStartup
	case ActionWake, ActionResume:
		return TriggerWake
	case ActionStart, ActionScheduledTick, ActionRunCompleted, ActionSchedule:
		return TriggerScheduled
	default:
		return TriggerScheduled
	}
}

func triggerForScenario(scenario Scenario) Trigger {
	if scenario.Trigger != "" {
		return scenario.Trigger
	}
	return triggerForAction(scenario.Action)
}

func (c *Coordinator) schedulerForScenario(scenario Scenario, counters *sourceCounters) Scheduler {
	if c.deps.Scheduler != nil {
		return c.deps.Scheduler
	}

	var store BackgroundPreferenceStore = c.deps.BackgroundStore
	if store == nil {
		store = &scenarioBackgroundPreferenceStore{
			enabled: scenario.BackgroundEnabled || scenario.PreviouslyEnabled || scenario.ActiveRun,
		}
	}
	interval := scenario.IntervalOverride
	allowOverride := scenario.InternalOverride
	if interval == 0 && c.deps.InternalInterval > 0 {
		interval = c.deps.InternalInterval
		allowOverride = c.deps.AllowIntervalOverride
	}

	return &CompletionScheduler{
		Interval:              interval,
		AllowIntervalOverride: allowOverride,
		BackgroundStore:       store,
		StartRun: func(ctx context.Context, req RunRequest) (RunResult, error) {
			now := req.Now
			if now.IsZero() {
				now = scenarioTime(scenario, c.now())
			}
			return c.StartRun(ctx, RunRequest{
				Trigger:            req.Trigger,
				Now:                now,
				Sources:            sourceRunnersForScenario(scenario, counters),
				SharedBlocker:      scenario.SharedBlocker,
				CloudResponseCode:  scenario.CloudResponseCode,
				RevokedDeviceState: scenario.RevokedDeviceState,
			})
		},
	}
}

func (c *Coordinator) handleSchedulerAction(ctx context.Context, scheduler Scheduler, scenario Scenario) (ScheduleResult, error) {
	now := scenarioTime(scenario, c.now())
	switch scenario.Action {
	case ActionStart:
		return scheduler.StartBackground(ctx, now)
	case ActionStartup:
		return scheduler.OnStartup(ctx, now)
	case ActionWake, ActionResume:
		return scheduler.OnWakeOrResume(ctx, now)
	case ActionScheduledTick:
		return scheduler.OnScheduledTick(ctx, now)
	case ActionRunCompleted:
		completedAt := scenario.CompletedAt
		if completedAt.IsZero() {
			completedAt = now
		}
		return scheduler.OnRunCompleted(ctx, completedAt)
	case ActionSchedule:
		return scheduler.OnRunCompleted(ctx, now)
	default:
		return ScheduleResult{}, ErrNotImplemented
	}
}

func scheduleOutcomeRecord(result ScheduleResult, counters sourceCounters, scenario Scenario) OutcomeRecord {
	outcome := OutcomeRecord{
		BackgroundEnabled:     result.BackgroundEnabled,
		QueuedRuns:            result.QueuedRuns,
		Trigger:               result.Trigger,
		ScheduledAfter:        result.NextRunAt,
		ScheduledInterval:     result.Interval,
		Rejected:              result.Rejected,
		VisibleStatus:         result.VisibleStatus,
		FutureScheduledPaused: result.FutureScheduledPaused,
		UserActionRequired:    result.RequiresUserAction,
		MailScans:             counters.mailScans,
		IMessageScans:         counters.imessageScans,
		Uploads:               counters.uploads,
		OverallOutcome:        result.Outcome,
		Status:                result.Status,
	}
	if result.RunStarted {
		outcome.RunStarts = 1
	}
	if result.CatchUpRun {
		outcome.CatchUpRuns = 1
	}
	if result.Rejected && len(scenario.UnfinishedWork) > 0 {
		outcome.RetryEligibleWork = append([]string(nil), scenario.UnfinishedWork...)
	}
	return outcome
}

func (c *Coordinator) ensureActiveRun(scenario Scenario) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run != nil {
		return
	}

	trigger := scenario.ActiveTrigger
	if trigger == "" {
		trigger = triggerForAction(scenario.Action)
	}
	startedAt := scenario.StartedAt
	if startedAt.IsZero() {
		startedAt = scenarioTime(scenario, c.now())
	}
	_, cancel := context.WithCancel(context.Background())
	c.run = &activeRun{status: StatusSnapshot{
		State:        RunStateSyncing,
		Trigger:      trigger,
		StartedAt:    startedAt,
		ActiveSource: scenario.ActiveSource,
		LatestError:  sanitizeDiagnosticWith(c.sanitizer, strings.Join(scenario.ErrorDetails, "; ")),
		Sources:      scenarioSourceSummaries(scenario.Sources, c.sanitizer),
	}, cancel: cancel}
}

func (c *Coordinator) setActiveSource(ctx context.Context, status StatusSnapshot) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == nil {
		return nil
	}
	c.run.status = c.sanitizeStatus(status)
	return c.statusStore.SaveStatus(ctx, c.run.status)
}

func (c *Coordinator) saveActiveStatus(ctx context.Context, status StatusSnapshot) error {
	c.mu.Lock()
	if c.run != nil {
		c.run.status = c.sanitizeStatus(status)
		status = c.run.status
	}
	c.mu.Unlock()
	return c.saveStatus(ctx, status)
}

func (c *Coordinator) saveStatus(ctx context.Context, status StatusSnapshot) error {
	return c.statusStore.SaveStatus(ctx, c.sanitizeStatus(status))
}

func (c *Coordinator) finishRun(ctx context.Context, result *RunResult) error {
	result.Status = c.sanitizeStatus(result.Status)
	result.SourceSummaries = c.sanitizeSourceSummaries(result.SourceSummaries)
	result.Status.Sources = c.sanitizeSourceSummaries(result.Status.Sources)
	if err := c.saveStatus(ctx, result.Status); err != nil {
		return err
	}
	return c.statusStore.RecordRunSummary(ctx, RunSummary{
		ID:      runSummaryID(result.Trigger, result.StartedAt),
		Outcome: result.Outcome,
		Sources: cloneSourceSummaries(result.SourceSummaries),
	})
}

func (c *Coordinator) clearActiveRun(startedAt time.Time, trigger Trigger) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run != nil && c.run.status.StartedAt.Equal(startedAt) && c.run.status.Trigger == trigger {
		c.run = nil
	}
}

func (c *Coordinator) sanitizeStatus(status StatusSnapshot) StatusSnapshot {
	return sanitizeStatusSnapshot(status, c.sanitizer)
}

func (c *Coordinator) sanitizeRunSummary(summary RunSummary) RunSummary {
	return sanitizeRunSummary(summary, c.sanitizer)
}

func (c *Coordinator) sanitizeRunSummaries(summaries []RunSummary) []RunSummary {
	if len(summaries) == 0 {
		return nil
	}
	sanitized := make([]RunSummary, 0, len(summaries))
	for _, summary := range summaries {
		sanitized = append(sanitized, c.sanitizeRunSummary(summary))
	}
	return sanitized
}

func (c *Coordinator) sanitizeSourceSummary(summary SourceSummary) SourceSummary {
	return sanitizeSourceSummary(summary, c.sanitizer)
}

func (c *Coordinator) sanitizeSourceSummaries(summaries []SourceSummary) []SourceSummary {
	return sanitizeSourceSummaries(summaries, c.sanitizer)
}

func (c *Coordinator) seedDiagnosticsHistory(ctx context.Context, history []RunSummary) error {
	for _, summary := range history {
		if err := c.statusStore.RecordRunSummary(ctx, c.sanitizeRunSummary(summary)); err != nil {
			return err
		}
	}
	return nil
}

func (c *Coordinator) attachScenarioDiagnostics(outcome *OutcomeRecord, details []string) {
	c.sanitizeScenarioDiagnostics(outcome, details)
}

func (c *Coordinator) sanitizeScenarioDiagnostics(outcome *OutcomeRecord, details []string) {
	if len(details) == 0 {
		return
	}
	sanitized := make([]string, 0, len(details))
	for _, detail := range details {
		if safe := sanitizeDiagnosticWith(c.sanitizer, detail); safe != "" {
			sanitized = append(sanitized, safe)
		}
	}
	outcome.Logs = append(outcome.Logs, sanitized...)
	outcome.UIStrings = append(outcome.UIStrings, sanitized...)
	outcome.PersistedSummaries = append(outcome.PersistedSummaries, sanitized...)
	if outcome.Status.LatestError == "" && len(sanitized) > 0 {
		outcome.Status.LatestError = sanitized[len(sanitized)-1]
	}
}

func scenarioSourceSummaries(sources []SourceScript, sanitizer DiagnosticSanitizer) []SourceSummary {
	if len(sources) == 0 {
		return nil
	}
	summaries := make([]SourceSummary, 0, len(sources))
	for _, source := range sources {
		status := source.Status
		if status == "" {
			status = SourceSucceeded
		}
		summaries = append(summaries, sanitizeSourceSummary(SourceSummary{
			Name:       source.Name,
			Status:     status,
			Diagnostic: sourceDiagnosticForScript(source),
		}, sanitizer))
	}
	return summaries
}

func runSummaryID(trigger Trigger, startedAt time.Time) string {
	if startedAt.IsZero() {
		return string(trigger)
	}
	return string(trigger) + "-" + startedAt.UTC().Format("20060102T150405.000000000Z")
}

func (c *Coordinator) initialSharedBlocker(ctx context.Context, req RunRequest) (SharedBlocker, bool, error) {
	if req.SharedBlocker != "" {
		return req.SharedBlocker, req.SharedBlocker == BlockerUnauthorized, nil
	}
	if isUnauthorizedCloudState(req.CloudResponseCode, req.RevokedDeviceState) {
		return BlockerUnauthorized, true, nil
	}
	if c.deps.ConfigState != nil {
		hasAPIBaseURL, err := c.deps.ConfigState.HasAPIBaseURL(ctx)
		if err != nil {
			return "", false, err
		}
		if !hasAPIBaseURL {
			return BlockerMissingAPIURL, false, nil
		}
	}
	if c.deps.TokenState != nil {
		hasDeviceToken, err := c.deps.TokenState.HasDeviceToken(ctx)
		if err != nil {
			return "", false, err
		}
		if !hasDeviceToken {
			return BlockerMissingToken, false, nil
		}
	}
	return "", false, nil
}

func (c *Coordinator) applyBlockerSideEffects(ctx context.Context, result *RunResult) error {
	if result.SharedBlocker == BlockerCancellation {
		result.Outcome = OutcomeCanceled
	} else {
		result.Outcome = OutcomeBlocked
	}
	if result.SharedBlocker == BlockerUnauthorized {
		result.RequiresUserAction = true
		result.FutureScheduledPaused = true
		return c.disableFutureScheduledSync(ctx)
	}
	return nil
}

func (c *Coordinator) disableFutureScheduledSync(ctx context.Context) error {
	if c.deps.Scheduler != nil {
		return c.deps.Scheduler.Disable(ctx)
	}
	if c.deps.BackgroundStore != nil {
		return c.deps.BackgroundStore.SaveBackgroundEnabled(ctx, false)
	}
	return nil
}

func isUnauthorizedCloudState(code int, revoked bool) bool {
	return revoked || code == 401 || code == 403
}

func (c *Coordinator) now() time.Time {
	if c.deps.Clock != nil {
		return c.deps.Clock.Now()
	}
	return time.Now()
}

func isSchedulableAction(action Action) bool {
	switch action {
	case ActionManual, ActionRun, ActionStart, ActionStartup, ActionWake, ActionResume, ActionScheduledTick, ActionRunCompleted, ActionSchedule, ActionStop, ActionStatus, ActionLoadDiagnostics:
		return true
	default:
		return false
	}
}

func isSchedulerAction(action Action) bool {
	switch action {
	case ActionStart, ActionStartup, ActionWake, ActionResume, ActionScheduledTick, ActionRunCompleted, ActionSchedule:
		return true
	default:
		return false
	}
}

func scenarioTime(scenario Scenario, fallback time.Time) time.Time {
	if !scenario.Now.IsZero() {
		return scenario.Now
	}
	if !scenario.StartedAt.IsZero() {
		return scenario.StartedAt
	}
	return fallback
}

type sourceCounters struct {
	mailScans     int
	imessageScans int
	uploads       int
}

type scenarioSourceRunner struct {
	script   SourceScript
	counters *sourceCounters
}

type scenarioCancellationSourceRunner struct {
	scenario Scenario
	counters *sourceCounters
}

type scenarioBackgroundPreferenceStore struct {
	enabled bool
}

func (s *scenarioBackgroundPreferenceStore) LoadBackgroundEnabled(context.Context) (bool, error) {
	return s.enabled, nil
}

func (s *scenarioBackgroundPreferenceStore) SaveBackgroundEnabled(_ context.Context, enabled bool) error {
	s.enabled = enabled
	return nil
}

func sourceRunnersForScenario(scenario Scenario, counters *sourceCounters) []SourceRunner {
	if len(scenario.Sources) == 0 {
		if scenario.CancelAfterSafeWork {
			return []SourceRunner{scenarioCancellationSourceRunner{scenario: scenario, counters: counters}}
		}
		return nil
	}
	runners := make([]SourceRunner, 0, len(scenario.Sources))
	for _, script := range scenario.Sources {
		runners = append(runners, scenarioSourceRunner{script: script, counters: counters})
	}
	return runners
}

func (r scenarioSourceRunner) Name() SourceName {
	return r.script.Name
}

func (r scenarioSourceRunner) RunSource(context.Context, SourceRunRequest) (SourceRunResult, error) {
	if r.counters != nil {
		switch r.script.Name {
		case SourceAppleMail:
			r.counters.mailScans++
		case SourceIMessage:
			r.counters.imessageScans++
		}
		r.counters.uploads++
	}
	status := r.script.Status
	if status == "" {
		status = SourceSucceeded
	}
	errors := 0
	if status == SourceFailed {
		errors = 1
	}
	return SourceRunResult{
		Summary: SourceSummary{
			Name:       r.script.Name,
			Status:     status,
			Diagnostic: sourceDiagnosticForScript(r.script),
		},
		Attempted: 1,
		Errors:    errors,
	}, nil
}

func (r scenarioCancellationSourceRunner) Name() SourceName {
	return SourceAppleMail
}

func (r scenarioCancellationSourceRunner) RunSource(context.Context, SourceRunRequest) (SourceRunResult, error) {
	if r.counters != nil {
		r.counters.mailScans++
		r.counters.uploads++
	}
	watermark := r.scenario.ProvenSafeWatermark
	if watermark == "" {
		watermark = r.scenario.SafeWatermarkBefore
	}
	return SourceRunResult{
		Summary: SourceSummary{
			Name:   SourceAppleMail,
			Status: SourceCanceled,
		},
		SharedBlocker:     BlockerCancellation,
		DurableWatermark:  watermark,
		RetryEligibleWork: append([]string(nil), r.scenario.UnfinishedWork...),
	}, nil
}

func (c *Coordinator) sourcesForRun(requested []SourceRunner) []SourceRunner {
	sources := requested
	if len(sources) == 0 && len(c.deps.Sources) > 0 {
		sources = c.deps.Sources
	}
	return orderSourceRunners(sources)
}

func orderSourceRunners(sources []SourceRunner) []SourceRunner {
	if len(sources) == 0 {
		return nil
	}
	ordered := make([]SourceRunner, 0, len(sources))
	used := make([]bool, len(sources))
	for _, name := range []SourceName{SourceAppleMail, SourceIMessage} {
		for i, source := range sources {
			if used[i] || source.Name() != name {
				continue
			}
			ordered = append(ordered, source)
			used[i] = true
		}
	}
	for i, source := range sources {
		if !used[i] {
			ordered = append(ordered, source)
		}
	}
	return ordered
}

func normalizeSourceSummary(name SourceName, summary SourceSummary) SourceSummary {
	if summary.Name == "" {
		summary.Name = name
	}
	if summary.Status == "" {
		summary.Status = SourceSucceeded
	}
	return summary
}

func accumulateSourceCounters(status *StatusSnapshot, result SourceRunResult, summary SourceSummary) {
	status.Attempted += result.Attempted
	status.Created += result.Created
	status.Duplicate += result.Duplicate
	status.Invalid += result.Invalid
	status.Quarantined += result.Quarantined
	status.Errors += result.Errors
	if summary.Diagnostic != "" {
		status.LatestError = summary.Diagnostic
	}
	status.Sources = append(status.Sources, summary)
}

func aggregateOutcome(summaries []SourceSummary) Outcome {
	if len(summaries) == 0 {
		return OutcomeSucceeded
	}
	successes := 0
	failures := 0
	canceled := 0
	skipped := 0
	for _, summary := range summaries {
		switch summary.Status {
		case SourcePartialFailure:
			failures++
			successes++
		case SourceFailed:
			failures++
		case SourceCanceled:
			canceled++
		case SourceSkipped:
			skipped++
		default:
			successes++
		}
	}
	if canceled > 0 && successes == 0 && failures == 0 {
		return OutcomeCanceled
	}
	if failures > 0 && successes > 0 {
		return OutcomePartialFailure
	}
	if failures > 0 {
		return OutcomeFailed
	}
	if skipped > 0 && successes == 0 {
		return OutcomeSkipped
	}
	return OutcomeSucceeded
}

func sourceOrderFromSummaries(summaries []SourceSummary) []SourceName {
	order := make([]SourceName, 0, len(summaries))
	for _, summary := range summaries {
		order = append(order, summary.Name)
	}
	return order
}

func imessageStartedAfterMailFinished(summaries []SourceSummary) bool {
	mailIndex := -1
	imessageIndex := -1
	for i, summary := range summaries {
		switch summary.Name {
		case SourceAppleMail:
			mailIndex = i
		case SourceIMessage:
			imessageIndex = i
		}
	}
	return mailIndex >= 0 && imessageIndex > mailIndex
}

func sourceDiagnosticForScript(script SourceScript) string {
	switch script.Failure {
	case FailurePermission:
		return permissionDiagnostic(script.Name)
	case FailureReader:
		if script.Diagnostic != "" {
			return script.Diagnostic
		}
		return "reader failure"
	case FailureUpload:
		if script.Diagnostic != "" {
			return script.Diagnostic
		}
		return "upload failure"
	default:
		if script.Diagnostic != "" {
			return script.Diagnostic
		}
		return ""
	}
}
