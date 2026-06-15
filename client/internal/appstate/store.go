package appstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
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
	db, err := s.open(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	defer db.Close()

	snapshot := Snapshot{BackgroundPreference: BackgroundPreferencePaused}
	var pref string
	err = db.QueryRowContext(ctx, `SELECT value FROM app_preferences WHERE key = 'background_preference'`).Scan(&pref)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Snapshot{}, err
	default:
		snapshot.BackgroundPreference = BackgroundPreference(pref)
	}
	if snapshot.BackgroundPreference == "" {
		snapshot.BackgroundPreference = BackgroundPreferencePaused
	}

	latest, err := latestStatus(ctx, db)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.LatestStatus = latest

	lastSuccess, err := lastSuccessfulCheck(ctx, db)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.LastSuccessfulCheck = lastSuccess
	return snapshot, nil
}

// SaveBackgroundPreference persists Start/Stop intent without starting
// scheduling or extraction.
func (s *SQLiteStore) SaveBackgroundPreference(ctx context.Context, preference BackgroundPreference) error {
	if preference == "" {
		preference = BackgroundPreferencePaused
	}
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, `
		INSERT INTO app_preferences(key, value, updated_at)
		VALUES('background_preference', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
	`, string(preference), time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// AppendStatus writes a sanitized status-history row.
func (s *SQLiteStore) AppendStatus(ctx context.Context, record StatusRecord) error {
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if record.ID == "" {
		record.ID = fmt.Sprintf("status-%d", time.Now().UTC().UnixNano())
	}
	if record.OccurredAt.IsZero() {
		record.OccurredAt = time.Now().UTC()
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO status_history(id, kind, connection_state, check_result, message, error, occurred_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
	`, record.ID, string(record.Kind), string(record.ConnectionState), string(record.CheckResult), record.Message, record.Error, record.OccurredAt.UTC().Format(time.RFC3339Nano))
	return err
}

// ListStatusHistory returns recent sanitized status-history rows.
func (s *SQLiteStore) ListStatusHistory(ctx context.Context, limit int) ([]StatusRecord, error) {
	db, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if limit <= 0 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `
		SELECT id, kind, connection_state, check_result, message, error, occurred_at
		FROM status_history
		ORDER BY occurred_at DESC, rowid DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []StatusRecord
	for rows.Next() {
		record, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// SaveSyncBookkeeping persists future sync bookkeeping without triggering
// extraction, scheduling, or uploads.
func (s *SQLiteStore) SaveSyncBookkeeping(ctx context.Context, item SyncBookkeeping) error {
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = time.Now().UTC()
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO sync_bookkeeping(source_system, source_account, watermark, updated_at)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(source_system, source_account) DO UPDATE SET
			watermark = excluded.watermark,
			updated_at = excluded.updated_at
	`, item.SourceSystem, item.SourceAccount, item.Watermark, item.UpdatedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) open(ctx context.Context) (*sql.DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", s.Path)
	if err != nil {
		return nil, err
	}
	if err := ensureSchema(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ensureSchema(ctx context.Context, db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS app_preferences (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS status_history (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			connection_state TEXT NOT NULL,
			check_result TEXT NOT NULL,
			message TEXT NOT NULL,
			error TEXT NOT NULL,
			occurred_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sync_bookkeeping (
			source_system TEXT NOT NULL,
			source_account TEXT NOT NULL,
			watermark TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(source_system, source_account)
		)`,
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

type statusScanner interface {
	Scan(dest ...any) error
}

func latestStatus(ctx context.Context, db *sql.DB) (*StatusRecord, error) {
	row := db.QueryRowContext(ctx, `
		SELECT id, kind, connection_state, check_result, message, error, occurred_at
		FROM status_history
		ORDER BY occurred_at DESC, rowid DESC
		LIMIT 1
	`)
	record, err := scanStatus(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func lastSuccessfulCheck(ctx context.Context, db *sql.DB) (*time.Time, error) {
	var occurredAt string
	err := db.QueryRowContext(ctx, `
		SELECT occurred_at
		FROM status_history
		WHERE check_result = ?
		ORDER BY occurred_at DESC, rowid DESC
		LIMIT 1
	`, string(CheckResultSuccess)).Scan(&occurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, occurredAt)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func scanStatus(scanner statusScanner) (StatusRecord, error) {
	var record StatusRecord
	var kind, state, result, occurredAt string
	if err := scanner.Scan(&record.ID, &kind, &state, &result, &record.Message, &record.Error, &occurredAt); err != nil {
		return StatusRecord{}, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, occurredAt)
	if err != nil {
		return StatusRecord{}, err
	}
	record.Kind = StatusKind(kind)
	record.ConnectionState = ConnectionState(state)
	record.CheckResult = CheckResult(result)
	record.OccurredAt = parsed
	return record, nil
}
