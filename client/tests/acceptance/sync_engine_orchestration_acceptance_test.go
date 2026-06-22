package acceptance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/syncengine"
)

const pendingSyncEngineOrchestration = "pending: Sync Engine Orchestration not yet implemented"

func TestSyncEngineAC1StartSchedulesImmediateRun(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	startedAt := time.Date(2026, 6, 18, 9, 0, 0, 0, time.UTC)
	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:           syncEngineActionStart,
		Configured:       true,
		Paired:           true,
		BackgroundPaused: true,
		Now:              startedAt,
	})

	if !outcome.BackgroundEnabled {
		t.Fatalf("BackgroundEnabled = false, want true after Start")
	}
	if outcome.RunStarts != 1 {
		t.Fatalf("RunStarts = %d, want one immediate scheduled run", outcome.RunStarts)
	}
	if outcome.Trigger != syncEngineTriggerScheduled {
		t.Fatalf("Trigger = %q, want %q", outcome.Trigger, syncEngineTriggerScheduled)
	}
}

func TestSyncEngineAC2StartupCatchUp(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionStartup,
		Configured:        true,
		Paired:            true,
		BackgroundEnabled: true,
		PreviouslyEnabled: true,
		Now:               time.Date(2026, 6, 18, 9, 5, 0, 0, time.UTC),
	})

	if outcome.CatchUpRuns != 1 || outcome.RunStarts != 1 {
		t.Fatalf("CatchUpRuns=%d RunStarts=%d, want one startup catch-up run", outcome.CatchUpRuns, outcome.RunStarts)
	}
	if outcome.Trigger != syncEngineTriggerStartup {
		t.Fatalf("Trigger = %q, want startup", outcome.Trigger)
	}
}

func TestSyncEngineAC3WakeCatchUp(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, action := range []syncEngineAction{syncEngineActionWake, syncEngineActionResume} {
		t.Run(string(action), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:            action,
				Configured:        true,
				Paired:            true,
				BackgroundEnabled: true,
				Now:               time.Date(2026, 6, 18, 10, 0, 0, 0, time.UTC),
			})

			if outcome.CatchUpRuns != 1 || outcome.RunStarts != 1 {
				t.Fatalf("CatchUpRuns=%d RunStarts=%d, want one wake/resume catch-up run", outcome.CatchUpRuns, outcome.RunStarts)
			}
			if outcome.Trigger != syncEngineTriggerWake {
				t.Fatalf("Trigger = %q, want wake", outcome.Trigger)
			}
		})
	}
}

func TestSyncEngineAC4NoMissedIntervalReplay(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionWake,
		Configured:        true,
		Paired:            true,
		BackgroundEnabled: true,
		MissedIntervals:   24,
	})

	if outcome.CatchUpRuns > 1 || outcome.QueuedRuns != 0 {
		t.Fatalf("CatchUpRuns=%d QueuedRuns=%d, want at most one catch-up and no replay queue", outcome.CatchUpRuns, outcome.QueuedRuns)
	}
}

func TestSyncEngineAC5CompletionBasedCadence(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	completedAt := time.Date(2026, 6, 18, 11, 30, 0, 0, time.UTC)
	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionRunCompleted,
		BackgroundEnabled: true,
		CompletedAt:       completedAt,
	})

	want := completedAt.Add(5 * time.Minute)
	if !outcome.ScheduledAfter.Equal(want) {
		t.Fatalf("ScheduledAfter = %s, want %s", outcome.ScheduledAfter, want)
	}
}

func TestSyncEngineAC6NoOverlappingScheduledRuns(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionScheduledTick,
		Configured:        true,
		Paired:            true,
		BackgroundEnabled: true,
		ActiveRun:         true,
	})

	if outcome.RunStarts != 0 || outcome.QueuedRuns != 0 {
		t.Fatalf("RunStarts=%d QueuedRuns=%d, want scheduled tick skipped while run is active", outcome.RunStarts, outcome.QueuedRuns)
	}
	if outcome.OverallOutcome != syncEngineOutcomeSkipped {
		t.Fatalf("OverallOutcome = %q, want skipped", outcome.OverallOutcome)
	}
}

func TestSyncEngineAC7ManualSyncWhilePaused(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:           syncEngineActionManual,
		Configured:       true,
		Paired:           true,
		BackgroundPaused: true,
	})

	if outcome.RunStarts != 1 {
		t.Fatalf("RunStarts = %d, want one manual run while background sync is paused", outcome.RunStarts)
	}
	if outcome.Trigger != syncEngineTriggerManual {
		t.Fatalf("Trigger = %q, want manual", outcome.Trigger)
	}
}

func TestSyncEngineAC8ManualSyncRejectedWhileRunning(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, activeTrigger := range []syncEngineTrigger{
		syncEngineTriggerManual,
		syncEngineTriggerScheduled,
		syncEngineTriggerStartup,
		syncEngineTriggerWake,
	} {
		t.Run(string(activeTrigger), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:        syncEngineActionManual,
				Configured:    true,
				Paired:        true,
				ActiveRun:     true,
				ActiveTrigger: activeTrigger,
			})

			if outcome.RunStarts != 0 {
				t.Fatalf("RunStarts = %d, want no second run", outcome.RunStarts)
			}
			if !outcome.Rejected || outcome.VisibleStatus != syncEngineVisibleAlreadyRunning {
				t.Fatalf("Rejected=%v VisibleStatus=%q, want already-running rejection", outcome.Rejected, outcome.VisibleStatus)
			}
		})
	}
}

func TestSyncEngineAC9GlobalSingleRunLock(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, action := range []syncEngineAction{
		syncEngineActionStart,
		syncEngineActionStartup,
		syncEngineActionWake,
		syncEngineActionScheduledTick,
		syncEngineActionManual,
	} {
		t.Run(string(action), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:            action,
				Configured:        true,
				Paired:            true,
				BackgroundEnabled: true,
				ActiveRun:         true,
			})

			if outcome.RunStarts != 0 || outcome.MailScans != 0 || outcome.IMessageScans != 0 || outcome.Uploads != 0 {
				t.Fatalf("side effects = starts:%d mail:%d imessage:%d uploads:%d, want no second-run work", outcome.RunStarts, outcome.MailScans, outcome.IMessageScans, outcome.Uploads)
			}
		})
	}
}

func TestSyncEngineAC10SequentialSourceOrder(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:     syncEngineActionRun,
		Configured: true,
		Paired:     true,
		Sources: []syncEngineSourceScript{
			{Name: syncEngineSourceAppleMail, Status: syncEngineSourceSucceeded},
			{Name: syncEngineSourceIMessage, Status: syncEngineSourceSucceeded},
		},
	})

	wantOrder := []syncEngineSourceName{syncEngineSourceAppleMail, syncEngineSourceIMessage}
	if !reflect.DeepEqual(outcome.SourceOrder, wantOrder) {
		t.Fatalf("SourceOrder = %#v, want %#v", outcome.SourceOrder, wantOrder)
	}
	if !outcome.IMessageStartedAfterMailFinished {
		t.Fatalf("iMessage started before Apple Mail finished")
	}
}

func TestSyncEngineAC11SourceFailureIsolation(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, failure := range []syncEngineFailureKind{
		syncEngineFailureReader,
		syncEngineFailurePermission,
		syncEngineFailureUpload,
	} {
		t.Run(string(failure), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:     syncEngineActionRun,
				Configured: true,
				Paired:     true,
				Sources: []syncEngineSourceScript{
					{Name: syncEngineSourceAppleMail, Status: syncEngineSourceFailed, Failure: failure},
					{Name: syncEngineSourceIMessage, Status: syncEngineSourceSucceeded},
				},
			})

			if !slices.Contains(outcome.SourceOrder, syncEngineSourceIMessage) {
				t.Fatalf("SourceOrder = %#v, want iMessage to run after source-specific Apple Mail failure", outcome.SourceOrder)
			}
			if summary := sourceSummaryByName(outcome.SourceSummaries, syncEngineSourceIMessage); summary.Status != syncEngineSourceSucceeded {
				t.Fatalf("iMessage summary = %#v, want succeeded", summary)
			}
		})
	}
}

func TestSyncEngineAC12PartialFailureSummary(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:     syncEngineActionRun,
		Configured: true,
		Paired:     true,
		Sources: []syncEngineSourceScript{
			{Name: syncEngineSourceAppleMail, Status: syncEngineSourceSucceeded},
			{Name: syncEngineSourceIMessage, Status: syncEngineSourceFailed, Failure: syncEngineFailureUpload},
		},
	})

	if outcome.OverallOutcome != syncEngineOutcomePartialFailure {
		t.Fatalf("OverallOutcome = %q, want partial failure", outcome.OverallOutcome)
	}
	assertSourceStatus(t, outcome.SourceSummaries, syncEngineSourceAppleMail, syncEngineSourceSucceeded)
	assertSourceStatus(t, outcome.SourceSummaries, syncEngineSourceIMessage, syncEngineSourceFailed)
}

func TestSyncEngineAC13SharedBlockerStopsCycle(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, blocker := range []syncEngineSharedBlocker{
		syncEngineBlockerMissingAPIURL,
		syncEngineBlockerMissingToken,
		syncEngineBlockerUnauthorized,
		syncEngineBlockerCorruptState,
		syncEngineBlockerDependencyUnavailable,
		syncEngineBlockerCancellation,
	} {
		t.Run(string(blocker), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:        syncEngineActionRun,
				Configured:    true,
				Paired:        true,
				SharedBlocker: blocker,
				Sources: []syncEngineSourceScript{
					{Name: syncEngineSourceAppleMail, Status: syncEngineSourceSucceeded},
					{Name: syncEngineSourceIMessage, Status: syncEngineSourceSucceeded},
				},
			})

			if outcome.OverallOutcome != syncEngineOutcomeBlocked && outcome.OverallOutcome != syncEngineOutcomeCanceled {
				t.Fatalf("OverallOutcome = %q, want blocked or canceled for %s", outcome.OverallOutcome, blocker)
			}
			if slices.Contains(outcome.SourceOrder, syncEngineSourceIMessage) && blocker != syncEngineBlockerCancellation {
				t.Fatalf("SourceOrder = %#v, want remaining source work skipped after shared blocker", outcome.SourceOrder)
			}
		})
	}
}

func TestSyncEngineAC14UnauthorizedPausesFutureSync(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, unauthorized := range []int{401, 403} {
		t.Run(fmt.Sprintf("status-%d", unauthorized), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:             syncEngineActionRun,
				Configured:         true,
				Paired:             true,
				BackgroundEnabled:  true,
				CloudResponseCode:  unauthorized,
				RevokedDeviceState: unauthorized == 403,
			})

			if !outcome.FutureScheduledPaused {
				t.Fatalf("FutureScheduledPaused = false, want future sync paused after unauthorized cloud state")
			}
			if outcome.UserActionRequired != true {
				t.Fatalf("UserActionRequired = false, want true after unauthorized cloud state")
			}
		})
	}
}

func TestSyncEngineAC15StopCancelsGracefully(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionStop,
		BackgroundEnabled: true,
		ActiveRun:         true,
	})

	if !outcome.FutureScheduledPaused {
		t.Fatalf("FutureScheduledPaused = false, want scheduled runs disabled")
	}
	if !outcome.CancellationRequested {
		t.Fatalf("CancellationRequested = false, want graceful cancellation request")
	}
	if outcome.OverallOutcome != syncEngineOutcomeCanceled && outcome.VisibleStatus != syncEngineVisibleCanceling {
		t.Fatalf("OverallOutcome=%q VisibleStatus=%q, want canceling/canceled state", outcome.OverallOutcome, outcome.VisibleStatus)
	}
}

func TestSyncEngineAC16SafeProgressSurvivesCancellation(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:              syncEngineActionRun,
		Configured:          true,
		Paired:              true,
		CancelAfterSafeWork: true,
		SafeWatermarkBefore: "mail-cursor-010",
		ProvenSafeWatermark: "mail-cursor-020",
		UnfinishedWork:      []string{"mail-message-021", "mail-message-022"},
	})

	if outcome.DurableWatermark != "mail-cursor-020" {
		t.Fatalf("DurableWatermark = %q, want already-safe watermark mail-cursor-020", outcome.DurableWatermark)
	}
	if !reflect.DeepEqual(outcome.RetryEligibleWork, []string{"mail-message-021", "mail-message-022"}) {
		t.Fatalf("RetryEligibleWork = %#v, want unfinished work preserved for retry", outcome.RetryEligibleWork)
	}
}

func TestSyncEngineAC17RunningStatus(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	startedAt := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:        syncEngineActionStatus,
		ActiveRun:     true,
		ActiveTrigger: syncEngineTriggerManual,
		StartedAt:     startedAt,
		ActiveSource:  syncEngineSourceAppleMail,
		ErrorDetails:  []string{"permission denied for /Users/daniel/Mail/V10; Bearer raw-token"},
	})

	status := outcome.Status
	if status.State != syncEngineRunStateSyncing || status.Trigger != syncEngineTriggerManual || !status.StartedAt.Equal(startedAt) {
		t.Fatalf("status = %#v, want syncing manual status with started time", status)
	}
	if status.ActiveSource != syncEngineSourceAppleMail {
		t.Fatalf("ActiveSource = %q, want Apple Mail", status.ActiveSource)
	}
	for _, field := range []int{status.Attempted, status.Created, status.Duplicate, status.Invalid, status.Quarantined, status.Errors} {
		if field < 0 {
			t.Fatalf("status counters must be present and non-negative: %#v", status)
		}
	}
	assertNoSyncEngineForbiddenDiagnostics(t, status.LatestError)
}

func TestSyncEngineAC18SourcePermissionDiagnostics(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, source := range []syncEngineSourceName{syncEngineSourceAppleMail, syncEngineSourceIMessage} {
		t.Run(string(source), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:     syncEngineActionRun,
				Configured: true,
				Paired:     true,
				Sources: []syncEngineSourceScript{
					{Name: source, Status: syncEngineSourceFailed, Failure: syncEngineFailurePermission, Diagnostic: "/Users/daniel/Library/Mail/V10/private.db"},
				},
			})

			summary := sourceSummaryByName(outcome.SourceSummaries, source)
			if summary.Status != syncEngineSourceFailed {
				t.Fatalf("source summary = %#v, want failed", summary)
			}
			if !strings.Contains(strings.ToLower(summary.Diagnostic), "permission") {
				t.Fatalf("diagnostic = %q, want generic permission diagnostic", summary.Diagnostic)
			}
			assertNoSyncEngineForbiddenDiagnostics(t, summary.Diagnostic)
		})
	}
}

func TestSyncEngineAC19PersistSupportHistory(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	history := make([]syncEngineRunSummary, 0, 55)
	for i := 0; i < 55; i++ {
		history = append(history, syncEngineRunSummary{
			ID:      fmt.Sprintf("run-%02d", i),
			Outcome: []syncEngineOutcome{syncEngineOutcomeSucceeded, syncEngineOutcomeFailed, syncEngineOutcomePartialFailure, syncEngineOutcomeCanceled}[i%4],
			Sources: []syncEngineSourceSummary{
				{Name: syncEngineSourceAppleMail, Status: syncEngineSourceSucceeded},
				{Name: syncEngineSourceIMessage, Status: syncEngineSourceFailed},
			},
		})
	}
	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:  syncEngineActionLoadDiagnostics,
		History: history,
	})

	if outcome.Diagnostics.Latest.ID == "" {
		t.Fatalf("latest diagnostics summary missing: %#v", outcome.Diagnostics)
	}
	if len(outcome.Diagnostics.Runs) != 50 {
		t.Fatalf("diagnostic run history length = %d, want last 50", len(outcome.Diagnostics.Runs))
	}
	for _, summary := range outcome.Diagnostics.Runs {
		if len(summary.Sources) == 0 {
			t.Fatalf("run summary missing source summaries: %#v", summary)
		}
	}
}

func TestSyncEngineAC20FixedV1Interval(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionSchedule,
		BackgroundEnabled: true,
		IntervalOverride:  30 * time.Second,
		InternalOverride:  false,
	})

	if outcome.ScheduledInterval != 5*time.Minute {
		t.Fatalf("ScheduledInterval = %s, want fixed production interval 5m", outcome.ScheduledInterval)
	}

	testOutcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:            syncEngineActionSchedule,
		BackgroundEnabled: true,
		IntervalOverride:  30 * time.Second,
		InternalOverride:  true,
	})
	if testOutcome.ScheduledInterval != 30*time.Second {
		t.Fatalf("test ScheduledInterval = %s, want internal override allowed", testOutcome.ScheduledInterval)
	}
}

func TestSyncEngineAC21DataIntegrityPrefersSkipOrRetryOverOverlap(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	for _, collision := range []syncEngineAction{
		syncEngineActionManual,
		syncEngineActionScheduledTick,
		syncEngineActionWake,
		syncEngineActionStartup,
	} {
		t.Run(string(collision), func(t *testing.T) {
			outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
				Action:     collision,
				Configured: true,
				Paired:     true,
				ActiveRun:  true,
				UnfinishedWork: []string{
					"mail-message-021",
					"imessage-099",
				},
			})

			if outcome.RunStarts != 0 || outcome.OverlappedWatermarkWork {
				t.Fatalf("RunStarts=%d OverlappedWatermarkWork=%v, want skip/retry instead of overlapping unsafe work", outcome.RunStarts, outcome.OverlappedWatermarkWork)
			}
			if len(outcome.RetryEligibleWork) > 0 && !reflect.DeepEqual(outcome.RetryEligibleWork, []string{"mail-message-021", "imessage-099"}) {
				t.Fatalf("RetryEligibleWork = %#v, want unfinished work unchanged", outcome.RetryEligibleWork)
			}
		})
	}
}

func TestSyncEngineAC22DiagnosticRedaction(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	outcome := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action: syncEngineActionRun,
		ErrorDetails: []string{
			"body: customer said secret terms",
			"Authorization: Bearer raw-device-token",
			"PAIR-SECRET-123",
			"Message-ID: <raw-header@example.test>",
			"/Users/daniel/Library/Messages/chat.db",
		},
	})

	for _, surface := range outcome.AllDiagnosticSurfaces() {
		assertNoSyncEngineForbiddenDiagnostics(t, surface)
	}
}

func TestSyncEngineAC23DeterministicSourceOrder(t *testing.T) {
	requireSyncEngineOrchestrationAcceptance(t)

	first := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:  syncEngineActionRun,
		Trigger: syncEngineTriggerScheduled,
		Sources: defaultSyncEngineSources(),
	})
	second := mustRunSyncEngineScenario(t, syncEngineScenario{
		Action:  syncEngineActionRun,
		Trigger: syncEngineTriggerScheduled,
		Sources: defaultSyncEngineSources(),
	})

	want := []syncEngineSourceName{syncEngineSourceAppleMail, syncEngineSourceIMessage}
	if !reflect.DeepEqual(first.SourceOrder, want) || !reflect.DeepEqual(second.SourceOrder, want) {
		t.Fatalf("source orders = %#v and %#v, want deterministic Mail-then-iMessage", first.SourceOrder, second.SourceOrder)
	}
}

type syncEngineAcceptanceHarness = syncengine.AcceptanceHarness

func newSyncEngineHarness(t *testing.T) syncEngineAcceptanceHarness {
	t.Helper()
	return syncengine.NewAcceptanceHarness()
}

func requireSyncEngineOrchestrationAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE") != "1" {
		t.Skip(pendingSyncEngineOrchestration)
	}
}

func mustRunSyncEngineScenario(t *testing.T, scenario syncEngineScenario) syncEngineOutcomeRecord {
	t.Helper()
	outcome, err := newSyncEngineHarness(t).RunScenario(context.Background(), scenario)
	if err != nil {
		expectSyncEngineGoodRed(t, err)
	}
	return outcome
}

func expectSyncEngineGoodRed(t *testing.T, err error) {
	t.Helper()
	if errors.Is(err, syncengine.ErrNotImplemented) {
		t.Fatalf("sync engine orchestration scaffold reached good red: %v", err)
	}
	t.Fatalf("sync engine orchestration acceptance failed for the wrong reason: %v", err)
}

type syncEngineScenario = syncengine.Scenario
type syncEngineOutcomeRecord = syncengine.OutcomeRecord
type syncEngineAction = syncengine.Action
type syncEngineTrigger = syncengine.Trigger
type syncEngineSourceName = syncengine.SourceName
type syncEngineSourceStatus = syncengine.SourceStatus
type syncEngineOutcome = syncengine.Outcome
type syncEngineVisibleStatus = syncengine.VisibleStatus
type syncEngineRunState = syncengine.RunState
type syncEngineFailureKind = syncengine.FailureKind
type syncEngineSharedBlocker = syncengine.SharedBlocker
type syncEngineSourceScript = syncengine.SourceScript
type syncEngineSourceSummary = syncengine.SourceSummary
type syncEngineRunSummary = syncengine.RunSummary
type syncEngineStatusSnapshot = syncengine.StatusSnapshot
type syncEngineDiagnosticsSnapshot = syncengine.DiagnosticsSnapshot

const (
	syncEngineActionStart           = syncengine.ActionStart
	syncEngineActionStartup         = syncengine.ActionStartup
	syncEngineActionWake            = syncengine.ActionWake
	syncEngineActionResume          = syncengine.ActionResume
	syncEngineActionScheduledTick   = syncengine.ActionScheduledTick
	syncEngineActionManual          = syncengine.ActionManual
	syncEngineActionRun             = syncengine.ActionRun
	syncEngineActionRunCompleted    = syncengine.ActionRunCompleted
	syncEngineActionStop            = syncengine.ActionStop
	syncEngineActionStatus          = syncengine.ActionStatus
	syncEngineActionLoadDiagnostics = syncengine.ActionLoadDiagnostics
	syncEngineActionSchedule        = syncengine.ActionSchedule

	syncEngineTriggerManual    = syncengine.TriggerManual
	syncEngineTriggerScheduled = syncengine.TriggerScheduled
	syncEngineTriggerStartup   = syncengine.TriggerStartup
	syncEngineTriggerWake      = syncengine.TriggerWake

	syncEngineSourceAppleMail = syncengine.SourceAppleMail
	syncEngineSourceIMessage  = syncengine.SourceIMessage

	syncEngineSourceSucceeded = syncengine.SourceSucceeded
	syncEngineSourceFailed    = syncengine.SourceFailed
	syncEngineSourceSkipped   = syncengine.SourceSkipped
	syncEngineSourceCanceled  = syncengine.SourceCanceled

	syncEngineOutcomeSucceeded      = syncengine.OutcomeSucceeded
	syncEngineOutcomePartialFailure = syncengine.OutcomePartialFailure
	syncEngineOutcomeFailed         = syncengine.OutcomeFailed
	syncEngineOutcomeCanceled       = syncengine.OutcomeCanceled
	syncEngineOutcomeSkipped        = syncengine.OutcomeSkipped
	syncEngineOutcomeAlreadyRunning = syncengine.OutcomeAlreadyRunning
	syncEngineOutcomeBlocked        = syncengine.OutcomeBlocked

	syncEngineVisibleAlreadyRunning = syncengine.VisibleAlreadyRunning
	syncEngineVisibleCanceling      = syncengine.VisibleCanceling

	syncEngineRunStateSyncing = syncengine.RunStateSyncing

	syncEngineFailureReader     = syncengine.FailureReader
	syncEngineFailurePermission = syncengine.FailurePermission
	syncEngineFailureUpload     = syncengine.FailureUpload

	syncEngineBlockerMissingAPIURL         = syncengine.BlockerMissingAPIURL
	syncEngineBlockerMissingToken          = syncengine.BlockerMissingToken
	syncEngineBlockerUnauthorized          = syncengine.BlockerUnauthorized
	syncEngineBlockerCorruptState          = syncengine.BlockerCorruptState
	syncEngineBlockerDependencyUnavailable = syncengine.BlockerDependencyUnavailable
	syncEngineBlockerCancellation          = syncengine.BlockerCancellation
)

func defaultSyncEngineSources() []syncEngineSourceScript {
	return []syncEngineSourceScript{
		{Name: syncEngineSourceAppleMail, Status: syncEngineSourceSucceeded},
		{Name: syncEngineSourceIMessage, Status: syncEngineSourceSucceeded},
	}
}

func assertSourceStatus(t *testing.T, summaries []syncEngineSourceSummary, name syncEngineSourceName, want syncEngineSourceStatus) {
	t.Helper()
	if got := sourceSummaryByName(summaries, name); got.Status != want {
		t.Fatalf("%s status = %q, want %q; summaries=%#v", name, got.Status, want, summaries)
	}
}

func sourceSummaryByName(summaries []syncEngineSourceSummary, name syncEngineSourceName) syncEngineSourceSummary {
	for _, summary := range summaries {
		if summary.Name == name {
			return summary
		}
	}
	return syncEngineSourceSummary{}
}

func assertNoSyncEngineForbiddenDiagnostics(t *testing.T, text string) {
	t.Helper()
	for _, forbidden := range []string{
		"customer said secret terms",
		"Bearer raw-device-token",
		"raw-device-token",
		"PAIR-SECRET-123",
		"Message-ID:",
		"raw-header@example.test",
		"/Users/daniel",
		"Library/Mail",
		"Library/Messages",
		"chat.db",
		"private.db",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("diagnostic surface leaked forbidden string %q in %q", forbidden, text)
		}
	}
}
