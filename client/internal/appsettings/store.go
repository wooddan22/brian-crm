package appsettings

import (
	"context"
	"errors"
)

var ErrNotImplemented = errors.New("app settings store not implemented")

// BackgroundPreference records the user's saved background-sync intent in
// non-secret local config.
type BackgroundPreference string

const (
	BackgroundPreferencePaused  BackgroundPreference = "paused"
	BackgroundPreferenceEnabled BackgroundPreference = "enabled"
)

// Config is the non-secret native-app configuration persisted outside
// Keychain. It must never contain raw device tokens or submitted pairing codes.
type Config struct {
	APIURL               string               `json:"api_url"`
	BackgroundPreference BackgroundPreference `json:"background_preference"`
}

// Store persists non-secret native-app settings.
type Store interface {
	Load(ctx context.Context) (Config, error)
	Save(ctx context.Context, cfg Config) error
}

// FileStore is the local config-file backed settings store.
type FileStore struct {
	Path string
}

// NewFileStore returns a file-backed settings store rooted at path.
func NewFileStore(path string) *FileStore {
	return &FileStore{Path: path}
}

// Load returns the saved non-secret settings or an error that can be surfaced
// as a recoverable app state.
func (s *FileStore) Load(ctx context.Context) (Config, error) {
	return Config{}, ErrNotImplemented
}

// Save persists non-secret settings. Raw device tokens and submitted pairing
// codes are invalid inputs for this store.
func (s *FileStore) Save(ctx context.Context, cfg Config) error {
	return ErrNotImplemented
}
