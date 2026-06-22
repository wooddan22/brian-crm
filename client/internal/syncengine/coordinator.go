package syncengine

import (
	"context"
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
		Trigger: triggerForAction(scenario.Action),
		Now:     scenarioTime(scenario, c.now()),
		Sources: sourceRunnersForScenario(scenario.Sources, &counters),
	})
	if err != nil {
		return OutcomeRecord{}, err
	}

	outcome := OutcomeRecord{
		Trigger:           result.Trigger,
		Rejected:          result.Rejected,
		VisibleStatus:     result.VisibleStatus,
		MailScans:         counters.mailScans,
		IMessageScans:     counters.imessageScans,
		Uploads:           counters.uploads,
		OverallOutcome:    result.Outcome,
		SourceSummaries:   result.SourceSummaries,
		RetryEligibleWork: append([]string(nil), result.RetryEligibleWork...),
		Status:            result.Status,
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
	c.run = &activeRun{status: status}
	c.mu.Unlock()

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

	for _, source := range req.Sources {
		c.setActiveSource(source.Name())
		sourceResult, err := source.RunSource(ctx, SourceRunRequest{Trigger: req.Trigger})
		if err != nil {
			result.Outcome = OutcomeFailed
			result.SourceSummaries = append(result.SourceSummaries, SourceSummary{
				Name:       source.Name(),
				Status:     SourceFailed,
				Diagnostic: err.Error(),
			})
			return result, nil
		}
		result.SourceSummaries = append(result.SourceSummaries, sourceResult.Summary)
		if sourceResult.RequiresUserAction {
			result.RequiresUserAction = true
		}
		result.RetryEligibleWork = append(result.RetryEligibleWork, sourceResult.RetryEligibleWork...)
	}

	result.FinishedAt = c.now()
	return result, nil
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

type activeRun struct {
	status StatusSnapshot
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
	Rejected           bool
	VisibleStatus      VisibleStatus
	Status             StatusSnapshot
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
				Trigger: req.Trigger,
				Now:     now,
				Sources: sourceRunnersForScenario(scenario.Sources, counters),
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
		BackgroundEnabled: result.BackgroundEnabled,
		QueuedRuns:        result.QueuedRuns,
		Trigger:           result.Trigger,
		ScheduledAfter:    result.NextRunAt,
		ScheduledInterval: result.Interval,
		Rejected:          result.Rejected,
		VisibleStatus:     result.VisibleStatus,
		MailScans:         counters.mailScans,
		IMessageScans:     counters.imessageScans,
		Uploads:           counters.uploads,
		OverallOutcome:    result.Outcome,
		Status:            result.Status,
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
	c.run = &activeRun{status: StatusSnapshot{
		State:        RunStateSyncing,
		Trigger:      trigger,
		StartedAt:    startedAt,
		ActiveSource: scenario.ActiveSource,
	}}
}

func (c *Coordinator) setActiveSource(source SourceName) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == nil {
		return
	}
	c.run.status.ActiveSource = source
}

func (c *Coordinator) now() time.Time {
	if c.deps.Clock != nil {
		return c.deps.Clock.Now()
	}
	return time.Now()
}

func isSchedulableAction(action Action) bool {
	switch action {
	case ActionManual, ActionStart, ActionStartup, ActionWake, ActionResume, ActionScheduledTick, ActionRunCompleted, ActionSchedule:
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

func sourceRunnersForScenario(scripts []SourceScript, counters *sourceCounters) []SourceRunner {
	if len(scripts) == 0 {
		return nil
	}
	runners := make([]SourceRunner, 0, len(scripts))
	for _, script := range scripts {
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
	return SourceRunResult{
		Summary: SourceSummary{
			Name:       r.script.Name,
			Status:     status,
			Diagnostic: r.script.Diagnostic,
		},
	}, nil
}
