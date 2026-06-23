package syncengine

import "context"

// AcceptanceHarness is the narrow adapter used by AC-tagged acceptance tests.
type AcceptanceHarness interface {
	RunScenario(context.Context, Scenario) (OutcomeRecord, error)
}

// ScaffoldHarness resolves every acceptance test against the real public
// contract.
type ScaffoldHarness struct {
	coordinator *Coordinator
}

// NewAcceptanceHarness returns the current acceptance harness implementation.
func NewAcceptanceHarness() AcceptanceHarness {
	return ScaffoldHarness{coordinator: NewCoordinator(CoordinatorDependencies{})}
}

// RunScenario drives one acceptance scenario through the orchestrator contract.
func (h ScaffoldHarness) RunScenario(ctx context.Context, scenario Scenario) (OutcomeRecord, error) {
	return h.coordinator.HandleAction(ctx, scenario)
}
