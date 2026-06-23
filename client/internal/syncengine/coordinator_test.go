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

func TestCoordinatorSharedBlockersStopRemainingSources(t *testing.T) {
	for _, tc := range []struct {
		name        string
		blocker     SharedBlocker
		wantOutcome Outcome
	}{
		{name: "missing api url", blocker: BlockerMissingAPIURL, wantOutcome: OutcomeBlocked},
		{name: "missing token", blocker: BlockerMissingToken, wantOutcome: OutcomeBlocked},
		{name: "unauthorized", blocker: BlockerUnauthorized, wantOutcome: OutcomeBlocked},
		{name: "corrupt state", blocker: BlockerCorruptState, wantOutcome: OutcomeBlocked},
		{name: "dependency unavailable", blocker: BlockerDependencyUnavailable, wantOutcome: OutcomeBlocked},
		{name: "cancellation", blocker: BlockerCancellation, wantOutcome: OutcomeCanceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mail := &countingSource{name: SourceAppleMail}
			imessage := &countingSource{name: SourceIMessage}
			coordinator := NewCoordinator(CoordinatorDependencies{})

			result, err := coordinator.StartRun(context.Background(), RunRequest{
				Trigger:       TriggerManual,
				SharedBlocker: tc.blocker,
				Sources:       []SourceRunner{mail, imessage},
			})
			if err != nil {
				t.Fatalf("StartRun returned error: %v", err)
			}

			if result.Outcome != tc.wantOutcome {
				t.Fatalf("Outcome = %q, want %q", result.Outcome, tc.wantOutcome)
			}
			if result.SharedBlocker != tc.blocker {
				t.Fatalf("SharedBlocker = %q, want %q", result.SharedBlocker, tc.blocker)
			}
			if mail.calls() != 0 || imessage.calls() != 0 {
				t.Fatalf("source calls = mail:%d imessage:%d, want preflight blocker to skip all sources", mail.calls(), imessage.calls())
			}
		})
	}
}

func TestCoordinatorSourceSharedBlockerStopsRemainingSources(t *testing.T) {
	recorder := &sourceRunRecorder{}
	coordinator := NewCoordinator(CoordinatorDependencies{})

	result, err := coordinator.StartRun(context.Background(), RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{
			recordingSource{name: SourceAppleMail, recorder: recorder, sharedBlocker: BlockerDependencyUnavailable},
			recordingSource{name: SourceIMessage, recorder: recorder},
		},
	})
	if err != nil {
		t.Fatalf("StartRun returned error: %v", err)
	}

	if result.Outcome != OutcomeBlocked || result.SharedBlocker != BlockerDependencyUnavailable {
		t.Fatalf("result = %#v, want dependency blocker", result)
	}
	if got, want := recorder.starts(), []SourceName{SourceAppleMail}; !sameSourceNames(got, want) {
		t.Fatalf("source starts = %#v, want %#v", got, want)
	}
}

func TestCoordinatorAuthCloudBlockersPauseFutureScheduledSync(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request RunRequest
	}{
		{name: "401", request: RunRequest{CloudResponseCode: 401}},
		{name: "403", request: RunRequest{CloudResponseCode: 403}},
		{name: "revoked", request: RunRequest{RevokedDeviceState: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &memoryBackgroundPreferenceStore{enabled: true}
			coordinator := NewCoordinator(CoordinatorDependencies{BackgroundStore: store})
			request := tc.request
			request.Trigger = TriggerScheduled
			request.Sources = []SourceRunner{&countingSource{name: SourceAppleMail}}

			result, err := coordinator.StartRun(context.Background(), request)
			if err != nil {
				t.Fatalf("StartRun returned error: %v", err)
			}

			if result.Outcome != OutcomeBlocked || result.SharedBlocker != BlockerUnauthorized {
				t.Fatalf("result = %#v, want unauthorized blocker", result)
			}
			if !result.FutureScheduledPaused || !result.RequiresUserAction {
				t.Fatalf("FutureScheduledPaused=%v RequiresUserAction=%v, want both true", result.FutureScheduledPaused, result.RequiresUserAction)
			}
			if store.enabled {
				t.Fatal("background store still enabled, want unauthorized state to disable future scheduled sync")
			}
		})
	}
}

func TestCoordinatorPreflightConfigAndTokenBlockers(t *testing.T) {
	for _, tc := range []struct {
		name        string
		deps        CoordinatorDependencies
		wantBlocker SharedBlocker
	}{
		{
			name:        "missing api url",
			deps:        CoordinatorDependencies{ConfigState: staticConfigState{hasAPIBaseURL: false}, TokenState: staticTokenState{hasDeviceToken: true}},
			wantBlocker: BlockerMissingAPIURL,
		},
		{
			name:        "missing token",
			deps:        CoordinatorDependencies{ConfigState: staticConfigState{hasAPIBaseURL: true}, TokenState: staticTokenState{hasDeviceToken: false}},
			wantBlocker: BlockerMissingToken,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mail := &countingSource{name: SourceAppleMail}
			coordinator := NewCoordinator(tc.deps)

			result, err := coordinator.StartRun(context.Background(), RunRequest{
				Trigger: TriggerManual,
				Sources: []SourceRunner{mail},
			})
			if err != nil {
				t.Fatalf("StartRun returned error: %v", err)
			}

			if result.Outcome != OutcomeBlocked || result.SharedBlocker != tc.wantBlocker {
				t.Fatalf("result = %#v, want %s blocker", result, tc.wantBlocker)
			}
			if mail.calls() != 0 {
				t.Fatalf("mail calls = %d, want preflight blocker to skip source", mail.calls())
			}
		})
	}
}

func TestCoordinatorStopDisablesSchedulingAndCancelsActiveContext(t *testing.T) {
	store := &memoryBackgroundPreferenceStore{enabled: true}
	source := newCancellationAwareSource(SourceAppleMail)
	coordinator := NewCoordinator(CoordinatorDependencies{BackgroundStore: store})
	results := make(chan RunResult, 1)
	errs := make(chan error, 1)

	go func() {
		result, err := coordinator.StartRun(context.Background(), RunRequest{
			Trigger: TriggerScheduled,
			Sources: []SourceRunner{source},
		})
		results <- result
		errs <- err
	}()
	source.waitUntilStarted(t)

	outcome, err := coordinator.Stop(context.Background())
	if err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}

	if store.enabled || !outcome.FutureScheduledPaused {
		t.Fatalf("background enabled store=%v outcome=%v, want future scheduled sync disabled", store.enabled, outcome.FutureScheduledPaused)
	}
	if !outcome.CancellationRequested || outcome.VisibleStatus != VisibleCanceling || outcome.OverallOutcome != OutcomeCanceled {
		t.Fatalf("outcome = %#v, want graceful canceling/canceled outcome", outcome)
	}
	source.waitUntilCanceled(t)
	if err := <-errs; err != nil {
		t.Fatalf("StartRun returned error after Stop: %v", err)
	}
	if result := <-results; result.Outcome != OutcomeCanceled {
		t.Fatalf("result = %#v, want canceled run", result)
	}
}

func TestCoordinatorCancellationKeepsRunLockUntilSourceFinishes(t *testing.T) {
	release := make(chan struct{})
	source := newCancellationAwareSource(SourceAppleMail)
	source.release = release
	second := &countingSource{name: SourceIMessage}
	coordinator := NewCoordinator(CoordinatorDependencies{})
	results := make(chan RunResult, 1)
	errs := make(chan error, 1)

	go func() {
		result, err := coordinator.StartRun(context.Background(), RunRequest{
			Trigger: TriggerScheduled,
			Sources: []SourceRunner{source},
		})
		results <- result
		errs <- err
	}()
	source.waitUntilStarted(t)
	if _, err := coordinator.Stop(context.Background()); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
	source.waitUntilCanceled(t)

	collision, err := coordinator.StartRun(context.Background(), RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{second},
	})
	if err != nil {
		t.Fatalf("collision StartRun returned error: %v", err)
	}
	if !collision.Rejected || collision.Outcome != OutcomeAlreadyRunning {
		t.Fatalf("collision result = %#v, want active cancellation to keep rejecting overlap", collision)
	}
	if second.calls() != 0 {
		t.Fatalf("second source calls = %d, want no overlapping watermark-affecting work", second.calls())
	}

	close(release)
	if err := <-errs; err != nil {
		t.Fatalf("active StartRun returned error: %v", err)
	}
	if result := <-results; result.Outcome != OutcomeCanceled {
		t.Fatalf("active result = %#v, want canceled", result)
	}
}

func TestCoordinatorSourceSpecificFailuresRemainIsolated(t *testing.T) {
	for _, failure := range []FailureKind{FailureReader, FailurePermission, FailureUpload} {
		t.Run(string(failure), func(t *testing.T) {
			recorder := &sourceRunRecorder{}
			coordinator := NewCoordinator(CoordinatorDependencies{})

			result, err := coordinator.StartRun(context.Background(), RunRequest{
				Trigger: TriggerManual,
				Sources: []SourceRunner{
					recordingSource{name: SourceAppleMail, recorder: recorder, status: SourceFailed, failure: failure},
					recordingSource{name: SourceIMessage, recorder: recorder},
				},
			})
			if err != nil {
				t.Fatalf("StartRun returned error: %v", err)
			}

			if result.SharedBlocker != "" || result.Outcome != OutcomePartialFailure {
				t.Fatalf("result = %#v, want source-local partial failure", result)
			}
			if got, want := recorder.starts(), []SourceName{SourceAppleMail, SourceIMessage}; !sameSourceNames(got, want) {
				t.Fatalf("source starts = %#v, want %#v", got, want)
			}
		})
	}
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

type staticConfigState struct {
	hasAPIBaseURL bool
}

func (s staticConfigState) HasAPIBaseURL(context.Context) (bool, error) {
	return s.hasAPIBaseURL, nil
}

type staticTokenState struct {
	hasDeviceToken bool
}

func (s staticTokenState) HasDeviceToken(context.Context) (bool, error) {
	return s.hasDeviceToken, nil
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

type cancellationAwareSource struct {
	name             SourceName
	durableWatermark string
	retry            []string
	release          <-chan struct{}

	started      chan struct{}
	canceled     chan struct{}
	onceStarted  sync.Once
	onceCanceled sync.Once
}

func newCancellationAwareSource(name SourceName) *cancellationAwareSource {
	return &cancellationAwareSource{
		name:     name,
		started:  make(chan struct{}),
		canceled: make(chan struct{}),
	}
}

func (s *cancellationAwareSource) Name() SourceName {
	return s.name
}

func (s *cancellationAwareSource) RunSource(ctx context.Context, _ SourceRunRequest) (SourceRunResult, error) {
	s.onceStarted.Do(func() { close(s.started) })
	<-ctx.Done()
	s.onceCanceled.Do(func() { close(s.canceled) })
	if s.release != nil {
		<-s.release
	}
	return SourceRunResult{
		Summary: SourceSummary{
			Name:   s.name,
			Status: SourceCanceled,
		},
		SharedBlocker:     BlockerCancellation,
		DurableWatermark:  s.durableWatermark,
		RetryEligibleWork: append([]string(nil), s.retry...),
	}, nil
}

func (s *cancellationAwareSource) waitUntilStarted(t *testing.T) {
	t.Helper()
	select {
	case <-s.started:
	case <-time.After(time.Second):
		t.Fatal("source did not start")
	}
}

func (s *cancellationAwareSource) waitUntilCanceled(t *testing.T) {
	t.Helper()
	select {
	case <-s.canceled:
	case <-time.After(time.Second):
		t.Fatal("source did not observe cancellation")
	}
}
