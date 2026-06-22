package syncengine

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestCoordinatorManualTriggerAdmittedWhileBackgroundPaused(t *testing.T) {
	startedAt := time.Date(2026, 6, 22, 9, 0, 0, 0, time.UTC)
	coordinator := NewCoordinator(CoordinatorDependencies{Clock: fixedClock{now: startedAt}})

	outcome, err := coordinator.HandleAction(context.Background(), Scenario{
		Action:           ActionManual,
		Configured:       true,
		Paired:           true,
		BackgroundPaused: true,
		Now:              startedAt,
	})
	if err != nil {
		t.Fatalf("HandleAction returned error: %v", err)
	}

	if outcome.RunStarts != 1 {
		t.Fatalf("RunStarts = %d, want one manual run", outcome.RunStarts)
	}
	if outcome.Trigger != TriggerManual {
		t.Fatalf("Trigger = %q, want manual", outcome.Trigger)
	}
}

func TestCoordinatorRejectsTriggersWhileRunActive(t *testing.T) {
	for _, trigger := range []Trigger{TriggerManual, TriggerScheduled, TriggerStartup, TriggerWake} {
		t.Run(string(trigger), func(t *testing.T) {
			coordinator := NewCoordinator(CoordinatorDependencies{})
			release := make(chan struct{})
			active := &countingSource{name: SourceAppleMail, release: release}
			started := make(chan RunResult, 1)
			errs := make(chan error, 1)

			go func() {
				result, err := coordinator.StartRun(context.Background(), RunRequest{
					Trigger: trigger,
					Now:     time.Date(2026, 6, 22, 9, 0, 0, 0, time.UTC),
					Sources: []SourceRunner{active},
				})
				started <- result
				errs <- err
			}()
			active.waitUntilStarted(t)

			result, err := coordinator.StartRun(context.Background(), RunRequest{
				Trigger: TriggerManual,
				Now:     time.Date(2026, 6, 22, 9, 1, 0, 0, time.UTC),
				Sources: []SourceRunner{&countingSource{name: SourceIMessage}},
			})
			if err != nil {
				t.Fatalf("StartRun rejected trigger returned error: %v", err)
			}
			if !result.Rejected || result.Outcome != OutcomeAlreadyRunning {
				t.Fatalf("result = %#v, want already-running rejection", result)
			}
			if result.VisibleStatus != VisibleAlreadyRunning {
				t.Fatalf("VisibleStatus = %q, want already running", result.VisibleStatus)
			}
			if result.Status.Trigger != trigger || !result.Status.StartedAt.Equal(time.Date(2026, 6, 22, 9, 0, 0, 0, time.UTC)) {
				t.Fatalf("Status = %#v, want active %s snapshot", result.Status, trigger)
			}

			close(release)
			if err := <-errs; err != nil {
				t.Fatalf("active StartRun returned error: %v", err)
			}
			if result := <-started; result.Outcome != OutcomeSucceeded {
				t.Fatalf("active result = %#v, want success", result)
			}
		})
	}
}

func TestCoordinatorRejectedTriggersDoNotInvokeSourceSideEffects(t *testing.T) {
	for _, action := range []Action{ActionManual, ActionScheduledTick, ActionStartup, ActionWake, ActionStart} {
		t.Run(string(action), func(t *testing.T) {
			mail := &countingSource{name: SourceAppleMail}
			imessage := &countingSource{name: SourceIMessage}
			coordinator := NewCoordinator(CoordinatorDependencies{})
			coordinator.ensureActiveRun(Scenario{
				ActiveRun:     true,
				ActiveTrigger: TriggerScheduled,
				StartedAt:     time.Date(2026, 6, 22, 9, 0, 0, 0, time.UTC),
			})

			outcome, err := coordinator.HandleAction(context.Background(), Scenario{
				Action:    action,
				ActiveRun: true,
				Sources: []SourceScript{
					{Name: SourceAppleMail, Status: SourceSucceeded},
					{Name: SourceIMessage, Status: SourceSucceeded},
				},
			})
			if err != nil {
				t.Fatalf("HandleAction returned error: %v", err)
			}

			result, err := coordinator.StartRun(context.Background(), RunRequest{
				Trigger: triggerForAction(action),
				Sources: []SourceRunner{mail, imessage},
			})
			if err != nil {
				t.Fatalf("StartRun returned error: %v", err)
			}
			if !result.Rejected || !outcome.Rejected || outcome.RunStarts != 0 {
				t.Fatalf("result=%#v outcome=%#v, want rejected without run start", result, outcome)
			}
			if outcome.MailScans != 0 || outcome.IMessageScans != 0 || outcome.Uploads != 0 {
				t.Fatalf("outcome side effects = mail:%d imessage:%d uploads:%d, want none", outcome.MailScans, outcome.IMessageScans, outcome.Uploads)
			}
			if mail.calls() != 0 || imessage.calls() != 0 {
				t.Fatalf("source calls = mail:%d imessage:%d, want none", mail.calls(), imessage.calls())
			}
		})
	}
}

func TestCoordinatorManualRejectionReportsAlreadyRunningVisibleStatus(t *testing.T) {
	startedAt := time.Date(2026, 6, 22, 9, 30, 0, 0, time.UTC)
	coordinator := NewCoordinator(CoordinatorDependencies{})
	coordinator.ensureActiveRun(Scenario{
		ActiveRun:     true,
		ActiveTrigger: TriggerWake,
		StartedAt:     startedAt,
	})

	outcome, err := coordinator.HandleAction(context.Background(), Scenario{
		Action:        ActionManual,
		ActiveRun:     true,
		ActiveTrigger: TriggerWake,
		StartedAt:     startedAt,
	})
	if err != nil {
		t.Fatalf("HandleAction returned error: %v", err)
	}

	if !outcome.Rejected || outcome.VisibleStatus != VisibleAlreadyRunning {
		t.Fatalf("Rejected=%v VisibleStatus=%q, want already-running visible rejection", outcome.Rejected, outcome.VisibleStatus)
	}
	if outcome.Status.Trigger != TriggerWake || !outcome.Status.StartedAt.Equal(startedAt) {
		t.Fatalf("Status = %#v, want active wake run snapshot", outcome.Status)
	}
}

func TestCoordinatorTriggerSnapshotsAreDeterministic(t *testing.T) {
	startedAt := time.Date(2026, 6, 22, 10, 0, 0, 0, time.UTC)
	coordinator := NewCoordinator(CoordinatorDependencies{Clock: fixedClock{now: startedAt}})

	first, err := coordinator.StartRun(context.Background(), RunRequest{Trigger: TriggerStartup})
	if err != nil {
		t.Fatalf("first StartRun returned error: %v", err)
	}
	second, err := coordinator.StartRun(context.Background(), RunRequest{Trigger: TriggerStartup})
	if err != nil {
		t.Fatalf("second StartRun returned error: %v", err)
	}

	if first.StartedAt != second.StartedAt || !first.Status.StartedAt.Equal(startedAt) || !second.Status.StartedAt.Equal(startedAt) {
		t.Fatalf("started snapshots differ: first=%#v second=%#v", first, second)
	}
	if first.Trigger != TriggerStartup || second.Trigger != TriggerStartup {
		t.Fatalf("triggers = %q/%q, want startup", first.Trigger, second.Trigger)
	}
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

type countingSource struct {
	name    SourceName
	release <-chan struct{}

	mu      sync.Mutex
	count   int
	started chan struct{}
	once    sync.Once
}

func (s *countingSource) Name() SourceName {
	return s.name
}

func (s *countingSource) RunSource(context.Context, SourceRunRequest) (SourceRunResult, error) {
	s.mu.Lock()
	s.count++
	if s.started == nil {
		s.started = make(chan struct{})
	}
	s.once.Do(func() { close(s.started) })
	s.mu.Unlock()

	if s.release != nil {
		<-s.release
	}

	return SourceRunResult{Summary: SourceSummary{Name: s.name, Status: SourceSucceeded}}, nil
}

func (s *countingSource) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func (s *countingSource) waitUntilStarted(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	if s.started == nil {
		s.started = make(chan struct{})
	}
	started := s.started
	s.mu.Unlock()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("source did not start")
	}
}
