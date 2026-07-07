package manualsync

import (
	"context"
	"os"

	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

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

	deps := CommandDependencies{
		Readiness: DefaultReadinessChecker{},
	}
	var wiring Wiring
	if scenario.ProductionBoot {
		production, err := NewProductionAppleMailSourceRunner(ProductionAppleMailSourceDependencies{
			APIURLProvider: acceptanceAPIURLProvider(scenario.APIURL),
			TokenProvider:  acceptanceTokenProvider(scenario.PairingToken),
			WatermarkStore: watermark.NewSQLiteStore(os.TempDir()),
		})
		if err != nil {
			return OutcomeRecord{}, err
		}
		deps.Coordinator = &acceptanceManualSyncCoordinator{}
		deps.SourceRunner = production.Runner
		wiring = production.Wiring
	}

	command := NewCommand(deps)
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
	if result.Status == StatusAccepted && !scenario.ProductionBoot {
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
		Wiring:                      wiring,
	}
	return outcome, nil
}

type acceptanceManualSyncCoordinator struct{}

func (c *acceptanceManualSyncCoordinator) StartRun(_ context.Context, req syncengine.RunRequest) (syncengine.RunResult, error) {
	if len(req.Sources) != 1 || req.Sources[0] == nil || req.Sources[0].Name() != syncengine.SourceAppleMail {
		return syncengine.RunResult{}, ErrNotImplemented
	}
	return syncengine.RunResult{
		Outcome: syncengine.OutcomeSucceeded,
		Trigger: req.Trigger,
	}, nil
}

func (c *acceptanceManualSyncCoordinator) Status(context.Context) (syncengine.StatusSnapshot, error) {
	return syncengine.StatusSnapshot{}, nil
}

func (c *acceptanceManualSyncCoordinator) Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error) {
	return syncengine.DiagnosticsSnapshot{}, nil
}

type acceptanceAPIURLProvider string

func (p acceptanceAPIURLProvider) APIBaseURL(context.Context) (string, error) {
	return string(p), nil
}

type acceptanceTokenProvider string

func (p acceptanceTokenProvider) DeviceToken() (string, error) {
	return string(p), nil
}
