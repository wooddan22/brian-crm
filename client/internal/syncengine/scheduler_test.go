package syncengine

import (
	"context"
	"testing"
	"time"
)

func TestCompletionSchedulerStartBackgroundEnablesAndStartsImmediateRun(t *testing.T) {
	now := time.Date(2026, 6, 22, 9, 0, 0, 0, time.UTC)
	store := &memoryBackgroundPreferenceStore{}
	starter := &recordingRunStarter{}
	scheduler := &CompletionScheduler{
		BackgroundStore: store,
		StartRun:        starter.StartRun,
	}

	result, err := scheduler.StartBackground(context.Background(), now)
	if err != nil {
		t.Fatalf("StartBackground returned error: %v", err)
	}

	if !store.enabled || !result.BackgroundEnabled {
		t.Fatalf("background enabled store=%v result=%v, want true", store.enabled, result.BackgroundEnabled)
	}
	if !result.RunStarted || starter.calls != 1 {
		t.Fatalf("RunStarted=%v calls=%d, want one immediate run", result.RunStarted, starter.calls)
	}
	if starter.last.Trigger != TriggerScheduled || !starter.last.Now.Equal(now) {
		t.Fatalf("request = %#v, want scheduled run at %s", starter.last, now)
	}
}

func TestCompletionSchedulerStartupCatchUpWhenPreviouslyEnabled(t *testing.T) {
	now := time.Date(2026, 6, 22, 9, 5, 0, 0, time.UTC)
	store := &memoryBackgroundPreferenceStore{enabled: true}
	starter := &recordingRunStarter{}
	scheduler := &CompletionScheduler{
		BackgroundStore: store,
		StartRun:        starter.StartRun,
	}

	result, err := scheduler.OnStartup(context.Background(), now)
	if err != nil {
		t.Fatalf("OnStartup returned error: %v", err)
	}

	if !result.CatchUpRun || !result.RunStarted || starter.calls != 1 {
		t.Fatalf("result=%#v calls=%d, want one startup catch-up", result, starter.calls)
	}
	if starter.last.Trigger != TriggerStartup {
		t.Fatalf("trigger = %q, want startup", starter.last.Trigger)
	}
}

func TestCompletionSchedulerWakeCatchUpDoesNotReplayMissedIntervals(t *testing.T) {
	now := time.Date(2026, 6, 22, 10, 0, 0, 0, time.UTC)
	store := &memoryBackgroundPreferenceStore{enabled: true}
	starter := &recordingRunStarter{}
	scheduler := &CompletionScheduler{
		BackgroundStore: store,
		StartRun:        starter.StartRun,
	}

	first, err := scheduler.OnWakeOrResume(context.Background(), now)
	if err != nil {
		t.Fatalf("OnWakeOrResume returned error: %v", err)
	}
	second, err := scheduler.OnWakeOrResume(context.Background(), now.Add(45*time.Minute))
	if err != nil {
		t.Fatalf("second OnWakeOrResume returned error: %v", err)
	}

	if !first.CatchUpRun || !second.CatchUpRun || starter.calls != 2 {
		t.Fatalf("first=%#v second=%#v calls=%d, want one catch-up per wake event", first, second, starter.calls)
	}
	if first.QueuedRuns != 0 || second.QueuedRuns != 0 {
		t.Fatalf("queued runs = %d/%d, want no missed-interval replay queue", first.QueuedRuns, second.QueuedRuns)
	}
}

func TestCompletionSchedulerNextRunIsCompletionPlusInterval(t *testing.T) {
	completedAt := time.Date(2026, 6, 22, 11, 30, 0, 0, time.UTC)
	scheduler := &CompletionScheduler{
		BackgroundStore: &memoryBackgroundPreferenceStore{enabled: true},
	}

	result, err := scheduler.OnRunCompleted(context.Background(), completedAt)
	if err != nil {
		t.Fatalf("OnRunCompleted returned error: %v", err)
	}

	want := completedAt.Add(DefaultInterval)
	if !result.NextRunAt.Equal(want) {
		t.Fatalf("NextRunAt = %s, want %s", result.NextRunAt, want)
	}
}

func TestCompletionSchedulerScheduledTickSkipsWhileActiveWithoutQueue(t *testing.T) {
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	scheduler := &CompletionScheduler{
		BackgroundStore: &memoryBackgroundPreferenceStore{enabled: true},
		StartRun: func(context.Context, RunRequest) (RunResult, error) {
			return RunResult{Rejected: true, Outcome: OutcomeAlreadyRunning, VisibleStatus: VisibleAlreadyRunning}, nil
		},
	}

	result, err := scheduler.OnScheduledTick(context.Background(), now)
	if err != nil {
		t.Fatalf("OnScheduledTick returned error: %v", err)
	}

	if result.RunStarted || result.QueuedRuns != 0 || result.Outcome != OutcomeSkipped {
		t.Fatalf("result = %#v, want skipped without queued run", result)
	}
}

func TestCompletionSchedulerUsesFixedProductionIntervalUnlessInternalOverrideAllowed(t *testing.T) {
	production := &CompletionScheduler{Interval: 30 * time.Second}
	if got := production.effectiveInterval(); got != DefaultInterval {
		t.Fatalf("production interval = %s, want %s", got, DefaultInterval)
	}

	internal := &CompletionScheduler{Interval: 30 * time.Second, AllowIntervalOverride: true}
	if got := internal.effectiveInterval(); got != 30*time.Second {
		t.Fatalf("internal interval = %s, want 30s", got)
	}
}

type recordingRunStarter struct {
	calls int
	last  RunRequest
}

func (s *recordingRunStarter) StartRun(_ context.Context, req RunRequest) (RunResult, error) {
	s.calls++
	s.last = req
	return RunResult{Outcome: OutcomeSucceeded, Trigger: req.Trigger, StartedAt: req.Now}, nil
}

type memoryBackgroundPreferenceStore struct {
	enabled bool
}

func (s *memoryBackgroundPreferenceStore) LoadBackgroundEnabled(context.Context) (bool, error) {
	return s.enabled, nil
}

func (s *memoryBackgroundPreferenceStore) SaveBackgroundEnabled(_ context.Context, enabled bool) error {
	s.enabled = enabled
	return nil
}
