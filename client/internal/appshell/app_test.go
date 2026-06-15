package appshell

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/appsettings"
	"salesdeal/client/internal/appstate"
	"salesdeal/client/internal/auth"
)

func TestSaveAPIURLPersistsConfigAndStartupRehydratesState(t *testing.T) {
	ctx := context.Background()
	cfg := &memoryConfigStore{}
	state := &memoryStateStore{
		snapshot: appstate.Snapshot{BackgroundPreference: appstate.BackgroundPreferenceEnabled},
		history: []appstate.StatusRecord{{
			ID:              "status-1",
			Kind:            appstate.StatusKindCheckFinished,
			ConnectionState: appstate.ConnectionStateConnected,
			CheckResult:     appstate.CheckResultSuccess,
			OccurredAt:      time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		}},
	}
	state.snapshot.LatestStatus = &state.history[0]
	state.snapshot.LastSuccessfulCheck = &state.history[0].OccurredAt
	tokens := &memoryTokenStore{token: "raw-device-token"}
	app := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens, AppVersion: "1.2.3"})

	vm, err := app.SaveAPIURL(ctx, " https://crm.example.test/ ")
	if err != nil {
		t.Fatalf("SaveAPIURL() error = %v", err)
	}
	if cfg.saved.APIURL != "https://crm.example.test" {
		t.Fatalf("saved APIURL = %q, want trimmed URL", cfg.saved.APIURL)
	}
	if vm.APIURL != "https://crm.example.test" {
		t.Fatalf("ViewModel APIURL = %q, want saved URL", vm.APIURL)
	}

	restarted := NewApp(Dependencies{ConfigStore: cfg, StateStore: state, TokenStore: tokens, AppVersion: "1.2.3"})
	startup, err := restarted.LoadStartupView(ctx)
	if err != nil {
		t.Fatalf("LoadStartupView() error = %v", err)
	}
	if startup.APIURL != "https://crm.example.test" {
		t.Fatalf("startup APIURL = %q, want saved URL", startup.APIURL)
	}
	if startup.ConnectionState != appstate.ConnectionStateConnected {
		t.Fatalf("startup state = %q, want %q", startup.ConnectionState, appstate.ConnectionStateConnected)
	}
	if startup.Diagnostics.AppVersion != "1.2.3" {
		t.Fatalf("diagnostic app version = %q, want 1.2.3", startup.Diagnostics.AppVersion)
	}
}

func TestSanitizeTextRedactsSubmittedSecrets(t *testing.T) {
	got, err := SanitizeText(
		"failed for token raw-device-token using pairing code PAIR-123 and Authorization: Bearer raw-device-token",
		SecretMaterial{DeviceToken: "raw-device-token", PairingCode: "PAIR-123"},
	)
	if err != nil {
		t.Fatalf("SanitizeText() error = %v", err)
	}
	for _, secret := range []string{"raw-device-token", "PAIR-123"} {
		if strings.Contains(got, secret) {
			t.Fatalf("sanitized text still contains %q: %s", secret, got)
		}
	}
	if strings.Count(got, "[REDACTED]") < 3 {
		t.Fatalf("sanitized text = %q, want redaction markers", got)
	}
}

func TestLoadStartupViewReturnsRecoverableStateForConfigAndSQLiteFailures(t *testing.T) {
	tests := []struct {
		name string
		app  *App
	}{
		{
			name: "config load",
			app: NewApp(Dependencies{
				ConfigStore: &memoryConfigStore{loadErr: errors.New("raw-device-token config failed")},
				StateStore:  &memoryStateStore{},
				TokenStore:  &memoryTokenStore{},
			}),
		},
		{
			name: "sqlite snapshot",
			app: NewApp(Dependencies{
				ConfigStore: &memoryConfigStore{cfg: appsettings.Config{APIURL: "https://crm.example.test"}},
				StateStore:  &memoryStateStore{loadErr: errors.New("PAIR-123 sqlite failed")},
				TokenStore:  &memoryTokenStore{},
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm, err := tt.app.LoadStartupView(context.Background())
			if err == nil {
				t.Fatalf("LoadStartupView() error = nil, want recoverable error")
			}
			if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
				t.Fatalf("ConnectionState = %q, want %q", vm.ConnectionState, appstate.ConnectionStateRecoverableFailure)
			}
			if strings.Contains(vm.Diagnostics.LastSanitizedError, "raw-device-token") || strings.Contains(vm.Diagnostics.LastSanitizedError, "PAIR-123") {
				t.Fatalf("recoverable error was not sanitized: %q", vm.Diagnostics.LastSanitizedError)
			}
		})
	}
}

type memoryConfigStore struct {
	cfg     appsettings.Config
	saved   appsettings.Config
	loadErr error
	saveErr error
}

func (s *memoryConfigStore) Load(ctx context.Context) (appsettings.Config, error) {
	if s.loadErr != nil {
		return appsettings.Config{}, s.loadErr
	}
	if s.saved.APIURL != "" || s.saved.BackgroundPreference != "" {
		return s.saved, nil
	}
	return s.cfg, nil
}

func (s *memoryConfigStore) Save(ctx context.Context, cfg appsettings.Config) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saved = cfg
	return nil
}

type memoryStateStore struct {
	snapshot appstate.Snapshot
	history  []appstate.StatusRecord
	loadErr  error
}

func (s *memoryStateStore) LoadSnapshot(ctx context.Context) (appstate.Snapshot, error) {
	if s.loadErr != nil {
		return appstate.Snapshot{}, s.loadErr
	}
	return s.snapshot, nil
}

func (s *memoryStateStore) SaveBackgroundPreference(ctx context.Context, preference appstate.BackgroundPreference) error {
	s.snapshot.BackgroundPreference = preference
	return nil
}

func (s *memoryStateStore) AppendStatus(ctx context.Context, record appstate.StatusRecord) error {
	s.history = append([]appstate.StatusRecord{record}, s.history...)
	s.snapshot.LatestStatus = &s.history[0]
	return nil
}

func (s *memoryStateStore) ListStatusHistory(ctx context.Context, limit int) ([]appstate.StatusRecord, error) {
	if limit > 0 && len(s.history) > limit {
		return s.history[:limit], nil
	}
	return s.history, nil
}

func (s *memoryStateStore) SaveSyncBookkeeping(ctx context.Context, item appstate.SyncBookkeeping) error {
	return nil
}

type memoryTokenStore struct {
	token string
	err   error
}

func (s *memoryTokenStore) SaveDeviceToken(token string) error {
	s.token = token
	return s.err
}

func (s *memoryTokenStore) DeviceToken() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *memoryTokenStore) DeleteDeviceToken() error {
	s.token = ""
	return s.err
}
