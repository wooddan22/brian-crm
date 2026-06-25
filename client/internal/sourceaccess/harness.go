package sourceaccess

import "context"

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
		return runPhase1AccessCheckScenario(ctx, scenario)
	default:
		return Outcome{}, ErrNotImplemented
	}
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
