package appshell

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/api"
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

func TestPairDeviceExchangesConfiguredAPIURLStoresTokenAndRecordsSuccess(t *testing.T) {
	ctx := context.Background()
	var request map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/sync-devices/pairing-codes:exchange" {
			t.Fatalf("path = %s, want pairing exchange endpoint", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"device-token-secret"}`))
	}))
	defer server.Close()

	state := &memoryStateStore{}
	tokens := &memoryTokenStore{}
	app := NewApp(Dependencies{
		ConfigStore:      &memoryConfigStore{cfg: appsettings.Config{APIURL: server.URL, BackgroundPreference: appsettings.BackgroundPreferencePaused}},
		StateStore:       state,
		TokenStore:       tokens,
		MetadataProvider: staticMetadataProvider{metadata: api.DeviceMetadata{Name: "Daniels Mac", Hostname: "daniels-mac", Platform: "darwin", AppVersion: "2.0.0"}},
		Clock:            fixedClock{at: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)},
		AppVersion:       "2.0.0",
	})

	vm, err := app.PairDevice(ctx, "PAIR-VALID")
	if err != nil {
		t.Fatalf("PairDevice() error = %v", err)
	}
	if tokens.token != "device-token-secret" {
		t.Fatalf("saved token = %q, want device token from API response", tokens.token)
	}
	if tokens.saveCalls != 1 {
		t.Fatalf("token save calls = %d, want 1", tokens.saveCalls)
	}
	if got := request["code"]; got != "PAIR-VALID" {
		t.Fatalf("request code = %#v, want submitted pairing code", got)
	}
	for _, field := range []string{"name", "hostname", "platform", "app_version"} {
		if _, ok := request[field]; !ok {
			t.Fatalf("request = %#v, missing metadata field %q", request, field)
		}
	}
	assertNoHumanCredentialFields(t, keysOf(request))
	if len(state.history) != 1 {
		t.Fatalf("status history length = %d, want 1", len(state.history))
	}
	record := state.history[0]
	if record.Kind != appstate.StatusKindPairingSucceeded {
		t.Fatalf("status kind = %q, want pairing succeeded", record.Kind)
	}
	if strings.Contains(record.Message, "PAIR-VALID") || strings.Contains(record.Message, "device-token-secret") {
		t.Fatalf("success status leaked secret material: %#v", record)
	}
	if vm.Diagnostics.LastSanitizedError != "" {
		t.Fatalf("last sanitized error = %q, want empty", vm.Diagnostics.LastSanitizedError)
	}
}

func TestPairDeviceFailureDoesNotSaveTokenAndRecordsSanitizedError(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{name: "invalid", status: http.StatusBadRequest, body: `invalid PAIR-INVALID`, code: "PAIR-INVALID"},
		{name: "expired", status: http.StatusUnauthorized, body: `expired PAIR-EXPIRED`, code: "PAIR-EXPIRED"},
		{name: "already used", status: http.StatusConflict, body: `already used PAIR-USED`, code: "PAIR-USED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, tt.body, tt.status)
			}))
			defer server.Close()

			state := &memoryStateStore{}
			tokens := &memoryTokenStore{}
			app := NewApp(Dependencies{
				ConfigStore: &memoryConfigStore{cfg: appsettings.Config{APIURL: server.URL}},
				StateStore:  state,
				TokenStore:  tokens,
			})

			vm, err := app.PairDevice(context.Background(), tt.code)
			if err == nil {
				t.Fatalf("PairDevice() error = nil, want pairing failure")
			}
			if tokens.saveCalls != 0 || tokens.token != "" {
				t.Fatalf("token store saveCalls=%d token=%q, want no token saved", tokens.saveCalls, tokens.token)
			}
			if len(state.history) != 1 {
				t.Fatalf("status history length = %d, want 1", len(state.history))
			}
			record := state.history[0]
			if record.Kind != appstate.StatusKindPairingFailed {
				t.Fatalf("status kind = %q, want pairing failed", record.Kind)
			}
			for _, surface := range []string{record.Error, vm.Diagnostics.LastSanitizedError, err.Error()} {
				if strings.Contains(surface, tt.code) {
					t.Fatalf("failure surface leaked pairing code %q: %q", tt.code, surface)
				}
			}
		})
	}
}

func TestPairDeviceKeychainWriteFailureIsRecoverableAndSanitized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"device-token-secret"}`))
	}))
	defer server.Close()

	state := &memoryStateStore{}
	tokens := &memoryTokenStore{saveErr: errors.New("keychain unavailable for raw-device-token")}
	app := NewApp(Dependencies{
		ConfigStore: &memoryConfigStore{cfg: appsettings.Config{APIURL: server.URL}},
		StateStore:  state,
		TokenStore:  tokens,
	})

	vm, err := app.PairDevice(context.Background(), "PAIR-KEYCHAIN")
	if err == nil {
		t.Fatalf("PairDevice() error = nil, want keychain write error")
	}
	if vm.ConnectionState != appstate.ConnectionStateRecoverableFailure {
		t.Fatalf("ConnectionState = %q, want recoverable failure", vm.ConnectionState)
	}
	if tokens.token != "" {
		t.Fatalf("token = %q, want no retained token after failed save", tokens.token)
	}
	for _, surface := range []string{err.Error(), vm.Diagnostics.LastSanitizedError, state.history[0].Error} {
		for _, secret := range []string{"PAIR-KEYCHAIN", "device-token-secret", "raw-device-token"} {
			if strings.Contains(surface, secret) {
				t.Fatalf("keychain failure leaked %q: %q", secret, surface)
			}
		}
	}
}

func TestInspectHumanCredentialSurfacesExcludesUsernamePasswordAndCognitoFields(t *testing.T) {
	report, err := NewApp(Dependencies{}).InspectHumanCredentialSurfaces(context.Background())
	if err != nil {
		t.Fatalf("InspectHumanCredentialSurfaces() error = %v", err)
	}
	assertNoHumanCredentialFields(t, report.UIFields)
	assertNoHumanCredentialFields(t, report.LocalConfigFields)
	assertNoHumanCredentialFields(t, report.SQLiteFields)
	assertNoHumanCredentialFields(t, report.KeychainWriteLabels)
	assertNoHumanCredentialFields(t, report.OutboundRequestFields)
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
	snapshot  appstate.Snapshot
	history   []appstate.StatusRecord
	loadErr   error
	appendErr error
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
	if s.appendErr != nil {
		return s.appendErr
	}
	s.history = append([]appstate.StatusRecord{record}, s.history...)
	s.snapshot.LatestStatus = &s.history[0]
	if record.CheckResult == appstate.CheckResultSuccess {
		occurredAt := record.OccurredAt
		s.snapshot.LastSuccessfulCheck = &occurredAt
	}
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
	token       string
	err         error
	saveErr     error
	readErr     error
	deleteErr   error
	saveCalls   int
	deleteCalls int
}

func (s *memoryTokenStore) SaveDeviceToken(token string) error {
	s.saveCalls++
	if s.err != nil {
		return s.err
	}
	if s.saveErr != nil {
		return s.saveErr
	}
	s.token = token
	return nil
}

func (s *memoryTokenStore) DeviceToken() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.readErr != nil {
		return "", s.readErr
	}
	if s.token == "" {
		return "", auth.ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *memoryTokenStore) DeleteDeviceToken() error {
	s.deleteCalls++
	if s.err != nil {
		return s.err
	}
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.token = ""
	return nil
}

type staticMetadataProvider struct {
	metadata api.DeviceMetadata
	err      error
}

func (p staticMetadataProvider) Metadata(ctx context.Context) (api.DeviceMetadata, error) {
	if p.err != nil {
		return api.DeviceMetadata{}, p.err
	}
	return p.metadata, nil
}

type fixedClock struct {
	at time.Time
}

func (c fixedClock) Now() time.Time {
	return c.at
}

func keysOf(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func assertNoHumanCredentialFields(t *testing.T, fields []string) {
	t.Helper()
	for _, field := range fields {
		normalized := strings.ToLower(strings.ReplaceAll(field, "_", ""))
		switch {
		case strings.Contains(normalized, "username"):
			t.Fatalf("human credential field present: %q", field)
		case strings.Contains(normalized, "password"):
			t.Fatalf("human credential field present: %q", field)
		case strings.Contains(normalized, "cognito"):
			t.Fatalf("human credential field present: %q", field)
		}
	}
}
