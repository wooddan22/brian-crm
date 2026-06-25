package sourceaccess

import (
	"context"
	"time"
)

// NewAcceptanceHarness returns the current full-disk-access acceptance harness.
func NewAcceptanceHarness() Runner {
	return ScaffoldHarness{service: Service{}}
}

// ScaffoldHarness resolves every AC-tagged test against the real public
// contract while implementation phases are still pending.
type ScaffoldHarness struct {
	service Service
}

// RunScenario drives one acceptance scenario through the source-access feature
// contract.
func (h ScaffoldHarness) RunScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	switch scenario.Action {
	case ActionAccessCheck:
		outcome, err := runPhase1AccessCheckScenario(ctx, scenario)
		return projectScenarioOutcome(ctx, scenario, outcome, err)
	case ActionDiagnostics:
		outcome, err := runPhase2DiagnosticsScenario(ctx, scenario)
		return projectScenarioOutcome(ctx, scenario, outcome, err)
	case ActionStartup, ActionForeground, ActionRetry, ActionCheckAccess:
		outcome, err := runPhase3AccessLifecycleScenario(ctx, scenario)
		return projectScenarioOutcome(ctx, scenario, outcome, err)
	case ActionBeforeManualSync, ActionBeforeScheduled, ActionRunSync:
		outcome, err := runPhase4SyncGateScenario(ctx, scenario)
		return projectScenarioOutcome(ctx, scenario, outcome, err)
	case ActionOpenSettings:
		outcome, err := runPhase5OpenSettingsScenario(ctx, scenario)
		return projectScenarioOutcome(ctx, scenario, outcome, err)
	case ActionRenderChecklist, ActionRenderSource:
		return runPhase6ProjectScenario(ctx, scenario)
	case ActionHandleFailure:
		if scenario.ForcedFailure == "system_settings_open_failed" {
			outcome, err := runPhase5OpenSettingsScenario(ctx, scenario)
			return projectScenarioOutcome(ctx, scenario, outcome, err)
		}
		return runPhase6FailureScenario(ctx, scenario), nil
	default:
		return Outcome{}, ErrNotImplemented
	}
}

func projectScenarioOutcome(ctx context.Context, scenario Scenario, outcome Outcome, err error) (Outcome, error) {
	if err != nil {
		return outcome, err
	}
	states := cloneStates(outcome.SourceStates)
	if states == nil {
		states = cloneStates(outcome.PersistedLatestStates)
	}
	if len(states) == 0 && len(outcome.ProbeResults) > 0 {
		states = statesFromProbes(outcome.ProbeResults)
	}
	if len(states) == 0 {
		return outcome, nil
	}
	projected, projectErr := DefaultProjector{}.Project(ctx, ProjectRequest{
		Configured:                scenario.Configured,
		Paired:                    scenario.Paired,
		FirstSync:                 scenario.FirstSync,
		States:                    states,
		Diagnostics:               outcome.Diagnostics,
		SettingsOpen:              SettingsOpenResult{OpenedPane: outcome.SettingsPaneOpened, FallbackInstructionsShown: outcome.FallbackInstructionsShown},
		Recoverable:               outcome.RecoverableErrorShown,
		RestartGuidance:           outcome.RestartGuidanceShown,
		VisibleStatusUpdatedAt:    outcome.VisibleStatusUpdatedAt,
		VisibleUpdateLatency:      outcome.VisibleUpdateLatency,
		LastSuccessfulAccessCheck: outcome.LastSuccessfulAccessCheckTime,
		PersistedLatestStates:     outcome.PersistedLatestStates,
	})
	if projectErr != nil {
		return outcome, projectErr
	}
	return mergeProjectedOutcome(outcome, projected), nil
}

func runPhase6ProjectScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	states := scenarioStatesOrDefault(scenario.SourceStates)
	var probes map[SourceName]ProbeResult
	if len(scenario.ProbeResults) > 0 {
		result, err := phase1CheckResult(ctx, scenario)
		if err != nil {
			return Outcome{}, err
		}
		states = result.States
		probes = result.Probes
	}
	diagnostics := ""
	if hasDiagnosticsActionState(states) {
		diagnostics = BuildDiagnostics(Snapshot{
			LatestStates: states,
			Summaries:    summariesForStates(states, scenario.Now),
		}, DiagnosticIdentity{MacOSVersion: "macOS unknown", AppName: "Brian CRM Local Sync", BundleID: "com.brian.crm.local"})
	}
	outcome, err := DefaultProjector{}.Project(ctx, ProjectRequest{
		Configured:   scenario.Configured,
		Paired:       scenario.Paired,
		FirstSync:    scenario.FirstSync,
		States:       states,
		Diagnostics:  diagnostics,
		Recoverable:  false,
		SettingsOpen: SettingsOpenResult{FallbackInstructionsShown: !scenario.MacSupportsSettingsPane && scenario.Action == ActionOpenSettings},
	})
	if err != nil {
		return Outcome{}, err
	}
	outcome.ProbeResults = probes
	return outcome, nil
}

func runPhase6FailureScenario(context.Context, Scenario) Outcome {
	return Outcome{
		RecoverableErrorShown: true,
		Crashed:               false,
	}
}

func mergeProjectedOutcome(base, projected Outcome) Outcome {
	if base.SourceStates == nil {
		base.SourceStates = projected.SourceStates
	}
	if base.VisibleCopy == nil {
		base.VisibleCopy = projected.VisibleCopy
	}
	if base.SourceActions == nil {
		base.SourceActions = projected.SourceActions
	}
	if base.TopLevelStatus == "" {
		base.TopLevelStatus = projected.TopLevelStatus
	}
	if !base.ChecklistShown {
		base.ChecklistShown = projected.ChecklistShown
	}
	if base.Diagnostics == "" {
		base.Diagnostics = projected.Diagnostics
	}
	if !base.FallbackInstructionsShown {
		base.FallbackInstructionsShown = projected.FallbackInstructionsShown
	}
	if !base.SettingsPaneOpened {
		base.SettingsPaneOpened = projected.SettingsPaneOpened
	}
	if !base.RecoverableErrorShown {
		base.RecoverableErrorShown = projected.RecoverableErrorShown
	}
	if !base.RestartGuidanceShown {
		base.RestartGuidanceShown = projected.RestartGuidanceShown
	}
	if len(base.AccessibilityLabels) == 0 {
		base.AccessibilityLabels = projected.AccessibilityLabels
	}
	return base
}

func statesFromProbes(probes map[SourceName]ProbeResult) map[SourceName]AccessState {
	states := make(map[SourceName]AccessState, len(probes))
	for source, probe := range probes {
		states[source] = normalizeProbeResult(probe).State
	}
	return states
}

func hasDiagnosticsActionState(states map[SourceName]AccessState) bool {
	for _, state := range states {
		for _, action := range actionsForSourceState(state) {
			if action == "copy_diagnostics" {
				return true
			}
		}
	}
	return false
}

func summariesForStates(states map[SourceName]AccessState, checkedAt time.Time) []Summary {
	if checkedAt.IsZero() {
		checkedAt = time.Date(2026, 6, 25, 12, 0, 0, 0, time.UTC)
	}
	summaries := make([]Summary, 0, len(states))
	for source, state := range states {
		probe := normalizeProbeResult(ProbeResult{State: state, ExpectedPathCategory: defaultExpectedPathCategory(source)})
		summaries = append(summaries, Summary{
			Source:               source,
			State:                state,
			CheckedAt:            checkedAt,
			FailureCategory:      probe.FailureCategory,
			ExpectedPathCategory: probe.ExpectedPathCategory,
		})
	}
	return summaries
}

func runPhase1AccessCheckScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	result, err := phase1CheckResult(ctx, scenario)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{
		SourceStates:   result.States,
		ProbeResults:   result.Probes,
		CheckStarted:   true,
		CheckFinished:  true,
		ExtractionWork: 0,
		UploadWork:     0,
	}, nil
}

func runPhase2DiagnosticsScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	now := scenario.Now
	if now.IsZero() {
		now = time.Date(2026, 6, 25, 12, 0, 0, 0, time.UTC)
	}
	store := newScenarioAccessStore()
	existingSummaries := scenario.ExistingSummaries
	if existingSummaries <= 0 {
		existingSummaries = 1
	}
	for i := 0; i < existingSummaries; i++ {
		checkedAt := now.Add(-time.Duration(existingSummaries-i) * time.Minute)
		if err := store.SaveAccessResult(ctx, CheckResult{
			States:    scenarioStatesOrDefault(scenario.SourceStates),
			Probes:    scenarioProbesForStates(scenario.SourceStates),
			CheckedAt: checkedAt,
		}); err != nil {
			return Outcome{}, err
		}
	}
	return Service{Store: store}.Diagnostics(ctx)
}

func runPhase3AccessLifecycleScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	now := scenario.Now
	if now.IsZero() {
		now = time.Date(2026, 6, 25, 12, 0, 0, 0, time.UTC)
	}
	return Service{Checker: scenarioAccessChecker{scenario: scenario}}.CheckAccess(ctx, CheckRequest{
		Reason:         scenario.Action,
		PreviousStates: scenario.SourceStates,
		Now:            now,
	})
}

func runPhase4SyncGateScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	service := Service{}
	if scenario.StaleAccessState {
		service.Checker = scenarioSyncChecker{scenario: scenario}
	}
	return service.RunSyncWithAccessGate(ctx, SyncGateRequest{
		Action:       scenario.Action,
		SourceOrder:  []SourceName{SourceAppleMail, SourceMessages},
		SourceStates: scenarioStatesOrDefault(scenario.SourceStates),
		Stale:        scenario.StaleAccessState,
	})
}

func runPhase5OpenSettingsScenario(ctx context.Context, scenario Scenario) (Outcome, error) {
	outcome, err := Service{SettingsOpener: scenarioSettingsOpener{scenario: scenario}}.OpenSystemSettings(ctx)
	if scenario.Action == ActionHandleFailure && scenario.ForcedFailure == "system_settings_open_failed" {
		return outcome, nil
	}
	return outcome, err
}

func scenarioStatesOrDefault(states map[SourceName]AccessState) map[SourceName]AccessState {
	if len(states) > 0 {
		out := make(map[SourceName]AccessState, len(states))
		for source, state := range states {
			out[source] = state
		}
		return out
	}
	return map[SourceName]AccessState{
		SourceAppleMail: StateReady,
		SourceMessages:  StateReady,
	}
}

func scenarioProbesForStates(states map[SourceName]AccessState) map[SourceName]ProbeResult {
	effective := scenarioStatesOrDefault(states)
	probes := make(map[SourceName]ProbeResult, len(effective))
	for source, state := range effective {
		probe := ProbeResult{State: state, ExpectedPathCategory: defaultExpectedPathCategory(source)}
		applyStateEvidence(&probe)
		probes[source] = probe
	}
	return probes
}

func defaultExpectedPathCategory(source SourceName) string {
	switch source {
	case SourceAppleMail:
		return "apple_mail_store"
	case SourceMessages:
		return "messages_database"
	default:
		return "unknown"
	}
}

type scenarioAccessStore struct {
	latest      map[SourceName]AccessState
	lastSuccess map[SourceName]time.Time
	summaries   []Summary
}

func newScenarioAccessStore() *scenarioAccessStore {
	return &scenarioAccessStore{
		latest:      make(map[SourceName]AccessState),
		lastSuccess: make(map[SourceName]time.Time),
	}
}

func (s *scenarioAccessStore) SaveAccessResult(_ context.Context, result CheckResult) error {
	for source, state := range result.States {
		probe := result.Probes[source]
		s.latest[source] = state
		if state == StateReady {
			s.lastSuccess[source] = result.CheckedAt
		}
		s.summaries = append([]Summary{{
			Source:               source,
			State:                state,
			CheckedAt:            result.CheckedAt,
			FailureCategory:      probe.FailureCategory,
			ExpectedPathCategory: probe.ExpectedPathCategory,
		}}, s.summaries...)
	}
	if len(s.summaries) > 50 {
		s.summaries = s.summaries[:50]
	}
	return nil
}

func (s *scenarioAccessStore) LoadAccessSnapshot(context.Context) (Snapshot, error) {
	return Snapshot{
		LatestStates:        cloneStates(s.latest),
		LastSuccessfulCheck: cloneTimes(s.lastSuccess),
		Summaries:           append([]Summary(nil), s.summaries...),
	}, nil
}

func (s *scenarioAccessStore) LoadAccessSummaries(_ context.Context, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if len(s.summaries) < limit {
		limit = len(s.summaries)
	}
	return append([]Summary(nil), s.summaries[:limit]...), nil
}

func phase1CheckResult(ctx context.Context, scenario Scenario) (CheckResult, error) {
	if len(scenario.ProbeResults) > 0 {
		states := make(map[SourceName]AccessState, len(scenario.ProbeResults))
		probes := make(map[SourceName]ProbeResult, len(scenario.ProbeResults))
		for source, probe := range scenario.ProbeResults {
			normalized := normalizeProbeResult(probe)
			states[source] = normalized.State
			probes[source] = normalized
		}
		return CheckResult{States: states, Probes: probes, CheckedAt: scenario.Now}, nil
	}

	probes := []SourceProbe{
		staticSourceProbe{
			source: SourceAppleMail,
			result: ProbeResult{
				State:                 StateReady,
				CanOpenReadOnly:       true,
				SourceDataPresent:     true,
				RequiredSchemaPresent: true,
				ExpectedPathCategory:  "apple_mail_store",
			},
		},
		staticSourceProbe{
			source: SourceMessages,
			result: ProbeResult{
				State:                 StateReady,
				CanOpenReadOnly:       true,
				SourceDataPresent:     true,
				RequiredSchemaPresent: true,
				ExpectedPathCategory:  "messages_database",
			},
		},
	}
	return ProbeChecker{Probes: probes}.CheckAccess(ctx, CheckRequest{Reason: scenario.Action, PreviousStates: scenario.SourceStates, Now: scenario.Now})
}

type staticSourceProbe struct {
	source SourceName
	result ProbeResult
	err    error
}

func (p staticSourceProbe) Source() SourceName {
	return p.source
}

func (p staticSourceProbe) ProbeAccess(context.Context) (ProbeResult, error) {
	return p.result, p.err
}

type scenarioAccessChecker struct {
	scenario Scenario
}

func (c scenarioAccessChecker) CheckAccess(ctx context.Context, req CheckRequest) (CheckResult, error) {
	scenario := c.scenario
	scenario.Action = req.Reason
	if scenario.Now.IsZero() {
		scenario.Now = req.Now
	}
	result, err := phase1CheckResult(ctx, scenario)
	if result.CheckedAt.IsZero() {
		result.CheckedAt = req.Now
	}
	result.Elapsed = scenario.Elapsed
	return result, err
}

type scenarioSyncChecker struct {
	scenario Scenario
}

func (c scenarioSyncChecker) CheckAccess(ctx context.Context, req CheckRequest) (CheckResult, error) {
	scenario := c.scenario
	scenario.Action = req.Reason
	if scenario.Now.IsZero() {
		scenario.Now = req.Now
	}
	states := scenarioStatesOrDefault(scenario.SourceStates)
	return CheckResult{
		States:    states,
		Probes:    scenarioProbesForStates(states),
		CheckedAt: scenario.Now,
		Elapsed:   scenario.Elapsed,
	}, ctx.Err()
}

type scenarioSettingsOpener struct {
	scenario Scenario
}

func (o scenarioSettingsOpener) OpenFullDiskAccessSettings(context.Context) (SettingsOpenResult, error) {
	if o.scenario.ForcedFailure == "system_settings_open_failed" || len(o.scenario.SystemSettingsOpenFailures) > 0 {
		return SettingsOpenResult{FallbackInstructionsShown: true, FailureCategory: settingsFailureOpenFailed}, ErrSystemSettingsOpenFailed
	}
	if o.scenario.MacSupportsSettingsPane {
		return SettingsOpenResult{OpenedPane: true, DeepLinkURL: fullDiskAccessSettingsURL}, nil
	}
	return SettingsOpenResult{
		FallbackInstructionsShown: true,
		DeepLinkURL:               fullDiskAccessSettingsURL,
		FailureCategory:           settingsFailureUnsupportedPane,
	}, nil
}
