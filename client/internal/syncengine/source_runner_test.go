package syncengine

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

func TestCoordinatorRunsSourcesInMailThenIMessageOrder(t *testing.T) {
	recorder := &sourceRunRecorder{}
	coordinator := NewCoordinator(CoordinatorDependencies{})

	result, err := coordinator.StartRun(context.Background(), RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{
			recordingSource{name: SourceIMessage, recorder: recorder},
			recordingSource{name: SourceAppleMail, recorder: recorder},
		},
	})
	if err != nil {
		t.Fatalf("StartRun returned error: %v", err)
	}

	want := []SourceName{SourceAppleMail, SourceIMessage}
	if got := recorder.starts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("source starts = %#v, want %#v", got, want)
	}
	if got := summaryNames(result.SourceSummaries); !reflect.DeepEqual(got, want) {
		t.Fatalf("summary order = %#v, want %#v", got, want)
	}
}

func TestCoordinatorDoesNotStartSourcesConcurrently(t *testing.T) {
	recorder := &sourceRunRecorder{}
	coordinator := NewCoordinator(CoordinatorDependencies{})

	_, err := coordinator.StartRun(context.Background(), RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{
			recordingSource{name: SourceAppleMail, recorder: recorder},
			recordingSource{name: SourceIMessage, recorder: recorder},
		},
	})
	if err != nil {
		t.Fatalf("StartRun returned error: %v", err)
	}

	if got := recorder.maxRunning(); got > 1 {
		t.Fatalf("max concurrent sources = %d, want no concurrency", got)
	}
	wantEvents := []sourceRunEvent{
		{source: SourceAppleMail, event: "start"},
		{source: SourceAppleMail, event: "finish"},
		{source: SourceIMessage, event: "start"},
		{source: SourceIMessage, event: "finish"},
	}
	if got := recorder.events(); !reflect.DeepEqual(got, wantEvents) {
		t.Fatalf("events = %#v, want %#v", got, wantEvents)
	}
}

func TestCoordinatorContinuesToIMessageAfterAppleMailFailures(t *testing.T) {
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

			wantOrder := []SourceName{SourceAppleMail, SourceIMessage}
			if got := recorder.starts(); !reflect.DeepEqual(got, wantOrder) {
				t.Fatalf("source starts = %#v, want %#v", got, wantOrder)
			}
			assertUnitSourceStatus(t, result.SourceSummaries, SourceAppleMail, SourceFailed)
			assertUnitSourceStatus(t, result.SourceSummaries, SourceIMessage, SourceSucceeded)
		})
	}
}

func TestCoordinatorAggregatesMixedSourceOutcomeAsPartialFailure(t *testing.T) {
	coordinator := NewCoordinator(CoordinatorDependencies{})

	result, err := coordinator.StartRun(context.Background(), RunRequest{
		Trigger: TriggerManual,
		Sources: []SourceRunner{
			recordingSource{name: SourceAppleMail},
			recordingSource{name: SourceIMessage, status: SourceFailed, failure: FailureUpload},
		},
	})
	if err != nil {
		t.Fatalf("StartRun returned error: %v", err)
	}

	if result.Outcome != OutcomePartialFailure {
		t.Fatalf("Outcome = %q, want partial failure", result.Outcome)
	}
	assertUnitSourceStatus(t, result.SourceSummaries, SourceAppleMail, SourceSucceeded)
	assertUnitSourceStatus(t, result.SourceSummaries, SourceIMessage, SourceFailed)
}

func TestCoordinatorPreservesDeterministicSourceOrderAcrossRuns(t *testing.T) {
	coordinator := NewCoordinator(CoordinatorDependencies{})
	var orders [][]SourceName

	for i := 0; i < 3; i++ {
		result, err := coordinator.StartRun(context.Background(), RunRequest{
			Trigger: TriggerScheduled,
			Sources: []SourceRunner{
				recordingSource{name: SourceIMessage},
				recordingSource{name: SourceAppleMail},
			},
		})
		if err != nil {
			t.Fatalf("StartRun run %d returned error: %v", i, err)
		}
		orders = append(orders, summaryNames(result.SourceSummaries))
	}

	want := []SourceName{SourceAppleMail, SourceIMessage}
	for i, got := range orders {
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d order = %#v, want %#v", i, got, want)
		}
	}
}

func TestCoordinatorCancellationPreservesDurableWatermarkAndRetryWork(t *testing.T) {
	source := newCancellationAwareSource(SourceAppleMail)
	source.durableWatermark = "mail-cursor-020"
	source.retry = []string{"mail-message-021", "mail-message-022"}
	coordinator := NewCoordinator(CoordinatorDependencies{})
	results := make(chan RunResult, 1)
	errs := make(chan error, 1)

	go func() {
		result, err := coordinator.StartRun(context.Background(), RunRequest{
			Trigger: TriggerManual,
			Sources: []SourceRunner{source},
		})
		results <- result
		errs <- err
	}()
	source.waitUntilStarted(t)
	if _, err := coordinator.Stop(context.Background()); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}

	if err := <-errs; err != nil {
		t.Fatalf("StartRun returned error after cancellation: %v", err)
	}
	result := <-results
	if result.Outcome != OutcomeCanceled {
		t.Fatalf("Outcome = %q, want canceled", result.Outcome)
	}
	if result.DurableWatermark != "mail-cursor-020" {
		t.Fatalf("DurableWatermark = %q, want proven safe watermark", result.DurableWatermark)
	}
	if !reflect.DeepEqual(result.RetryEligibleWork, []string{"mail-message-021", "mail-message-022"}) {
		t.Fatalf("RetryEligibleWork = %#v, want unfinished work retryable", result.RetryEligibleWork)
	}
}

type recordingSource struct {
	name          SourceName
	recorder      *sourceRunRecorder
	status        SourceStatus
	failure       FailureKind
	sharedBlocker SharedBlocker
	err           error
}

func (s recordingSource) Name() SourceName {
	return s.name
}

func (s recordingSource) RunSource(context.Context, SourceRunRequest) (SourceRunResult, error) {
	if s.recorder != nil {
		s.recorder.start(s.name)
		defer s.recorder.finish(s.name)
	}
	if s.err != nil {
		return SourceRunResult{}, s.err
	}
	status := s.status
	if status == "" {
		status = SourceSucceeded
	}
	return SourceRunResult{
		Summary: SourceSummary{
			Name:       s.name,
			Status:     status,
			Diagnostic: unitSourceDiagnostic(s.failure),
		},
		SharedBlocker: s.sharedBlocker,
	}, nil
}

type sourceRunRecorder struct {
	mu             sync.Mutex
	eventsLog      []sourceRunEvent
	startsLog      []SourceName
	running        int
	maxRunningSeen int
}

type sourceRunEvent struct {
	source SourceName
	event  string
}

func (r *sourceRunRecorder) start(source SourceName) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running++
	if r.running > r.maxRunningSeen {
		r.maxRunningSeen = r.running
	}
	r.startsLog = append(r.startsLog, source)
	r.eventsLog = append(r.eventsLog, sourceRunEvent{source: source, event: "start"})
}

func (r *sourceRunRecorder) finish(source SourceName) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.eventsLog = append(r.eventsLog, sourceRunEvent{source: source, event: "finish"})
	r.running--
}

func (r *sourceRunRecorder) starts() []SourceName {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]SourceName(nil), r.startsLog...)
}

func (r *sourceRunRecorder) events() []sourceRunEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sourceRunEvent(nil), r.eventsLog...)
}

func (r *sourceRunRecorder) maxRunning() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maxRunningSeen
}

func summaryNames(summaries []SourceSummary) []SourceName {
	names := make([]SourceName, 0, len(summaries))
	for _, summary := range summaries {
		names = append(names, summary.Name)
	}
	return names
}

func sameSourceNames(got, want []SourceName) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func assertUnitSourceStatus(t *testing.T, summaries []SourceSummary, name SourceName, want SourceStatus) {
	t.Helper()
	for _, summary := range summaries {
		if summary.Name == name {
			if summary.Status != want {
				t.Fatalf("%s status = %q, want %q; summaries=%#v", name, summary.Status, want, summaries)
			}
			return
		}
	}
	t.Fatalf("missing summary for %s in %#v", name, summaries)
}

func unitSourceDiagnostic(failure FailureKind) string {
	if failure == "" {
		return ""
	}
	return string(failure) + " failed"
}
