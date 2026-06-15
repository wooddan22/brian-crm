package appstate

import (
	"context"
	"errors"
	"time"
)

var ErrNotImplemented = errors.New("app state store not implemented")

// ConnectionState is the user-visible state label derived by the app facade.
type ConnectionState string

const (
	ConnectionStateNotConfigured      ConnectionState = "Not configured"
	ConnectionStateNotPaired          ConnectionState = "Not paired"
	ConnectionStateChecking           ConnectionState = "Checking"
	ConnectionStateConnected          ConnectionState = "Connected"
	ConnectionStateUnauthorized       ConnectionState = "Unauthorized / revoked"
	ConnectionStateCloudUnreachable   ConnectionState = "Cloud unreachable"
	ConnectionStateSyncPaused         ConnectionState = "Sync paused"
	ConnectionStateRecoverableFailure ConnectionState = "Recoverable error"
)

// CheckResult records the outcome of a cloud reachability/authentication check.
type CheckResult string

const (
	CheckResultUnknown      CheckResult = "unknown"
	CheckResultSuccess      CheckResult = "success"
	CheckResultUnauthorized CheckResult = "unauthorized"
	CheckResultUnreachable  CheckResult = "unreachable"
	CheckResultError        CheckResult = "error"
)

// StatusKind classifies app-visible status history rows.
type StatusKind string

const (
	StatusKindPairingSucceeded StatusKind = "pairing_succeeded"
	StatusKindPairingFailed    StatusKind = "pairing_failed"
	StatusKindCheckStarted     StatusKind = "check_started"
	StatusKindCheckFinished    StatusKind = "check_finished"
	StatusKindBackgroundSaved  StatusKind = "background_saved"
	StatusKindDisconnect       StatusKind = "disconnect"
	StatusKindRecoverableError StatusKind = "recoverable_error"
)

// BackgroundPreference stores the durable background-sync preference in local
// app state for restart rehydration and support diagnostics.
type BackgroundPreference string

const (
	BackgroundPreferencePaused  BackgroundPreference = "paused"
	BackgroundPreferenceEnabled BackgroundPreference = "enabled"
)

// StatusRecord is a sanitized SQLite app-state row. Message and Error must not
// contain raw device tokens or submitted pairing codes.
type StatusRecord struct {
	ID              string
	Kind            StatusKind
	ConnectionState ConnectionState
	CheckResult     CheckResult
	Message         string
	Error           string
	OccurredAt      time.Time
}

// Snapshot is the restart-time local app-state view used by the app facade.
type Snapshot struct {
	BackgroundPreference BackgroundPreference
	LatestStatus         *StatusRecord
	LastSuccessfulCheck  *time.Time
}

// SyncBookkeeping reserves the SQLite boundary for future extraction
// watermarks and retry state without exposing message extraction in this phase.
type SyncBookkeeping struct {
	SourceSystem  string
	SourceAccount string
	Watermark     string
	UpdatedAt     time.Time
}

// Store persists connection status, background preference, and future sync
// bookkeeping in local SQLite app state.
type Store interface {
	LoadSnapshot(ctx context.Context) (Snapshot, error)
	SaveBackgroundPreference(ctx context.Context, preference BackgroundPreference) error
	AppendStatus(ctx context.Context, record StatusRecord) error
	ListStatusHistory(ctx context.Context, limit int) ([]StatusRecord, error)
	SaveSyncBookkeeping(ctx context.Context, item SyncBookkeeping) error
}

// SQLiteStore is the local SQLite-backed app-state store.
type SQLiteStore struct {
	Path string
}

// NewSQLiteStore returns a SQLite app-state store rooted at path.
func NewSQLiteStore(path string) *SQLiteStore {
	return &SQLiteStore{Path: path}
}

// LoadSnapshot returns restart-time state needed to derive the initial view.
func (s *SQLiteStore) LoadSnapshot(ctx context.Context) (Snapshot, error) {
	return Snapshot{}, ErrNotImplemented
}

// SaveBackgroundPreference persists Start/Stop intent without starting
// scheduling or extraction.
func (s *SQLiteStore) SaveBackgroundPreference(ctx context.Context, preference BackgroundPreference) error {
	return ErrNotImplemented
}

// AppendStatus writes a sanitized status-history row.
func (s *SQLiteStore) AppendStatus(ctx context.Context, record StatusRecord) error {
	return ErrNotImplemented
}

// ListStatusHistory returns recent sanitized status-history rows.
func (s *SQLiteStore) ListStatusHistory(ctx context.Context, limit int) ([]StatusRecord, error) {
	return nil, ErrNotImplemented
}

// SaveSyncBookkeeping persists future sync bookkeeping without triggering
// extraction, scheduling, or uploads.
func (s *SQLiteStore) SaveSyncBookkeeping(ctx context.Context, item SyncBookkeeping) error {
	return ErrNotImplemented
}
