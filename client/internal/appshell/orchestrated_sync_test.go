package appshell

import (
	"context"
	"reflect"
	"testing"
	"time"

	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/syncengine"
)

func TestOrchestratedSyncCommandsDelegateToCoordinatorActions(t *testing.T) {
	ctx := context.Background()
	coordinator := &recordingSyncCoordinator{}
	app := NewApp(Dependencies{SyncCoordinator: coordinator})

	if _, err := app.SyncNow(ctx); err != nil {
		t.Fatalf("SyncNow() error = %v", err)
	}
	if _, err := app.StartOrchestratedBackgroundSync(ctx); err != nil {
		t.Fatalf("StartOrchestratedBackgroundSync() error = %v", err)
	}
	if _, err := app.StopOrchestratedBackgroundSync(ctx); err != nil {
		t.Fatalf("StopOrchestratedBackgroundSync() error = %v", err)
	}

	want := []syncengine.Action{
		syncengine.ActionManual,
		syncengine.ActionStart,
		syncengine.ActionStop,
	}
	if !reflect.DeepEqual(coordinator.actions, want) {
		t.Fatalf("coordinator actions = %#v, want %#v", coordinator.actions, want)
	}
}

func TestOrchestratedStartupAndWakeDelegateCatchUpActionsWhenEnabled(t *testing.T) {
	ctx := context.Background()
	coordinator := &recordingSyncCoordinator{}
	app := NewApp(Dependencies{
		ConfigStore: &memoryConfigStore{cfg: appsettings.Config{
			APIURL:               "https://crm.example.test",
			BackgroundPreference: appsettings.BackgroundPreferenceEnabled,
		}},
		StateStore:      &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled}},
		TokenStore:      &memoryTokenStore{token: "raw-device-token"},
		SyncCoordinator: coordinator,
	})

	if _, err := app.HandleSyncStartup(ctx); err != nil {
		t.Fatalf("HandleSyncStartup() error = %v", err)
	}
	if _, err := app.HandleSyncWake(ctx); err != nil {
		t.Fatalf("HandleSyncWake() error = %v", err)
	}
	if _, err := app.HandleSyncResume(ctx); err != nil {
		t.Fatalf("HandleSyncResume() error = %v", err)
	}

	want := []syncengine.Action{
		syncengine.ActionStartup,
		syncengine.ActionWake,
		syncengine.ActionResume,
	}
	if !reflect.DeepEqual(coordinator.actions, want) {
		t.Fatalf("coordinator actions = %#v, want %#v", coordinator.actions, want)
	}
}

func TestOrchestratedStatusAndDiagnosticsExposeCoordinatorSnapshotsSeparately(t *testing.T) {
	ctx := context.Background()
	startedAt := time.Date(2026, 6, 22, 10, 0, 0, 0, time.UTC)
	coordinator := &recordingSyncCoordinator{
		status: syncengine.StatusSnapshot{
			State:        syncengine.RunStateSyncing,
			Trigger:      syncengine.TriggerManual,
			StartedAt:    startedAt,
			ActiveSource: syncengine.SourceAppleMail,
			LatestError:  "safe status",
		},
		diagnostics: syncengine.DiagnosticsSnapshot{
			Status: syncengine.StatusSnapshot{State: syncengine.RunStateSyncing, Trigger: syncengine.TriggerManual},
			Latest: syncengine.RunSummary{
				ID:      "run-1",
				Outcome: syncengine.OutcomePartialFailure,
				Sources: []syncengine.SourceSummary{{
					Name:       syncengine.SourceAppleMail,
					Status:     syncengine.SourceFailed,
					Diagnostic: "Full Disk Access is required for Apple Mail sync",
				}},
			},
		},
	}
	app := NewApp(Dependencies{SyncCoordinator: coordinator})

	status, err := app.OrchestratedSyncStatus(ctx)
	if err != nil {
		t.Fatalf("OrchestratedSyncStatus() error = %v", err)
	}
	if status.LatestError != "safe status" {
		t.Fatalf("status latest error = %q, want safe status", status.LatestError)
	}
	if coordinator.diagnosticsCalls != 0 {
		t.Fatalf("status path called diagnostics %d times, want 0", coordinator.diagnosticsCalls)
	}

	diagnostics, err := app.OrchestratedSyncDiagnostics(ctx)
	if err != nil {
		t.Fatalf("OrchestratedSyncDiagnostics() error = %v", err)
	}
	if diagnostics.Latest.ID != "run-1" {
		t.Fatalf("diagnostics latest ID = %q, want run-1", diagnostics.Latest.ID)
	}
	if coordinator.statusCalls != 1 {
		t.Fatalf("status calls = %d, want exactly the explicit status call", coordinator.statusCalls)
	}
}

func TestDefaultSyncCoordinatorUsesAppSettingsTokenAndStateDependencies(t *testing.T) {
	ctx := context.Background()
	cfg := &memoryConfigStore{cfg: appsettings.Config{
		APIURL:               "https://crm.example.test",
		BackgroundPreference: appsettings.BackgroundPreferencePaused,
	}}
	state := &memoryStateStore{snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferencePaused}}
	app := NewApp(Dependencies{
		ConfigStore: cfg,
		StateStore:  state,
		TokenStore:  &memoryTokenStore{token: "raw-device-token"},
		SyncSources: []syncengine.SourceRunner{
			staticSyncSource{name: syncengine.SourceAppleMail},
			staticSyncSource{name: syncengine.SourceIMessage},
		},
	})

	outcome, err := app.StartOrchestratedBackgroundSync(ctx)
	if err != nil {
		t.Fatalf("StartOrchestratedBackgroundSync() error = %v", err)
	}

	if !outcome.BackgroundEnabled {
		t.Fatalf("background enabled = false, want true")
	}
	if cfg.saved.BackgroundPreference != appsettings.BackgroundPreferenceEnabled {
		t.Fatalf("saved config background preference = %q, want enabled", cfg.saved.BackgroundPreference)
	}
	if state.snapshot.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("saved state background preference = %q, want enabled", state.snapshot.BackgroundPreference)
	}
	if outcome.RunStarts != 1 {
		t.Fatalf("run starts = %d, want 1", outcome.RunStarts)
	}
}

type recordingSyncCoordinator struct {
	actions          []syncengine.Action
	status           syncengine.StatusSnapshot
	diagnostics      syncengine.DiagnosticsSnapshot
	statusCalls      int
	diagnosticsCalls int
}

func (c *recordingSyncCoordinator) HandleAction(ctx context.Context, scenario syncengine.Scenario) (syncengine.OutcomeRecord, error) {
	c.actions = append(c.actions, scenario.Action)
	return syncengine.OutcomeRecord{Trigger: scenario.Trigger}, nil
}

func (c *recordingSyncCoordinator) Status(ctx context.Context) (syncengine.StatusSnapshot, error) {
	c.statusCalls++
	return c.status, nil
}

func (c *recordingSyncCoordinator) Diagnostics(ctx context.Context) (syncengine.DiagnosticsSnapshot, error) {
	c.diagnosticsCalls++
	return c.diagnostics, nil
}

type staticSyncSource struct {
	name syncengine.SourceName
}

func (s staticSyncSource) Name() syncengine.SourceName {
	return s.name
}

func (s staticSyncSource) RunSource(context.Context, syncengine.SourceRunRequest) (syncengine.SourceRunResult, error) {
	return syncengine.SourceRunResult{
		Summary: syncengine.SourceSummary{Name: s.name, Status: syncengine.SourceSucceeded},
	}, nil
}
