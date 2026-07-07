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
func (ScaffoldHarness) Run(ctx context.Context, scenario Scenario) (OutcomeRecord, error) {
	if !scenario.ManualSyncClicked {
		return OutcomeRecord{}, ErrNotImplemented
	}

	command := NewCommand(CommandDependencies{
		Readiness: DefaultReadinessChecker{},
	})
	result, err := command.Run(ctx, Request{
		APIURL:           scenario.APIURL,
		DeviceToken:      scenario.PairingToken,
		SourceAccess:     scenario.AppleMailAccess,
		ActiveRun:        scenario.ActiveRun,
		CurrentWatermark: scenario.InitialWatermark,
		DiagnosticInputs: scenario.DiagnosticInputs,
	})
	if err != nil {
		return OutcomeRecord{}, err
	}
	if result.Status == StatusAccepted {
		return OutcomeRecord{}, ErrNotImplemented
	}

	outcome := OutcomeRecord{
		RunStarted:                  result.RunStarted,
		Trigger:                     TriggerManual,
		Blockers:                    append([]Blocker(nil), result.Blockers...),
		FinalWatermark:              result.CurrentWatermark,
		SourceAccessRecoveryVisible: result.SourceAccessRecoverable,
		SourceAccessActions:         append([]string(nil), result.RecoveryActions...),
		Diagnostics:                 append([]string(nil), result.SanitizedDiagnostics...),
		SecondManualRejected:        result.Status == StatusAlreadyRunning,
		ManualSyncDisabled:          result.Status == StatusAlreadyRunning,
		ActiveRunIntact:             result.Status == StatusAlreadyRunning,
	}
	return outcome, nil
}
