package appshell

import (
	"context"

	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
	"salesdeal/client/internal/syncengine"
)

type manualSyncStartRunner interface {
	StartRun(context.Context, syncengine.RunRequest) (syncengine.RunResult, error)
	Status(context.Context) (syncengine.StatusSnapshot, error)
	Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error)
}

// ManualSync runs the desktop Manual Sync command through the app-shell facade.
func (a *App) ManualSync(ctx context.Context) (manualsync.Result, error) {
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: "config read failed",
			Blockers:      []manualsync.Blocker{manualsync.BlockerMissingAPIURL},
			Rejected:      true,
		}, err
	}
	token, _, err := a.deviceToken()
	if err != nil {
		return manualsync.Result{
			Status:        manualsync.StatusBlocked,
			VisibleStatus: "keychain read failed",
			Blockers:      []manualsync.Blocker{manualsync.BlockerMissingPairingToken},
			Rejected:      true,
		}, err
	}

	accessState, diagnostics, err := a.manualSyncAccessState(ctx)
	if err != nil {
		return manualsync.Result{
			Status:               manualsync.StatusSourceAccessRecovery,
			VisibleStatus:        "Apple Mail access needs attention",
			Blockers:             []manualsync.Blocker{manualsync.BlockerSourceAccess},
			SanitizedDiagnostics: []string{"Apple Mail source access is not ready"},
			Rejected:             true,
			RequiresAction:       true,
		}, err
	}

	command := manualsync.NewCommand(manualsync.CommandDependencies{
		Readiness:    manualsync.DefaultReadinessChecker{},
		Coordinator:  a.manualSyncCoordinator(),
		SourceRunner: a.appleMailManualSyncSource(),
	})
	return command.Run(ctx, manualsync.Request{
		APIURL:           cfg.APIURL,
		DeviceToken:      token,
		SourceAccess:     accessState,
		DiagnosticInputs: diagnostics,
	})
}

func (a *App) manualSyncAccessState(ctx context.Context) (manualsync.AccessState, []string, error) {
	if a.deps.SourceAccess == nil {
		return manualsync.AccessReady, nil, nil
	}
	outcome, err := a.sourceAccessService().RunSyncWithAccessGate(ctx, sourceaccess.SyncGateRequest{
		Action: sourceaccess.ActionBeforeManualSync,
		Stale:  true,
	})
	if err != nil {
		return manualsync.AccessMissingFullDiskAccess, []string{outcome.Diagnostics}, err
	}
	return mapAppleMailAccessState(outcome), []string{outcome.Diagnostics}, nil
}

func mapAppleMailAccessState(outcome sourceaccess.Outcome) manualsync.AccessState {
	for _, source := range outcome.SyncedSources {
		if source == sourceaccess.SourceAppleMail {
			return manualsync.AccessReady
		}
	}
	state := outcome.SourceStates[sourceaccess.SourceAppleMail]
	switch state {
	case sourceaccess.StateReady:
		return manualsync.AccessReady
	case sourceaccess.StateUnsupportedSourceLayout:
		return manualsync.AccessUnsupportedLayout
	case sourceaccess.StateNeedsFullDiskAccess, sourceaccess.StateSourceDataUnavailable, sourceaccess.StateTemporarilyUnavailable, sourceaccess.StateError:
		return manualsync.AccessMissingFullDiskAccess
	default:
		return manualsync.AccessMissingFullDiskAccess
	}
}

func (a *App) manualSyncCoordinator() manualsync.SyncCoordinator {
	if coordinator, ok := a.syncCoordinator.(manualSyncStartRunner); ok {
		return coordinator
	}
	return syncengine.NewCoordinator(syncengine.CoordinatorDependencies{
		Clock:           appSyncClock{clock: a.deps.Clock},
		BackgroundStore: appSyncBackgroundStore{config: a.deps.ConfigStore, state: a.deps.StateStore},
		ConfigState:     appSyncConfigState{config: a.deps.ConfigStore},
		TokenState:      appSyncTokenState{tokens: a.deps.TokenStore},
		Sources:         append([]syncengine.SourceRunner(nil), a.deps.SyncSources...),
		StatusStore:     a.deps.SyncStatusStore,
	})
}

func (a *App) appleMailManualSyncSource() syncengine.SourceRunner {
	for _, source := range a.deps.SyncSources {
		if source != nil && source.Name() == syncengine.SourceAppleMail {
			return source
		}
	}
	return nil
}
