package appshell

import (
	"context"
	"testing"
	"time"

	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
)

func TestStartBackgroundSyncPersistsEnabledPreferenceWithoutStartingSync(t *testing.T) {
	ctx := context.Background()
	cfg := &memoryConfigStore{cfg: appsettings.Config{
		APIURL:               "https://crm.example.test",
		BackgroundPreference: appsettings.BackgroundPreferencePaused,
	}}
	state := &memoryStateStore{
		snapshot: appstate.Snapshot{
			BackgroundPreference: appstate.BackgroundPreferencePaused,
			LatestStatus: &appstate.StatusRecord{
				Kind:        appstate.StatusKindCheckFinished,
				CheckResult: appstate.CheckResultSuccess,
			},
		},
	}
	tokens := &memoryTokenStore{token: "raw-device-token"}
	sentinel := &trackingForbiddenSyncSentinel{}
	app := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens, ForbiddenSync: sentinel})

	vm, err := app.StartBackgroundSync(ctx)
	if err != nil {
		t.Fatalf("StartBackgroundSync() error = %v", err)
	}

	if cfg.saved.BackgroundPreference != appsettings.BackgroundPreferenceEnabled {
		t.Fatalf("saved config background preference = %q, want enabled", cfg.saved.BackgroundPreference)
	}
	if state.snapshot.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("saved state background preference = %q, want enabled", state.snapshot.BackgroundPreference)
	}
	if vm.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("view background preference = %q, want enabled", vm.BackgroundPreference)
	}
	if vm.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("connection state = %q, want connected", vm.ConnectionState)
	}
	if !hasAction(vm.Actions, "stop_background_sync", "Stop Background Sync") {
		t.Fatalf("actions = %#v, want Stop Background Sync label", vm.Actions)
	}
	if sentinel.assertCalls == 0 {
		t.Fatalf("forbidden sync sentinel was not checked")
	}
}

func TestStopBackgroundSyncPersistsPausedPreferenceWithoutClearingCredentials(t *testing.T) {
	ctx := context.Background()
	cfg := &memoryConfigStore{cfg: appsettings.Config{
		APIURL:               "https://crm.example.test",
		BackgroundPreference: appsettings.BackgroundPreferenceEnabled,
	}}
	state := &memoryStateStore{
		snapshot: appstate.Snapshot{
			BackgroundPreference: appstate.BackgroundPreferenceEnabled,
			LatestStatus: &appstate.StatusRecord{
				Kind:        appstate.StatusKindCheckFinished,
				CheckResult: appstate.CheckResultSuccess,
			},
		},
	}
	tokens := &memoryTokenStore{token: "raw-device-token"}
	sentinel := &trackingForbiddenSyncSentinel{}
	app := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens, ForbiddenSync: sentinel})

	vm, err := app.StopBackgroundSync(ctx)
	if err != nil {
		t.Fatalf("StopBackgroundSync() error = %v", err)
	}

	if cfg.saved.APIURL != "https://crm.example.test" {
		t.Fatalf("saved API URL = %q, want unchanged URL", cfg.saved.APIURL)
	}
	if cfg.saved.BackgroundPreference != appsettings.BackgroundPreferencePaused {
		t.Fatalf("saved config background preference = %q, want paused", cfg.saved.BackgroundPreference)
	}
	if state.snapshot.BackgroundPreference != appstate.BackgroundPreferencePaused {
		t.Fatalf("saved state background preference = %q, want paused", state.snapshot.BackgroundPreference)
	}
	if tokens.token != "raw-device-token" {
		t.Fatalf("token = %q, want unchanged token", tokens.token)
	}
	if tokens.deleteCalls != 0 {
		t.Fatalf("token delete calls = %d, want 0", tokens.deleteCalls)
	}
	if vm.BackgroundPreference != appstate.BackgroundPreferencePaused {
		t.Fatalf("view background preference = %q, want paused", vm.BackgroundPreference)
	}
	if vm.ConnectionState != appstate.ConnectionStateSyncPaused {
		t.Fatalf("connection state = %q, want sync paused", vm.ConnectionState)
	}
	if !hasAction(vm.Actions, "start_background_sync", "Start Background Sync") {
		t.Fatalf("actions = %#v, want Start Background Sync label", vm.Actions)
	}
	if sentinel.assertCalls == 0 {
		t.Fatalf("forbidden sync sentinel was not checked")
	}
}

func TestBackgroundPreferenceRestartRetainsLastStartStopIntent(t *testing.T) {
	ctx := context.Background()
	cfg := &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}}
	state := &memoryStateStore{
		snapshot: appstate.Snapshot{
			BackgroundPreference: appstate.BackgroundPreferencePaused,
			LatestStatus: &appstate.StatusRecord{
				Kind:        appstate.StatusKindCheckFinished,
				CheckResult: appstate.CheckResultSuccess,
				OccurredAt:  time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
			},
		},
	}
	tokens := &memoryTokenStore{token: "raw-device-token"}

	app := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens})
	if _, err := app.StartBackgroundSync(ctx); err != nil {
		t.Fatalf("StartBackgroundSync() error = %v", err)
	}

	restarted := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens})
	started, err := restarted.LoadStartupView(ctx)
	if err != nil {
		t.Fatalf("LoadStartupView() after start error = %v", err)
	}
	if started.BackgroundPreference != appstate.BackgroundPreferenceEnabled {
		t.Fatalf("restart background preference after start = %q, want enabled", started.BackgroundPreference)
	}
	if !hasAction(started.Actions, "stop_background_sync", "Stop Background Sync") {
		t.Fatalf("actions after start restart = %#v, want Stop Background Sync", started.Actions)
	}

	if _, err := restarted.StopBackgroundSync(ctx); err != nil {
		t.Fatalf("StopBackgroundSync() error = %v", err)
	}
	restartedAgain := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens})
	stopped, err := restartedAgain.LoadStartupView(ctx)
	if err != nil {
		t.Fatalf("LoadStartupView() after stop error = %v", err)
	}
	if stopped.BackgroundPreference != appstate.BackgroundPreferencePaused {
		t.Fatalf("restart background preference after stop = %q, want paused", stopped.BackgroundPreference)
	}
	if !hasAction(stopped.Actions, "start_background_sync", "Start Background Sync") {
		t.Fatalf("actions after stop restart = %#v, want Start Background Sync", stopped.Actions)
	}
}

func hasAction(actions []Action, id, label string) bool {
	for _, action := range actions {
		if action.ID == id && action.Label == label {
			return true
		}
	}
	return false
}

type trackingForbiddenSyncSentinel struct {
	assertCalls int
}

func (s *trackingForbiddenSyncSentinel) AssertNotCalled() error {
	s.assertCalls++
	return nil
}
