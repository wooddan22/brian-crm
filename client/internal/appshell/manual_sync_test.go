package appshell

import (
	"context"
	"slices"
	"testing"

	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/manualsync"
	"salesdeal/client/internal/sourceaccess"
	"salesdeal/client/internal/syncengine"
)

func TestManualSyncFacadeBlocksBeforeCoordinatorAdmission(t *testing.T) {
	tests := []struct {
		name      string
		cfg       appsettings.Config
		token     string
		access    sourceaccess.AccessState
		wantBlock manualsync.Blocker
	}{
		{
			name:      "missing api url",
			token:     "raw-device-token",
			access:    sourceaccess.StateReady,
			wantBlock: manualsync.BlockerMissingAPIURL,
		},
		{
			name: "missing token",
			cfg: appsettings.Config{
				APIURL:               "https://crm.example.test",
				BackgroundPreference: appsettings.BackgroundPreferencePaused,
			},
			access:    sourceaccess.StateReady,
			wantBlock: manualsync.BlockerMissingPairingToken,
		},
		{
			name: "missing full disk access",
			cfg: appsettings.Config{
				APIURL:               "https://crm.example.test",
				BackgroundPreference: appsettings.BackgroundPreferencePaused,
			},
			token:     "raw-device-token",
			access:    sourceaccess.StateNeedsFullDiskAccess,
			wantBlock: manualsync.BlockerSourceAccess,
		},
		{
			name: "unsupported layout",
			cfg: appsettings.Config{
				APIURL:               "https://crm.example.test",
				BackgroundPreference: appsettings.BackgroundPreferencePaused,
			},
			token:     "raw-device-token",
			access:    sourceaccess.StateUnsupportedSourceLayout,
			wantBlock: manualsync.BlockerSourceAccess,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			coordinator := &manualSyncAppCoordinator{}
			app := NewApp(Dependencies{
				ConfigStore:     &memoryConfigStore{cfg: tt.cfg},
				StateStore:      &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferencePaused}},
				TokenStore:      &memoryTokenStore{token: tt.token},
				SourceAccess:    manualSyncAccessService{state: tt.access},
				SyncCoordinator: coordinator,
				SyncSources:     []syncengine.SourceRunner{manualSyncAppSource{}},
			})

			result, err := app.ManualSync(context.Background())
			if err != nil {
				t.Fatalf("ManualSync() error = %v", err)
			}

			if !slices.Contains(result.Blockers, tt.wantBlock) {
				t.Fatalf("blockers = %#v, missing %q", result.Blockers, tt.wantBlock)
			}
			if coordinator.startCalls != 0 {
				t.Fatalf("coordinator StartRun calls = %d, want 0 before readiness passes", coordinator.startCalls)
			}
			if result.CurrentWatermark != "" {
				t.Fatalf("watermark = %q, want unchanged empty watermark", result.CurrentWatermark)
			}
		})
	}
}

func TestManualSyncFacadeRejectsActiveCoordinatorRun(t *testing.T) {
	coordinator := &manualSyncAppCoordinator{
		result: syncengine.RunResult{
			Outcome:       syncengine.OutcomeAlreadyRunning,
			Rejected:      true,
			VisibleStatus: syncengine.VisibleAlreadyRunning,
		},
	}
	app := NewApp(Dependencies{
		ConfigStore: &memoryConfigStore{cfg: appsettings.Config{
			APIURL:               "https://crm.example.test",
			BackgroundPreference: appsettings.BackgroundPreferencePaused,
		}},
		StateStore:      &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferencePaused}},
		TokenStore:      &memoryTokenStore{token: "raw-device-token"},
		SourceAccess:    manualSyncAccessService{state: sourceaccess.StateReady},
		SyncCoordinator: coordinator,
		SyncSources:     []syncengine.SourceRunner{manualSyncAppSource{}},
	})

	result, err := app.ManualSync(context.Background())
	if err != nil {
		t.Fatalf("ManualSync() error = %v", err)
	}

	if result.Status != manualsync.StatusAlreadyRunning || !result.Rejected {
		t.Fatalf("result = %#v, want already-running rejection", result)
	}
	if coordinator.startCalls != 1 {
		t.Fatalf("coordinator StartRun calls = %d, want 1 admission attempt", coordinator.startCalls)
	}
}

func TestStartBackgroundSyncDoesNotInvokeManualSyncAdmission(t *testing.T) {
	coordinator := &manualSyncAppCoordinator{}
	app := NewApp(Dependencies{
		ConfigStore: &memoryConfigStore{cfg: appsettings.Config{
			APIURL:               "https://crm.example.test",
			BackgroundPreference: appsettings.BackgroundPreferencePaused,
		}},
		StateStore:      &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferencePaused}},
		TokenStore:      &memoryTokenStore{token: "raw-device-token"},
		SourceAccess:    manualSyncAccessService{state: sourceaccess.StateReady},
		SyncCoordinator: coordinator,
		SyncSources:     []syncengine.SourceRunner{manualSyncAppSource{}},
	})

	if _, err := app.StartBackgroundSync(context.Background()); err != nil {
		t.Fatalf("StartBackgroundSync() error = %v", err)
	}

	if coordinator.startCalls != 0 || len(coordinator.actions) != 0 {
		t.Fatalf("coordinator activity = start:%d actions:%#v, want preference-only", coordinator.startCalls, coordinator.actions)
	}
}

type manualSyncAccessService struct {
	state sourceaccess.AccessState
}

func (s manualSyncAccessService) CheckAccess(context.Context, sourceaccess.CheckRequest) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, nil
}

func (s manualSyncAccessService) OpenSystemSettings(context.Context) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{}, nil
}

func (s manualSyncAccessService) RunSyncWithAccessGate(context.Context, sourceaccess.SyncGateRequest) (sourceaccess.Outcome, error) {
	return sourceaccess.Outcome{
		SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
			sourceaccess.SourceAppleMail: s.state,
		},
		Diagnostics: "Authorization: Bearer raw-device-token at /Users/daniel/Library/Mail/V10/Envelope Index.sqlite",
	}, nil
}

type manualSyncAppCoordinator struct {
	actions    []syncengine.Action
	startCalls int
	result     syncengine.RunResult
}

func (c *manualSyncAppCoordinator) HandleAction(_ context.Context, scenario syncengine.Scenario) (syncengine.OutcomeRecord, error) {
	c.actions = append(c.actions, scenario.Action)
	return syncengine.OutcomeRecord{}, nil
}

func (c *manualSyncAppCoordinator) StartRun(_ context.Context, req syncengine.RunRequest) (syncengine.RunResult, error) {
	c.startCalls++
	if c.result.Outcome != "" || c.result.Rejected {
		return c.result, nil
	}
	return syncengine.RunResult{Outcome: syncengine.OutcomeSucceeded, Trigger: req.Trigger}, nil
}

func (c *manualSyncAppCoordinator) Status(context.Context) (syncengine.StatusSnapshot, error) {
	return syncengine.StatusSnapshot{}, nil
}

func (c *manualSyncAppCoordinator) Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error) {
	return syncengine.DiagnosticsSnapshot{}, nil
}

type manualSyncAppSource struct{}

func (manualSyncAppSource) Name() syncengine.SourceName {
	return syncengine.SourceAppleMail
}

func (manualSyncAppSource) RunSource(context.Context, syncengine.SourceRunRequest) (syncengine.SourceRunResult, error) {
	return syncengine.SourceRunResult{}, nil
}
