package syncengine

import "context"

// AcceptanceHarness is the narrow adapter used by AC-tagged acceptance tests.
type AcceptanceHarness interface {
	RunScenario(context.Context, Scenario) (OutcomeRecord, error)
}

// ScaffoldHarness resolves every acceptance test against the real public
// contract while failing loudly until the implementation phases are built.
type ScaffoldHarness struct{}

// NewAcceptanceHarness returns the current acceptance harness implementation.
func NewAcceptanceHarness() AcceptanceHarness {
	return ScaffoldHarness{}
}

// RunScenario drives one acceptance scenario through the orchestrator contract.
func (ScaffoldHarness) RunScenario(context.Context, Scenario) (OutcomeRecord, error) {
	return OutcomeRecord{}, ErrNotImplemented
}
