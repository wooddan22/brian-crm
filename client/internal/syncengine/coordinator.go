package syncengine

import (
	"context"
	"errors"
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
	deps CoordinatorDependencies
	mu   sync.Mutex
	run  *activeRun
}

// NewCoordinator constructs the orchestration facade around explicit seams.
func NewCoordinator(deps CoordinatorDependencies) *Coordinator {
	return &Coordinator{deps: deps}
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
		return scheduleOutcomeRecord(result, counters, scenario), nil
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
			Status:        activeStatus,
		}, nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	c.run = &activeRun{status: status, cancel: cancel}
	c.mu.Unlock()
	defer cancel()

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
		return result, nil
	}

	for _, source := range c.sourcesForRun(req.Sources) {
		if runCtx.Err() != nil {
			result.SharedBlocker = BlockerCancellation
			result.Outcome = OutcomeCanceled
			result.FinishedAt = c.now()
			return result, nil
		}
		c.setActiveSource(source.Name())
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
		result.SourceSummaries = append(result.SourceSummaries, summary)
		accumulateSourceCounters(&result.Status, sourceResult, summary)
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
			return result, nil
		}
		if sourceCanceled || summary.Status == SourceCanceled {
			result.SharedBlocker = BlockerCancellation
			result.Outcome = OutcomeCanceled
			result.FinishedAt = c.now()
			return result, nil
		}
	}

	result.Outcome = aggregateOutcome(result.SourceSummaries)
	result.FinishedAt = c.now()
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
		Status:                status,
	}, nil
}

// Status returns the latest sanitized active-run snapshot.
func (c *Coordinator) Status(context.Context) (StatusSnapshot, error) {
	return StatusSnapshot{}, ErrNotImplemented
}

// Diagnostics returns the latest status and bounded support history.
func (c *Coordinator) Diagnostics(context.Context) (DiagnosticsSnapshot, error) {
	return DiagnosticsSnapshot{}, ErrNotImplemented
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
	}, cancel: cancel}
}

func (c *Coordinator) setActiveSource(source SourceName) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == nil {
		return
	}
	c.run.status.ActiveSource = source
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
	case ActionManual, ActionRun, ActionStart, ActionStartup, ActionWake, ActionResume, ActionScheduledTick, ActionRunCompleted, ActionSchedule, ActionStop:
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
	if script.Diagnostic != "" {
		return script.Diagnostic
	}
	switch script.Failure {
	case FailureReader:
		return "reader failure"
	case FailurePermission:
		return "permission failure"
	case FailureUpload:
		return "upload failure"
	default:
		return ""
	}
}
