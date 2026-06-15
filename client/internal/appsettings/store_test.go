package appsettings

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileStoreSaveLoadRoundTrip(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "settings", "config.json")
	store := NewFileStore(path)

	cfg := Config{
		APIURL:               "https://crm.example.test",
		BackgroundPreference: BackgroundPreferenceEnabled,
	}
	if err := store.Save(ctx, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got != cfg {
		t.Fatalf("Load() = %#v, want %#v", got, cfg)
	}
}

func TestFileStoreLoadMissingReturnsDefaultConfig(t *testing.T) {
	got, err := NewFileStore(filepath.Join(t.TempDir(), "missing.json")).Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.APIURL != "" {
		t.Fatalf("APIURL = %q, want empty", got.APIURL)
	}
	if got.BackgroundPreference != BackgroundPreferencePaused {
		t.Fatalf("BackgroundPreference = %q, want %q", got.BackgroundPreference, BackgroundPreferencePaused)
	}
}

func TestFileStoreDoesNotPersistSecretMaterial(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "config.json")
	store := NewFileStore(path)

	err := store.Save(ctx, Config{
		APIURL:               "https://crm.example.test",
		BackgroundPreference: BackgroundPreferencePaused,
	})
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	for _, secret := range []string{"raw-device-token", "PAIR-123", "Authorization", "Bearer"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("config file contains secret marker %q: %s", secret, string(raw))
		}
	}
}
