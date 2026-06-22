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
	BackgroundEnabled bool
	RunStarted        bool
	CatchUpRun        bool
	QueuedRuns        int
	Trigger           Trigger
	NextRunAt         time.Time
	Interval          time.Duration
	Outcome           Outcome
}

// CompletionScheduler is the v1 completion-based scheduler facade.
type CompletionScheduler struct {
	Interval time.Duration
}

// StartBackground enables recurring sync and requests one immediate scheduled run.
func (s *CompletionScheduler) StartBackground(context.Context, time.Time) (ScheduleResult, error) {
	return ScheduleResult{}, ErrNotImplemented
}

// OnStartup requests one startup catch-up run when background sync was enabled.
func (s *CompletionScheduler) OnStartup(context.Context, time.Time) (ScheduleResult, error) {
	return ScheduleResult{}, ErrNotImplemented
}

// OnWakeOrResume requests one wake/resume catch-up run without replaying missed intervals.
func (s *CompletionScheduler) OnWakeOrResume(context.Context, time.Time) (ScheduleResult, error) {
	return ScheduleResult{}, ErrNotImplemented
}

// OnScheduledTick skips or admits one scheduled run based on global run state.
func (s *CompletionScheduler) OnScheduledTick(context.Context, time.Time) (ScheduleResult, error) {
	return ScheduleResult{}, ErrNotImplemented
}

// OnRunCompleted plans the next run relative to completion time.
func (s *CompletionScheduler) OnRunCompleted(context.Context, time.Time) (ScheduleResult, error) {
	return ScheduleResult{}, ErrNotImplemented
}

// Disable turns off future scheduled runs.
func (s *CompletionScheduler) Disable(context.Context) error {
	return ErrNotImplemented
}
