package manualsync

import "context"

// AcceptanceHarness is the narrow facade used by the AC-tagged desktop Manual
// Sync acceptance suite. Implementations must drive the same app-shell boundary
// the desktop UI uses.
type AcceptanceHarness interface {
	Run(context.Context, Scenario) (OutcomeRecord, error)
}

// NewAcceptanceHarness returns the scaffold acceptance harness.
func NewAcceptanceHarness() AcceptanceHarness {
	return ScaffoldHarness{}
}

// ScaffoldHarness is loadable before implementation and fails loudly when the
// pending acceptance suite is enabled.
type ScaffoldHarness struct{}

// Run executes one Manual Sync scenario through the scaffold contract.
func (ScaffoldHarness) Run(context.Context, Scenario) (OutcomeRecord, error) {
	return OutcomeRecord{}, ErrNotImplemented
}
