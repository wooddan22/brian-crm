package syncengine

import (
	"context"
	"time"
)

// Scheduler coordinates completion-based background cadence without owning
// source execution.
type Scheduler interface {
	StartBackground(context.Context, time.Time) (ScheduleResult, error)
	OnStartup(context.Context, time.Time) (ScheduleResult, error)
	OnWakeOrResume(context.Context, time.Time) (ScheduleResult, error)
	OnScheduledTick(context.Context, time.Time) (ScheduleResult, error)
	OnRunCompleted(context.Context, time.Time) (ScheduleResult, error)
	Disable(context.Context) error
}

// ScheduleResult describes the observable result of one scheduling decision.
type ScheduleResult struct {
	BackgroundEnabled     bool
	RunStarted            bool
	CatchUpRun            bool
	QueuedRuns            int
	Trigger               Trigger
	NextRunAt             time.Time
	Interval              time.Duration
	Outcome               Outcome
	Rejected              bool
	VisibleStatus         VisibleStatus
	FutureScheduledPaused bool
	RequiresUserAction    bool
	Status                StatusSnapshot
}

// CompletionScheduler is the v1 completion-based scheduler facade.
type CompletionScheduler struct {
	Interval              time.Duration
	AllowIntervalOverride bool
	BackgroundStore       BackgroundPreferenceStore
	StartRun              func(context.Context, RunRequest) (RunResult, error)
}

// StartBackground enables recurring sync and requests one immediate scheduled run.
func (s *CompletionScheduler) StartBackground(ctx context.Context, now time.Time) (ScheduleResult, error) {
	if s.BackgroundStore != nil {
		if err := s.BackgroundStore.SaveBackgroundEnabled(ctx, true); err != nil {
			return ScheduleResult{}, err
		}
	}
	result, err := s.start(ctx, TriggerScheduled, now)
	result.BackgroundEnabled = !result.FutureScheduledPaused
	return result, err
}

// OnStartup requests one startup catch-up run when background sync was enabled.
func (s *CompletionScheduler) OnStartup(ctx context.Context, now time.Time) (ScheduleResult, error) {
	enabled, err := s.backgroundEnabled(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	if !enabled {
		return ScheduleResult{Interval: s.effectiveInterval()}, nil
	}
	result, err := s.start(ctx, TriggerStartup, now)
	result.BackgroundEnabled = !result.FutureScheduledPaused
	result.CatchUpRun = result.RunStarted
	return result, err
}

// OnWakeOrResume requests one wake/resume catch-up run without replaying missed intervals.
func (s *CompletionScheduler) OnWakeOrResume(ctx context.Context, now time.Time) (ScheduleResult, error) {
	enabled, err := s.backgroundEnabled(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	if !enabled {
		return ScheduleResult{Interval: s.effectiveInterval()}, nil
	}
	result, err := s.start(ctx, TriggerWake, now)
	result.BackgroundEnabled = !result.FutureScheduledPaused
	result.CatchUpRun = result.RunStarted
	return result, err
}

// OnScheduledTick skips or admits one scheduled run based on global run state.
func (s *CompletionScheduler) OnScheduledTick(ctx context.Context, now time.Time) (ScheduleResult, error) {
	enabled, err := s.backgroundEnabled(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	if !enabled {
		return ScheduleResult{Interval: s.effectiveInterval(), Outcome: OutcomeSkipped}, nil
	}
	result, err := s.start(ctx, TriggerScheduled, now)
	result.BackgroundEnabled = !result.FutureScheduledPaused
	if result.Rejected {
		result.Outcome = OutcomeSkipped
	}
	return result, err
}

// OnRunCompleted plans the next run relative to completion time.
func (s *CompletionScheduler) OnRunCompleted(ctx context.Context, completedAt time.Time) (ScheduleResult, error) {
	enabled, err := s.backgroundEnabled(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	interval := s.effectiveInterval()
	result := ScheduleResult{
		BackgroundEnabled: enabled,
		Interval:          interval,
	}
	if enabled {
		result.NextRunAt = completedAt.Add(interval)
	}
	return result, nil
}

// Disable turns off future scheduled runs.
func (s *CompletionScheduler) Disable(ctx context.Context) error {
	if s.BackgroundStore == nil {
		return nil
	}
	return s.BackgroundStore.SaveBackgroundEnabled(ctx, false)
}

func (s *CompletionScheduler) start(ctx context.Context, trigger Trigger, now time.Time) (ScheduleResult, error) {
	if s.StartRun == nil {
		return ScheduleResult{}, ErrNotImplemented
	}
	run, err := s.StartRun(ctx, RunRequest{Trigger: trigger, Now: now})
	if err != nil {
		return ScheduleResult{}, err
	}
	return ScheduleResult{
		RunStarted:            !run.Rejected,
		Trigger:               trigger,
		Interval:              s.effectiveInterval(),
		Outcome:               run.Outcome,
		Rejected:              run.Rejected,
		VisibleStatus:         run.VisibleStatus,
		FutureScheduledPaused: run.FutureScheduledPaused,
		RequiresUserAction:    run.RequiresUserAction,
		Status:                run.Status,
	}, nil
}

func (s *CompletionScheduler) backgroundEnabled(ctx context.Context) (bool, error) {
	if s.BackgroundStore == nil {
		return true, nil
	}
	return s.BackgroundStore.LoadBackgroundEnabled(ctx)
}

func (s *CompletionScheduler) effectiveInterval() time.Duration {
	if s.AllowIntervalOverride && s.Interval > 0 {
		return s.Interval
	}
	return DefaultInterval
}
