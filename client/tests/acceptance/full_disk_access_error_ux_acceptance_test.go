package acceptance

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/sourceaccess"
)

const pendingFullDiskAccessErrorUX = "pending: Full Disk Access + Error UX not yet implemented"

type fdaSource string

const (
	fdaSourceAppleMail fdaSource = "Apple Mail"
	fdaSourceMessages  fdaSource = "Messages"
)

type fdaAccessState string

const (
	fdaStateNotChecked              fdaAccessState = "Not checked"
	fdaStateChecking                fdaAccessState = "Checking"
	fdaStateReady                   fdaAccessState = "Ready"
	fdaStateNeedsFullDiskAccess     fdaAccessState = "Needs Full Disk Access"
	fdaStateSourceDataUnavailable   fdaAccessState = "Source data unavailable"
	fdaStateUnsupportedSourceLayout fdaAccessState = "Unsupported source layout"
	fdaStateTemporarilyUnavailable  fdaAccessState = "Temporarily unavailable"
	fdaStateError                   fdaAccessState = "Error"
)

type fdaAction string

const (
	fdaActionStartup          fdaAction = "startup"
	fdaActionBeforeManualSync fdaAction = "before_manual_sync"
	fdaActionBeforeScheduled  fdaAction = "before_scheduled_sync"
	fdaActionForeground       fdaAction = "foreground"
	fdaActionRetry            fdaAction = "retry"
	fdaActionRenderChecklist  fdaAction = "render_checklist"
	fdaActionCheckAccess      fdaAction = "check_access"
	fdaActionRenderSource     fdaAction = "render_source"
	fdaActionOpenSettings     fdaAction = "open_settings"
	fdaActionRunSync          fdaAction = "run_sync"
	fdaActionDiagnostics      fdaAction = "diagnostics"
	fdaActionAccessCheck      fdaAction = "access_check"
	fdaActionHandleFailure    fdaAction = "handle_failure"
)

type fdaScenario struct {
	Action                     fdaAction
	Configured                 bool
	Paired                     bool
	FirstSync                  bool
	StaleAccessState           bool
	ReturnedToForeground       bool
	MacSupportsSettingsPane    bool
	ForcedFailure              string
	Now                        time.Time
	Elapsed                    time.Duration
	ExistingSummaries          int
	SourceStates               map[fdaSource]fdaAccessState
	ProbeResults               map[fdaSource]fdaProbeResult
	SensitiveValues            []string
	SystemSettingsOpenFailures []string
	LocalPersistenceFailures   []string
}

type fdaProbeResult struct {
	State                  fdaAccessState
	CanOpenReadOnly        bool
	RequiredSchemaPresent  bool
	SourceDataPresent      bool
	TransientFailure       bool
	UnexpectedFailure      bool
	ReadOnlyOpenAttempted  bool
	GlobalPermissionClaim  bool
	ScannedRows            int
	CountedRows            int
	ExtractedRows          int
	DisplayedContentRows   int
	UploadedRows           int
	ModifiedSourceDatabase bool
}

type fdaOutcome struct {
	SourceStates                  map[fdaSource]fdaAccessState
	ProbeResults                  map[fdaSource]fdaProbeResult
	VisibleCopy                   map[fdaSource][]string
	SourceActions                 map[fdaSource][]string
	TopLevelStatus                string
	CheckStarted                  bool
	CheckFinished                 bool
	CheckBeforeSync               bool
	CheckBeforePairing            bool
	ChecklistShown                bool
	NetworkCalls                  int
	CloudConfigRequired           bool
	ExtractionWork                int
	UploadWork                    int
	SyncedSources                 []fdaSource
	SkippedSources                map[fdaSource]string
	SettingsPaneOpened            bool
	FallbackInstructionsShown     bool
	RestartGuidanceShown          bool
	RecoverableErrorShown         bool
	Crashed                       bool
	VisibleStatusUpdatedAt        time.Time
	VisibleUpdateLatency          time.Duration
	LastSuccessfulAccessCheckTime map[fdaSource]time.Time
	PersistedLatestStates         map[fdaSource]fdaAccessState
	PersistedAccessCheckSummaries []fdaAccessSummary
	Diagnostics                   string
	AccessibilityLabels           []string
}

type fdaAccessSummary struct {
	Source          fdaSource
	State           fdaAccessState
	CheckedAt       time.Time
	FailureCategory string
}

func TestFullDiskAccessAC1PerSourceAccessStates(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionAccessCheck,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceAppleMail: {State: fdaStateReady},
			fdaSourceMessages:  {State: fdaStateNeedsFullDiskAccess},
		},
	})

	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateReady)
	assertFDAState(t, outcome, fdaSourceMessages, fdaStateNeedsFullDiskAccess)
	assertFDAAllowedState(t, outcome.SourceStates[fdaSourceAppleMail])
	assertFDAAllowedState(t, outcome.SourceStates[fdaSourceMessages])
}

func TestFullDiskAccessAC2EvidenceBasedPermissionReporting(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionAccessCheck,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceAppleMail: {State: fdaStateReady, CanOpenReadOnly: true, ReadOnlyOpenAttempted: true},
			fdaSourceMessages:  {State: fdaStateNeedsFullDiskAccess, CanOpenReadOnly: false, ReadOnlyOpenAttempted: true},
		},
	})

	for source, probe := range outcome.ProbeResults {
		if !probe.ReadOnlyOpenAttempted {
			t.Fatalf("%s probe did not record read-only open evidence", source)
		}
		if probe.GlobalPermissionClaim {
			t.Fatalf("%s probe claimed global Full Disk Access instead of source evidence", source)
		}
	}
}

func TestFullDiskAccessAC3StartupAccessCheckDoesNotScanOrUpload(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{Action: fdaActionStartup})

	if !outcome.CheckStarted || !outcome.CheckFinished {
		t.Fatalf("startup check started=%v finished=%v, want completed access refresh", outcome.CheckStarted, outcome.CheckFinished)
	}
	assertFDANoMessageWork(t, outcome)
}

func TestFullDiskAccessAC4PreSyncAccessCheckRunsOnlyReadySources(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	for _, action := range []fdaAction{fdaActionBeforeManualSync, fdaActionBeforeScheduled} {
		t.Run(string(action), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:           action,
				Configured:       true,
				Paired:           true,
				StaleAccessState: true,
				SourceStates: map[fdaSource]fdaAccessState{
					fdaSourceAppleMail: fdaStateReady,
					fdaSourceMessages:  fdaStateNeedsFullDiskAccess,
				},
			})

			if !outcome.CheckBeforeSync {
				t.Fatalf("CheckBeforeSync = false, want access check before sync")
			}
			assertFDASyncedSources(t, outcome, []fdaSource{fdaSourceAppleMail})
			assertFDASkipped(t, outcome, fdaSourceMessages)
		})
	}
}

func TestFullDiskAccessAC5ForegroundAndRetryRefreshVisibleStatus(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	for _, action := range []fdaAction{fdaActionForeground, fdaActionRetry} {
		t.Run(string(action), func(t *testing.T) {
			now := time.Date(2026, 6, 23, 12, 0, 0, 0, time.UTC)
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:               action,
				ReturnedToForeground: action == fdaActionForeground,
				Now:                  now,
				SourceStates: map[fdaSource]fdaAccessState{
					fdaSourceAppleMail: fdaStateNeedsFullDiskAccess,
					fdaSourceMessages:  fdaStateReady,
				},
				ProbeResults: map[fdaSource]fdaProbeResult{
					fdaSourceAppleMail: {State: fdaStateReady, CanOpenReadOnly: true},
					fdaSourceMessages:  {State: fdaStateReady, CanOpenReadOnly: true},
				},
			})

			if !outcome.CheckStarted || !outcome.CheckFinished {
				t.Fatalf("refresh check started=%v finished=%v, want completed refresh", outcome.CheckStarted, outcome.CheckFinished)
			}
			assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateReady)
			if outcome.VisibleStatusUpdatedAt.Before(now) {
				t.Fatalf("visible status updated at %s, want at or after retry/foreground time %s", outcome.VisibleStatusUpdatedAt, now)
			}
		})
	}
}

func TestFullDiskAccessAC6RestartGuidanceAfterFailedRetry(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRetry,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceAppleMail: {State: fdaStateNeedsFullDiskAccess, CanOpenReadOnly: false},
		},
	})

	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateNeedsFullDiskAccess)
	if !outcome.RestartGuidanceShown {
		t.Fatalf("RestartGuidanceShown = false, want quit/reopen guidance after failed retry")
	}
}

func TestFullDiskAccessAC7ProactiveAccessChecklist(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action:     fdaActionRenderChecklist,
		Configured: true,
		Paired:     true,
		FirstSync:  true,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateReady,
			fdaSourceMessages:  fdaStateNeedsFullDiskAccess,
		},
	})

	if !outcome.ChecklistShown {
		t.Fatalf("ChecklistShown = false, want proactive checklist before first sync")
	}
	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateReady)
	assertFDAState(t, outcome, fdaSourceMessages, fdaStateNeedsFullDiskAccess)
	assertFDAHasAction(t, outcome, fdaSourceMessages, "open_system_settings")
}

func TestFullDiskAccessAC8CheckAccessBeforePairingNeedsNoCloud(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action:     fdaActionCheckAccess,
		Configured: false,
		Paired:     false,
	})

	if !outcome.CheckBeforePairing {
		t.Fatalf("CheckBeforePairing = false, want local access checks before pairing")
	}
	if outcome.CloudConfigRequired || outcome.NetworkCalls != 0 {
		t.Fatalf("cloud required=%v network calls=%d, want no cloud dependency", outcome.CloudConfigRequired, outcome.NetworkCalls)
	}
}

func TestFullDiskAccessAC9PermissionRecoveryUX(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	for _, source := range []fdaSource{fdaSourceAppleMail, fdaSourceMessages} {
		t.Run(string(source), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:       fdaActionRenderSource,
				SourceStates: map[fdaSource]fdaAccessState{source: fdaStateNeedsFullDiskAccess},
			})

			assertFDACopyContains(t, outcome, source, string(source))
			assertFDAHasAction(t, outcome, source, "open_system_settings")
			assertFDAHasAction(t, outcome, source, "retry_access_check")
		})
	}
}

func TestFullDiskAccessAC10OpenSystemSettingsWithFallback(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	tests := []struct {
		name             string
		supportsPane     bool
		wantOpened       bool
		wantInstructions bool
	}{
		{name: "deep link supported", supportsPane: true, wantOpened: true},
		{name: "fallback instructions", supportsPane: false, wantInstructions: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:                  fdaActionOpenSettings,
				MacSupportsSettingsPane: tt.supportsPane,
			})

			if outcome.SettingsPaneOpened != tt.wantOpened {
				t.Fatalf("SettingsPaneOpened=%v, want %v", outcome.SettingsPaneOpened, tt.wantOpened)
			}
			if outcome.FallbackInstructionsShown != tt.wantInstructions {
				t.Fatalf("FallbackInstructionsShown=%v, want %v", outcome.FallbackInstructionsShown, tt.wantInstructions)
			}
		})
	}
}

func TestFullDiskAccessAC11SourceSpecificCopy(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	tests := []struct {
		source fdaSource
		want   []string
	}{
		{source: fdaSourceAppleMail, want: []string{"Apple Mail", "Mail data", "Full Disk Access"}},
		{source: fdaSourceMessages, want: []string{"Messages", "Messages data", "Full Disk Access"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.source), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:       fdaActionRenderSource,
				SourceStates: map[fdaSource]fdaAccessState{tt.source: fdaStateNeedsFullDiskAccess},
			})

			for _, want := range tt.want {
				assertFDACopyContains(t, outcome, tt.source, want)
			}
		})
	}
}

func TestFullDiskAccessAC12PartialAccessSync(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	blockedStates := []fdaAccessState{
		fdaStateNeedsFullDiskAccess,
		fdaStateUnsupportedSourceLayout,
		fdaStateTemporarilyUnavailable,
		fdaStateError,
	}
	for _, blockedState := range blockedStates {
		t.Run(string(blockedState), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action: fdaActionRunSync,
				SourceStates: map[fdaSource]fdaAccessState{
					fdaSourceAppleMail: fdaStateReady,
					fdaSourceMessages:  blockedState,
				},
			})

			assertFDASyncedSources(t, outcome, []fdaSource{fdaSourceAppleMail})
			assertFDASkipped(t, outcome, fdaSourceMessages)
		})
	}
}

func TestFullDiskAccessAC13AllSourcesBlocked(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRunSync,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateNeedsFullDiskAccess,
			fdaSourceMessages:  fdaStateUnsupportedSourceLayout,
		},
	})

	if outcome.TopLevelStatus != "Access needed" {
		t.Fatalf("TopLevelStatus = %q, want Access needed", outcome.TopLevelStatus)
	}
	assertFDANoMessageWork(t, outcome)
}

func TestFullDiskAccessAC14PartialAccessTopLevelStatus(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRenderChecklist,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateReady,
			fdaSourceMessages:  fdaStateNeedsFullDiskAccess,
		},
	})

	if outcome.TopLevelStatus != "Partial access" {
		t.Fatalf("TopLevelStatus = %q, want Partial access", outcome.TopLevelStatus)
	}
	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateReady)
	assertFDAState(t, outcome, fdaSourceMessages, fdaStateNeedsFullDiskAccess)
}

func TestFullDiskAccessAC15NeutralUnavailableSource(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionAccessCheck,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceMessages: {State: fdaStateSourceDataUnavailable, SourceDataPresent: false},
		},
	})

	assertFDAState(t, outcome, fdaSourceMessages, fdaStateSourceDataUnavailable)
	assertFDACopyContains(t, outcome, fdaSourceMessages, "not set up")
	if strings.Contains(strings.ToLower(strings.Join(outcome.VisibleCopy[fdaSourceMessages], " ")), "error") {
		t.Fatalf("unavailable source copy = %#v, want neutral copy without error framing", outcome.VisibleCopy[fdaSourceMessages])
	}
}

func TestFullDiskAccessAC16UnsupportedLayout(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRenderSource,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateUnsupportedSourceLayout,
		},
	})

	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateUnsupportedSourceLayout)
	assertFDACopyContains(t, outcome, fdaSourceAppleMail, "not supported yet")
	assertFDAHasAction(t, outcome, fdaSourceAppleMail, "copy_diagnostics")
}

func TestFullDiskAccessAC17TemporarilyUnavailable(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionAccessCheck,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceAppleMail: {State: fdaStateTemporarilyUnavailable, TransientFailure: true},
		},
	})

	assertFDAState(t, outcome, fdaSourceAppleMail, fdaStateTemporarilyUnavailable)
	assertFDACopyContains(t, outcome, fdaSourceAppleMail, "retry later")
	assertFDAHasAction(t, outcome, fdaSourceAppleMail, "retry_access_check")
}

func TestFullDiskAccessAC18UnexpectedSourceError(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRenderSource,
		ProbeResults: map[fdaSource]fdaProbeResult{
			fdaSourceMessages: {State: fdaStateError, UnexpectedFailure: true},
		},
	})

	assertFDAState(t, outcome, fdaSourceMessages, fdaStateError)
	assertFDAHasAction(t, outcome, fdaSourceMessages, "retry_access_check")
	assertFDAHasAction(t, outcome, fdaSourceMessages, "copy_diagnostics")
	assertFDADoesNotLeak(t, outcome.Diagnostics, []string{"/Users/alice/Library/Messages/chat.db", "private message"})
}

func TestFullDiskAccessAC19MetadataOnlyAccessChecks(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{Action: fdaActionAccessCheck})

	for source, probe := range outcome.ProbeResults {
		if !probe.ReadOnlyOpenAttempted {
			t.Fatalf("%s ReadOnlyOpenAttempted = false, want probe-only openability check", source)
		}
		if probe.ScannedRows != 0 || probe.CountedRows != 0 || probe.ExtractedRows != 0 || probe.DisplayedContentRows != 0 || probe.UploadedRows != 0 {
			t.Fatalf("%s probe did message work: %#v", source, probe)
		}
	}
	assertFDANoMessageWork(t, outcome)
}

func TestFullDiskAccessAC20PersistAccessDiagnostics(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action:            fdaActionDiagnostics,
		ExistingSummaries: 75,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateReady,
			fdaSourceMessages:  fdaStateNeedsFullDiskAccess,
		},
	})

	assertFDAStateInMap(t, outcome.PersistedLatestStates, fdaSourceAppleMail, fdaStateReady)
	assertFDAStateInMap(t, outcome.PersistedLatestStates, fdaSourceMessages, fdaStateNeedsFullDiskAccess)
	if len(outcome.PersistedAccessCheckSummaries) != 50 {
		t.Fatalf("persisted summaries = %d, want last 50", len(outcome.PersistedAccessCheckSummaries))
	}
}

func TestFullDiskAccessAC21CopyDiagnostics(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionDiagnostics,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateNeedsFullDiskAccess,
		},
	})

	for _, want := range []string{
		"Apple Mail",
		"Needs Full Disk Access",
		"last checked",
		"last successful access check",
		"failure category",
		"macOS",
		"bundle",
		"expected path category",
	} {
		if !strings.Contains(outcome.Diagnostics, want) {
			t.Fatalf("diagnostics missing %q: %q", want, outcome.Diagnostics)
		}
	}
}

func TestFullDiskAccessAC22PrivacySafeDiagnostics(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	sensitive := []string{
		"private message body",
		"raw SQL row",
		"/Users/alice/Library/Mail/V10/MailData/Envelope Index",
		"/Users/alice/Library/Messages/Attachments/photo.jpg",
		"Bearer raw-device-token",
		"PAIR-123456",
		"Message-ID: <secret@example.test>",
		"unrelated database content",
	}
	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action:          fdaActionDiagnostics,
		SensitiveValues: sensitive,
	})

	assertFDADoesNotLeak(t, outcome.Diagnostics, sensitive)
	for source, copyLines := range outcome.VisibleCopy {
		assertFDADoesNotLeak(t, strings.Join(copyLines, "\n"), sensitive)
		if strings.Contains(strings.Join(copyLines, "\n"), "/Users/") {
			t.Fatalf("%s copy leaked private path: %#v", source, copyLines)
		}
	}
}

func TestFullDiskAccessAC23ReadOnlyProbing(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{Action: fdaActionAccessCheck})

	for source, probe := range outcome.ProbeResults {
		if !probe.ReadOnlyOpenAttempted {
			t.Fatalf("%s ReadOnlyOpenAttempted = false", source)
		}
		if probe.ModifiedSourceDatabase {
			t.Fatalf("%s ModifiedSourceDatabase = true, want read-only probing", source)
		}
	}
}

func TestFullDiskAccessAC24FastUIFeedback(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	for _, action := range []fdaAction{fdaActionCheckAccess, fdaActionRetry} {
		t.Run(string(action), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:  action,
				Elapsed: 1500 * time.Millisecond,
			})

			if outcome.Elapsed() > 2*time.Second {
				t.Fatalf("visible update latency = %s, want <= 2s excluding OS/disk delays", outcome.Elapsed())
			}
		})
	}
}

func TestFullDiskAccessAC25RecoverableFailureUX(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	for _, failure := range []string{
		"access_check_failed",
		"diagnostics_persistence_failed",
		"system_settings_open_failed",
		"local_state_storage_failed",
	} {
		t.Run(failure, func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action:        fdaActionHandleFailure,
				ForcedFailure: failure,
			})

			if outcome.Crashed {
				t.Fatalf("Crashed = true, want recoverable failure")
			}
			if !outcome.RecoverableErrorShown {
				t.Fatalf("RecoverableErrorShown = false for %s", failure)
			}
		})
	}
}

func TestFullDiskAccessAC26Accessibility(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action: fdaActionRenderChecklist,
		SourceStates: map[fdaSource]fdaAccessState{
			fdaSourceAppleMail: fdaStateNeedsFullDiskAccess,
			fdaSourceMessages:  fdaStateReady,
		},
	})

	for _, want := range []string{
		"Apple Mail access state",
		"Messages access state",
		"Open System Settings for Apple Mail",
		"Retry Apple Mail access check",
		"Copy Apple Mail diagnostics",
	} {
		if !slices.Contains(outcome.AccessibilityLabels, want) {
			t.Fatalf("accessibility labels = %#v, missing %q", outcome.AccessibilityLabels, want)
		}
	}
}

func requireFullDiskAccessErrorUXAcceptance(t *testing.T) {
	t.Helper()

	if os.Getenv("FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE") != "1" {
		t.Skip(pendingFullDiskAccessErrorUX)
	}
}

func mustRunFullDiskAccessScenario(t *testing.T, scenario fdaScenario) fdaOutcome {
	t.Helper()

	outcome, err := sourceaccess.NewAcceptanceHarness().RunScenario(context.Background(), toSourceAccessScenario(scenario))
	if err != nil {
		expectFullDiskAccessGoodRed(t, err)
	}
	return fromSourceAccessOutcome(outcome)
}

func expectFullDiskAccessGoodRed(t *testing.T, err error) {
	t.Helper()
	if errors.Is(err, sourceaccess.ErrNotImplemented) {
		t.Fatalf("full disk access scaffold reached good red: %v", err)
	}
	t.Fatalf("full disk access acceptance failed for the wrong reason: %v", err)
}

func toSourceAccessScenario(scenario fdaScenario) sourceaccess.Scenario {
	return sourceaccess.Scenario{
		Action:                     sourceaccess.Action(scenario.Action),
		Configured:                 scenario.Configured,
		Paired:                     scenario.Paired,
		FirstSync:                  scenario.FirstSync,
		StaleAccessState:           scenario.StaleAccessState,
		ReturnedToForeground:       scenario.ReturnedToForeground,
		MacSupportsSettingsPane:    scenario.MacSupportsSettingsPane,
		ForcedFailure:              scenario.ForcedFailure,
		Now:                        scenario.Now,
		Elapsed:                    scenario.Elapsed,
		ExistingSummaries:          scenario.ExistingSummaries,
		SourceStates:               toSourceAccessStates(scenario.SourceStates),
		ProbeResults:               toSourceAccessProbeResults(scenario.ProbeResults),
		SensitiveValues:            scenario.SensitiveValues,
		SystemSettingsOpenFailures: scenario.SystemSettingsOpenFailures,
		LocalPersistenceFailures:   scenario.LocalPersistenceFailures,
	}
}

func toSourceAccessStates(states map[fdaSource]fdaAccessState) map[sourceaccess.SourceName]sourceaccess.AccessState {
	if states == nil {
		return nil
	}
	out := make(map[sourceaccess.SourceName]sourceaccess.AccessState, len(states))
	for source, state := range states {
		out[sourceaccess.SourceName(source)] = sourceaccess.AccessState(state)
	}
	return out
}

func toSourceAccessProbeResults(results map[fdaSource]fdaProbeResult) map[sourceaccess.SourceName]sourceaccess.ProbeResult {
	if results == nil {
		return nil
	}
	out := make(map[sourceaccess.SourceName]sourceaccess.ProbeResult, len(results))
	for source, result := range results {
		out[sourceaccess.SourceName(source)] = sourceaccess.ProbeResult{
			State:                  sourceaccess.AccessState(result.State),
			CanOpenReadOnly:        result.CanOpenReadOnly,
			RequiredSchemaPresent:  result.RequiredSchemaPresent,
			SourceDataPresent:      result.SourceDataPresent,
			TransientFailure:       result.TransientFailure,
			UnexpectedFailure:      result.UnexpectedFailure,
			ReadOnlyOpenAttempted:  result.ReadOnlyOpenAttempted,
			GlobalPermissionClaim:  result.GlobalPermissionClaim,
			ScannedRows:            result.ScannedRows,
			CountedRows:            result.CountedRows,
			ExtractedRows:          result.ExtractedRows,
			DisplayedContentRows:   result.DisplayedContentRows,
			UploadedRows:           result.UploadedRows,
			ModifiedSourceDatabase: result.ModifiedSourceDatabase,
		}
	}
	return out
}

func fromSourceAccessOutcome(outcome sourceaccess.Outcome) fdaOutcome {
	return fdaOutcome{
		SourceStates:                  fromSourceAccessStates(outcome.SourceStates),
		ProbeResults:                  fromSourceAccessProbeResults(outcome.ProbeResults),
		VisibleCopy:                   fromSourceAccessStringMap(outcome.VisibleCopy),
		SourceActions:                 fromSourceAccessStringMap(outcome.SourceActions),
		TopLevelStatus:                outcome.TopLevelStatus,
		CheckStarted:                  outcome.CheckStarted,
		CheckFinished:                 outcome.CheckFinished,
		CheckBeforeSync:               outcome.CheckBeforeSync,
		CheckBeforePairing:            outcome.CheckBeforePairing,
		ChecklistShown:                outcome.ChecklistShown,
		NetworkCalls:                  outcome.NetworkCalls,
		CloudConfigRequired:           outcome.CloudConfigRequired,
		ExtractionWork:                outcome.ExtractionWork,
		UploadWork:                    outcome.UploadWork,
		SyncedSources:                 fromSourceAccessSourceList(outcome.SyncedSources),
		SkippedSources:                fromSourceAccessSkipped(outcome.SkippedSources),
		SettingsPaneOpened:            outcome.SettingsPaneOpened,
		FallbackInstructionsShown:     outcome.FallbackInstructionsShown,
		RestartGuidanceShown:          outcome.RestartGuidanceShown,
		RecoverableErrorShown:         outcome.RecoverableErrorShown,
		Crashed:                       outcome.Crashed,
		VisibleStatusUpdatedAt:        outcome.VisibleStatusUpdatedAt,
		VisibleUpdateLatency:          outcome.VisibleUpdateLatency,
		LastSuccessfulAccessCheckTime: fromSourceAccessTimes(outcome.LastSuccessfulAccessCheckTime),
		PersistedLatestStates:         fromSourceAccessStates(outcome.PersistedLatestStates),
		PersistedAccessCheckSummaries: fromSourceAccessSummaries(outcome.PersistedAccessCheckSummaries),
		Diagnostics:                   outcome.Diagnostics,
		AccessibilityLabels:           outcome.AccessibilityLabels,
	}
}

func fromSourceAccessStates(states map[sourceaccess.SourceName]sourceaccess.AccessState) map[fdaSource]fdaAccessState {
	if states == nil {
		return nil
	}
	out := make(map[fdaSource]fdaAccessState, len(states))
	for source, state := range states {
		out[fdaSource(source)] = fdaAccessState(state)
	}
	return out
}

func fromSourceAccessProbeResults(results map[sourceaccess.SourceName]sourceaccess.ProbeResult) map[fdaSource]fdaProbeResult {
	if results == nil {
		return nil
	}
	out := make(map[fdaSource]fdaProbeResult, len(results))
	for source, result := range results {
		out[fdaSource(source)] = fdaProbeResult{
			State:                  fdaAccessState(result.State),
			CanOpenReadOnly:        result.CanOpenReadOnly,
			RequiredSchemaPresent:  result.RequiredSchemaPresent,
			SourceDataPresent:      result.SourceDataPresent,
			TransientFailure:       result.TransientFailure,
			UnexpectedFailure:      result.UnexpectedFailure,
			ReadOnlyOpenAttempted:  result.ReadOnlyOpenAttempted,
			GlobalPermissionClaim:  result.GlobalPermissionClaim,
			ScannedRows:            result.ScannedRows,
			CountedRows:            result.CountedRows,
			ExtractedRows:          result.ExtractedRows,
			DisplayedContentRows:   result.DisplayedContentRows,
			UploadedRows:           result.UploadedRows,
			ModifiedSourceDatabase: result.ModifiedSourceDatabase,
		}
	}
	return out
}

func fromSourceAccessStringMap(values map[sourceaccess.SourceName][]string) map[fdaSource][]string {
	if values == nil {
		return nil
	}
	out := make(map[fdaSource][]string, len(values))
	for source, value := range values {
		out[fdaSource(source)] = value
	}
	return out
}

func fromSourceAccessSourceList(sources []sourceaccess.SourceName) []fdaSource {
	if sources == nil {
		return nil
	}
	out := make([]fdaSource, 0, len(sources))
	for _, source := range sources {
		out = append(out, fdaSource(source))
	}
	return out
}

func fromSourceAccessSkipped(skipped map[sourceaccess.SourceName]string) map[fdaSource]string {
	if skipped == nil {
		return nil
	}
	out := make(map[fdaSource]string, len(skipped))
	for source, reason := range skipped {
		out[fdaSource(source)] = reason
	}
	return out
}

func fromSourceAccessTimes(times map[sourceaccess.SourceName]time.Time) map[fdaSource]time.Time {
	if times == nil {
		return nil
	}
	out := make(map[fdaSource]time.Time, len(times))
	for source, checkedAt := range times {
		out[fdaSource(source)] = checkedAt
	}
	return out
}

func fromSourceAccessSummaries(summaries []sourceaccess.Summary) []fdaAccessSummary {
	if summaries == nil {
		return nil
	}
	out := make([]fdaAccessSummary, 0, len(summaries))
	for _, summary := range summaries {
		out = append(out, fdaAccessSummary{
			Source:          fdaSource(summary.Source),
			State:           fdaAccessState(summary.State),
			CheckedAt:       summary.CheckedAt,
			FailureCategory: summary.FailureCategory,
		})
	}
	return out
}

func (outcome fdaOutcome) Elapsed() time.Duration {
	return outcome.VisibleUpdateLatency
}

func assertFDAState(t *testing.T, outcome fdaOutcome, source fdaSource, want fdaAccessState) {
	t.Helper()

	assertFDAStateInMap(t, outcome.SourceStates, source, want)
}

func assertFDAStateInMap(t *testing.T, states map[fdaSource]fdaAccessState, source fdaSource, want fdaAccessState) {
	t.Helper()

	if states[source] != want {
		t.Fatalf("%s state = %q, want %q", source, states[source], want)
	}
}

func assertFDAAllowedState(t *testing.T, state fdaAccessState) {
	t.Helper()

	allowed := []fdaAccessState{
		fdaStateNotChecked,
		fdaStateChecking,
		fdaStateReady,
		fdaStateNeedsFullDiskAccess,
		fdaStateSourceDataUnavailable,
		fdaStateUnsupportedSourceLayout,
		fdaStateTemporarilyUnavailable,
		fdaStateError,
	}
	if !slices.Contains(allowed, state) {
		t.Fatalf("state = %q, want one of %#v", state, allowed)
	}
}

func assertFDAHasAction(t *testing.T, outcome fdaOutcome, source fdaSource, want string) {
	t.Helper()

	if !slices.Contains(outcome.SourceActions[source], want) {
		t.Fatalf("%s actions = %#v, missing %q", source, outcome.SourceActions[source], want)
	}
}

func assertFDACopyContains(t *testing.T, outcome fdaOutcome, source fdaSource, want string) {
	t.Helper()

	if !strings.Contains(strings.Join(outcome.VisibleCopy[source], "\n"), want) {
		t.Fatalf("%s copy = %#v, missing %q", source, outcome.VisibleCopy[source], want)
	}
}

func assertFDASyncedSources(t *testing.T, outcome fdaOutcome, want []fdaSource) {
	t.Helper()

	if !slices.Equal(outcome.SyncedSources, want) {
		t.Fatalf("SyncedSources = %#v, want %#v", outcome.SyncedSources, want)
	}
}

func assertFDASkipped(t *testing.T, outcome fdaOutcome, source fdaSource) {
	t.Helper()

	if outcome.SkippedSources[source] == "" {
		t.Fatalf("%s was not skipped with source-specific status: %#v", source, outcome.SkippedSources)
	}
}

func assertFDANoMessageWork(t *testing.T, outcome fdaOutcome) {
	t.Helper()

	if outcome.ExtractionWork != 0 || outcome.UploadWork != 0 {
		t.Fatalf("message work extraction=%d upload=%d, want none", outcome.ExtractionWork, outcome.UploadWork)
	}
	for source, probe := range outcome.ProbeResults {
		if probe.ScannedRows != 0 || probe.CountedRows != 0 || probe.ExtractedRows != 0 || probe.DisplayedContentRows != 0 || probe.UploadedRows != 0 {
			t.Fatalf("%s probe did message work: %#v", source, probe)
		}
	}
}

func assertFDADoesNotLeak(t *testing.T, surface string, sensitive []string) {
	t.Helper()

	for _, value := range sensitive {
		if value != "" && strings.Contains(surface, value) {
			t.Fatalf("surface leaked sensitive value %q in %q", value, surface)
		}
	}
}
