package watermark

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var errInjectedAtomicWriteFailure = errors.New("injected atomic watermark write failure")

// Store persists and coordinates local source-stream watermark state.
type Store interface {
	InitialCursor(ctx context.Context, stream SourceStream, readerInitialCursor CursorEnvelope) (CursorEnvelope, error)
	SaveCursor(ctx context.Context, stream SourceStream, cursor CursorEnvelope) error
	LoadCursor(ctx context.Context, stream SourceStream) (CursorEnvelope, error)
	AdvanceAfterBatch(ctx context.Context, attempt BatchAdvance) (AdvanceResult, error)
	AdvanceCompareAndSwap(ctx context.Context, stream SourceStream, expected CursorEnvelope, proposed CursorEnvelope) (AdvanceResult, error)
	RecordRunMetadata(ctx context.Context, stream SourceStream, metadata SyncRunMetadata) error
	LoadStreamStatus(ctx context.Context, stream SourceStream) (StreamStatus, error)
	TryAcquireStreamLock(ctx context.Context, stream SourceStream) (StreamLock, LockOutcome, error)
	ResetCursor(ctx context.Context, stream SourceStream) error
	PurgeStream(ctx context.Context, stream SourceStream) error
	Restart(ctx context.Context) (Store, error)
	InjectAtomicWriteFailure(ctx context.Context, stream SourceStream) error
	DataDirectory() string
}

// StreamLock represents exclusive access to sync one source stream.
type StreamLock interface {
	Release() error
}

// SQLiteStore is the local app-data-rooted watermark store. The scaffold
// exposes its public contract before the SQLite implementation is built.
type SQLiteStore struct {
	AppDataDir          string
	mu                  sync.Mutex
	failNextAtomicWrite map[string]bool
	streamLocks         map[string]bool
}

// NewSQLiteStore returns a local watermark store rooted in the Wails app data
// directory. The scaffolded store fails loudly until phase implementation.
func NewSQLiteStore(appDataDir string) *SQLiteStore {
	return &SQLiteStore{AppDataDir: appDataDir}
}

// InitialCursor returns a reader-provided initial cursor when no durable cursor
// exists for the stream.
func (s *SQLiteStore) InitialCursor(ctx context.Context, stream SourceStream, readerInitialCursor CursorEnvelope) (CursorEnvelope, error) {
	if err := ctx.Err(); err != nil {
		return CursorEnvelope{}, err
	}
	if err := validateStream(stream); err != nil {
		return CursorEnvelope{}, err
	}
	if err := validateCursorForStream(stream, readerInitialCursor); err != nil {
		return CursorEnvelope{}, err
	}
	cursor, err := s.LoadCursor(ctx, stream)
	if errors.Is(err, sql.ErrNoRows) {
		return cloneCursorEnvelope(readerInitialCursor), nil
	}
	if err != nil {
		return CursorEnvelope{}, err
	}
	return cursor, nil
}

// SaveCursor validates and persists a versioned cursor for exactly one source
// stream without changing quarantine or run metadata.
func (s *SQLiteStore) SaveCursor(ctx context.Context, stream SourceStream, cursor CursorEnvelope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateStream(stream); err != nil {
		return err
	}
	if err := validateCursorForStream(stream, cursor); err != nil {
		return err
	}
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	payload, err := json.Marshal(cursor)
	if err != nil {
		return recoverableLocalState("marshal cursor: %v", err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO watermark_cursors(source_system, source_account, source_stream_id, cursor_json, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(source_system, source_account, source_stream_id) DO UPDATE SET
			cursor_json = excluded.cursor_json,
			updated_at = excluded.updated_at
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID, string(payload), time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// LoadCursor returns the durable cursor for exactly one source stream.
func (s *SQLiteStore) LoadCursor(ctx context.Context, stream SourceStream) (CursorEnvelope, error) {
	if err := ctx.Err(); err != nil {
		return CursorEnvelope{}, err
	}
	if err := validateStream(stream); err != nil {
		return CursorEnvelope{}, err
	}
	db, err := s.open(ctx)
	if err != nil {
		return CursorEnvelope{}, err
	}
	defer db.Close()

	var payload string
	err = db.QueryRowContext(ctx, `
		SELECT cursor_json
		FROM watermark_cursors
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID).Scan(&payload)
	if err != nil {
		return CursorEnvelope{}, err
	}
	cursor, err := decodeCursor(payload)
	if err != nil {
		return CursorEnvelope{}, err
	}
	if err := validateCursorForStream(stream, cursor); err != nil {
		return CursorEnvelope{}, err
	}
	return cursor, nil
}

// AdvanceAfterBatch atomically applies safe cloud results, quarantines, and
// metadata for one proposed stream cursor advancement.
func (s *SQLiteStore) AdvanceAfterBatch(ctx context.Context, attempt BatchAdvance) (AdvanceResult, error) {
	if err := ctx.Err(); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateStream(attempt.Stream); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateCursorForStream(attempt.Stream, attempt.ExpectedCursor); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateCursorForStream(attempt.Stream, attempt.ProposedCursor); err != nil {
		return AdvanceResult{}, err
	}
	if attempt.RequestErr != nil || attempt.TimedOut {
		cursor, err := s.currentCursorOrExpected(ctx, attempt.Stream, attempt.ExpectedCursor)
		if err != nil {
			return AdvanceResult{}, err
		}
		return AdvanceResult{Cursor: cursor}, nil
	}

	quarantines, unsafe, err := quarantinesForBatch(attempt.ItemResults, attempt.Quarantines)
	if err != nil {
		cursor, loadErr := s.currentCursorOrExpected(ctx, attempt.Stream, attempt.ExpectedCursor)
		if loadErr != nil {
			return AdvanceResult{}, loadErr
		}
		return AdvanceResult{Cursor: cursor}, err
	}
	if unsafe {
		cursor, err := s.currentCursorOrExpected(ctx, attempt.Stream, attempt.ExpectedCursor)
		if err != nil {
			return AdvanceResult{}, err
		}
		return AdvanceResult{Cursor: cursor}, nil
	}

	db, err := s.open(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AdvanceResult{}, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, quarantine := range quarantines {
		quarantine.Diagnostics = sanitizeDiagnostic(quarantine.Diagnostics)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO watermark_quarantines(
				source_system, source_account, source_stream_id,
				source_message_id, source_identity, validation_details, diagnostics, created_at
			)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source_system, source_account, source_stream_id, source_message_id) DO UPDATE SET
				source_identity = excluded.source_identity,
				validation_details = excluded.validation_details,
				diagnostics = excluded.diagnostics
		`, attempt.Stream.SourceSystem, attempt.Stream.SourceAccount, attempt.Stream.SourceStreamID,
			quarantine.SourceMessageID, quarantine.SourceIdentity, quarantine.ValidationDetails, quarantine.Diagnostics, now); err != nil {
			return AdvanceResult{}, err
		}
	}
	payload, err := json.Marshal(attempt.ProposedCursor)
	if err != nil {
		return AdvanceResult{}, recoverableLocalState("marshal cursor: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO watermark_cursors(source_system, source_account, source_stream_id, cursor_json, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(source_system, source_account, source_stream_id) DO UPDATE SET
			cursor_json = excluded.cursor_json,
			updated_at = excluded.updated_at
	`, attempt.Stream.SourceSystem, attempt.Stream.SourceAccount, attempt.Stream.SourceStreamID, string(payload), now); err != nil {
		return AdvanceResult{}, err
	}
	if s.consumeAtomicWriteFailure(attempt.Stream) {
		return AdvanceResult{}, errInjectedAtomicWriteFailure
	}
	if !attempt.Metadata.IsZero() {
		if err := writeRunMetadata(ctx, tx, attempt.Stream, attempt.Metadata, now); err != nil {
			return AdvanceResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AdvanceResult{}, err
	}
	return AdvanceResult{Advanced: true, Cursor: cloneCursorEnvelope(attempt.ProposedCursor)}, nil
}

// AdvanceCompareAndSwap advances a stream only when expected still matches the
// current durable cursor.
func (s *SQLiteStore) AdvanceCompareAndSwap(ctx context.Context, stream SourceStream, expected CursorEnvelope, proposed CursorEnvelope) (AdvanceResult, error) {
	if err := ctx.Err(); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateStream(stream); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateCursorForStream(stream, expected); err != nil {
		return AdvanceResult{}, err
	}
	if err := validateCursorForStream(stream, proposed); err != nil {
		return AdvanceResult{}, err
	}
	db, err := s.open(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AdvanceResult{}, err
	}
	defer tx.Rollback()

	var currentPayload string
	err = tx.QueryRowContext(ctx, `
		SELECT cursor_json
		FROM watermark_cursors
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID).Scan(&currentPayload)
	if errors.Is(err, sql.ErrNoRows) {
		return AdvanceResult{Conflict: true}, ErrStaleCursorConflict
	}
	if err != nil {
		return AdvanceResult{}, err
	}
	current, err := decodeCursor(currentPayload)
	if err != nil {
		return AdvanceResult{}, err
	}
	if err := validateCursorForStream(stream, current); err != nil {
		return AdvanceResult{}, err
	}
	if !cursorEnvelopeEqual(current, expected) {
		return AdvanceResult{Conflict: true, Cursor: current}, ErrStaleCursorConflict
	}

	proposedPayload, err := json.Marshal(proposed)
	if err != nil {
		return AdvanceResult{}, recoverableLocalState("marshal cursor: %v", err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE watermark_cursors
		SET cursor_json = ?, updated_at = ?
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ? AND cursor_json = ?
	`, string(proposedPayload), time.Now().UTC().Format(time.RFC3339Nano),
		stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID, currentPayload)
	if err != nil {
		return AdvanceResult{}, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return AdvanceResult{}, err
	}
	if rowsAffected != 1 {
		return AdvanceResult{Conflict: true, Cursor: current}, ErrStaleCursorConflict
	}
	if err := tx.Commit(); err != nil {
		return AdvanceResult{}, err
	}
	return AdvanceResult{Advanced: true, Cursor: cloneCursorEnvelope(proposed)}, nil
}

// RecordRunMetadata persists sync-run metadata separately from cursor JSON.
func (s *SQLiteStore) RecordRunMetadata(ctx context.Context, stream SourceStream, metadata SyncRunMetadata) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateStream(stream); err != nil {
		return err
	}
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	return writeRunMetadata(ctx, db, stream, metadata, time.Now().UTC().Format(time.RFC3339Nano))
}

// LoadStreamStatus returns cursor, quarantine, metadata, and sanitized
// diagnostic status for one stream.
func (s *SQLiteStore) LoadStreamStatus(ctx context.Context, stream SourceStream) (StreamStatus, error) {
	if err := ctx.Err(); err != nil {
		return StreamStatus{}, err
	}
	if err := validateStream(stream); err != nil {
		return StreamStatus{}, err
	}
	db, err := s.open(ctx)
	if err != nil {
		return StreamStatus{}, err
	}
	defer db.Close()

	status := StreamStatus{}
	var payload string
	err = db.QueryRowContext(ctx, `
		SELECT cursor_json
		FROM watermark_cursors
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID).Scan(&payload)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return StreamStatus{}, err
	}
	if err == nil {
		cursor, err := decodeCursor(payload)
		if err != nil {
			return StreamStatus{}, err
		}
		if err := validateCursorForStream(stream, cursor); err != nil {
			return StreamStatus{}, err
		}
		status.Cursor = &cursor
	}

	rows, err := db.QueryContext(ctx, `
		SELECT source_message_id, source_identity, validation_details, diagnostics
		FROM watermark_quarantines
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
		ORDER BY created_at, source_message_id
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID)
	if err != nil {
		return StreamStatus{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var quarantine QuarantineRecord
		if err := rows.Scan(&quarantine.SourceMessageID, &quarantine.SourceIdentity, &quarantine.ValidationDetails, &quarantine.Diagnostics); err != nil {
			return StreamStatus{}, err
		}
		status.Quarantines = append(status.Quarantines, quarantine)
		status.Diagnostics = append(status.Diagnostics, quarantine.Diagnostics)
	}
	if err := rows.Err(); err != nil {
		return StreamStatus{}, err
	}
	metadata, found, err := loadRunMetadata(ctx, db, stream)
	if err != nil {
		return StreamStatus{}, err
	}
	if found {
		status.Metadata = metadata
		if metadata.LastError != "" {
			status.Diagnostics = append(status.Diagnostics, metadata.LastError)
		}
	}
	return status, nil
}

// TryAcquireStreamLock attempts to reserve one stream before scanning or
// uploading can begin.
func (s *SQLiteStore) TryAcquireStreamLock(ctx context.Context, stream SourceStream) (StreamLock, LockOutcome, error) {
	if err := ctx.Err(); err != nil {
		return nil, LockOutcome{}, err
	}
	if err := validateStream(stream); err != nil {
		return nil, LockOutcome{}, err
	}
	key := streamStorageKey(stream)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streamLocks == nil {
		s.streamLocks = map[string]bool{}
	}
	if s.streamLocks[key] {
		return nil, LockOutcome{Delayed: true}, nil
	}
	s.streamLocks[key] = true
	return &sqliteStreamLock{store: s, key: key}, LockOutcome{Acquired: true}, nil
}

// ResetCursor clears only the active cursor for one stream, preserving
// quarantine records and run metadata.
func (s *SQLiteStore) ResetCursor(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateStream(stream); err != nil {
		return err
	}
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
		DELETE FROM watermark_cursors
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID)
	return err
}

// PurgeStream deletes cursor, quarantine, and run metadata records for one
// stream without affecting neighboring stream keys.
func (s *SQLiteStore) PurgeStream(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateStream(stream); err != nil {
		return err
	}
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, statement := range []string{
		`DELETE FROM watermark_cursors WHERE source_system = ? AND source_account = ? AND source_stream_id = ?`,
		`DELETE FROM watermark_quarantines WHERE source_system = ? AND source_account = ? AND source_stream_id = ?`,
		`DELETE FROM watermark_run_metadata WHERE source_system = ? AND source_account = ? AND source_stream_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, statement, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Restart returns a new store instance rooted at the same app data directory.
func (s *SQLiteStore) Restart(ctx context.Context) (Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return NewSQLiteStore(s.AppDataDir), nil
}

// InjectAtomicWriteFailure configures the scaffold or test harness to fail the
// next atomic write for a stream.
func (s *SQLiteStore) InjectAtomicWriteFailure(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateStream(stream); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNextAtomicWrite == nil {
		s.failNextAtomicWrite = map[string]bool{}
	}
	s.failNextAtomicWrite[streamStorageKey(stream)] = true
	return nil
}

// DataDirectory returns the app data directory used for durable watermark
// storage.
func (s *SQLiteStore) DataDirectory() string {
	return s.AppDataDir
}

func (s *SQLiteStore) open(ctx context.Context) (*sql.DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.AppDataDir == "" {
		return nil, fmt.Errorf("watermark app data directory is required")
	}
	if err := os.MkdirAll(s.AppDataDir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", filepath.Join(s.AppDataDir, "watermark-store.sqlite"))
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
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS watermark_cursors (
			source_system TEXT NOT NULL,
			source_account TEXT NOT NULL,
			source_stream_id TEXT NOT NULL,
			cursor_json TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(source_system, source_account, source_stream_id)
		);
		CREATE TABLE IF NOT EXISTS watermark_quarantines (
			source_system TEXT NOT NULL,
			source_account TEXT NOT NULL,
			source_stream_id TEXT NOT NULL,
			source_message_id TEXT NOT NULL,
			source_identity TEXT NOT NULL,
			validation_details TEXT NOT NULL,
			diagnostics TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(source_system, source_account, source_stream_id, source_message_id)
		);
		CREATE TABLE IF NOT EXISTS watermark_run_metadata (
			source_system TEXT NOT NULL,
			source_account TEXT NOT NULL,
			source_stream_id TEXT NOT NULL,
			last_started_at TEXT NOT NULL,
			last_finished_at TEXT NOT NULL,
			last_successful_at TEXT NOT NULL,
			created_count INTEGER NOT NULL,
			duplicate_count INTEGER NOT NULL,
			invalid_count INTEGER NOT NULL,
			quarantined_count INTEGER NOT NULL,
			error_count INTEGER NOT NULL,
			last_error TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(source_system, source_account, source_stream_id)
		)
	`)
	return err
}

func validateStream(stream SourceStream) error {
	if stream.SourceSystem == "" {
		return recoverableLocalState("stream source_system is required")
	}
	if stream.SourceAccount == "" {
		return recoverableLocalState("stream source_account is required")
	}
	if stream.SourceStreamID == "" {
		return recoverableLocalState("stream source_stream_id is required")
	}
	return nil
}

func validateCursorForStream(stream SourceStream, cursor CursorEnvelope) error {
	if cursor.Malformed {
		return recoverableLocalState("cursor is marked malformed")
	}
	if cursor.Version == 0 {
		return recoverableLocalState("cursor version is required")
	}
	if cursor.Version != 1 {
		return recoverableLocalState("unsupported cursor version %d", cursor.Version)
	}
	if cursor.SourceSystem == "" {
		return recoverableLocalState("cursor source_system is required")
	}
	if cursor.SourceSystem != stream.SourceSystem {
		return recoverableLocalState("cursor source_system %q does not match stream source_system %q", cursor.SourceSystem, stream.SourceSystem)
	}
	switch cursor.SourceSystem {
	case "apple_mail":
		return requireCursorFields(cursor, "mailbox_id", "highest_rowid", "last_source_timestamp", "tie_breaker_message_id")
	case "imessage":
		return requireCursorFields(cursor, "stream_identity", "highest_message_rowid", "last_source_timestamp")
	default:
		return recoverableLocalState("unsupported cursor source_system %q", cursor.SourceSystem)
	}
}

func requireCursorFields(cursor CursorEnvelope, fields ...string) error {
	if cursor.Values == nil {
		return recoverableLocalState("cursor values are required")
	}
	for _, field := range fields {
		if cursor.Values[field] == "" {
			return recoverableLocalState("cursor field %q is required", field)
		}
	}
	return nil
}

func decodeCursor(payload string) (CursorEnvelope, error) {
	var cursor CursorEnvelope
	if err := json.Unmarshal([]byte(payload), &cursor); err != nil {
		return CursorEnvelope{}, recoverableLocalState("decode cursor JSON: %v", err)
	}
	if cursor.Values == nil {
		cursor.Values = map[string]string{}
	}
	return cursor, nil
}

func (s *SQLiteStore) currentCursorOrExpected(ctx context.Context, stream SourceStream, expected CursorEnvelope) (CursorEnvelope, error) {
	cursor, err := s.LoadCursor(ctx, stream)
	if errors.Is(err, sql.ErrNoRows) {
		return cloneCursorEnvelope(expected), nil
	}
	if err != nil {
		return CursorEnvelope{}, err
	}
	return cursor, nil
}

func (s *SQLiteStore) consumeAtomicWriteFailure(stream SourceStream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.failNextAtomicWrite[streamStorageKey(stream)] {
		return false
	}
	delete(s.failNextAtomicWrite, streamStorageKey(stream))
	return true
}

func quarantinesForBatch(results []ItemResult, records []QuarantineRecord) ([]QuarantineRecord, bool, error) {
	recordsByMessageID := map[string]QuarantineRecord{}
	for _, record := range records {
		recordsByMessageID[record.SourceMessageID] = record
	}

	var quarantines []QuarantineRecord
	for _, result := range results {
		switch result.Result {
		case ItemResultCreated, ItemResultDuplicate:
			continue
		case ItemResultInvalid:
			quarantine, ok := recordsByMessageID[result.SourceMessageID]
			if !ok {
				return nil, false, recoverableLocalState("invalid item %q is missing quarantine record", result.SourceMessageID)
			}
			if err := validateQuarantineRecord(result.SourceMessageID, quarantine); err != nil {
				return nil, false, err
			}
			quarantines = append(quarantines, quarantine)
		case ItemResultError, ItemResultUnknown:
			return nil, true, nil
		default:
			return nil, true, nil
		}
	}
	return quarantines, false, nil
}

func validateQuarantineRecord(sourceMessageID string, record QuarantineRecord) error {
	if record.SourceMessageID != sourceMessageID {
		return recoverableLocalState("quarantine source_message_id %q does not match invalid item %q", record.SourceMessageID, sourceMessageID)
	}
	if record.SourceMessageID == "" {
		return recoverableLocalState("quarantine source_message_id is required")
	}
	if record.SourceIdentity == "" {
		return recoverableLocalState("quarantine source_identity is required")
	}
	if record.ValidationDetails == "" {
		return recoverableLocalState("quarantine validation_details are required")
	}
	if record.Diagnostics == "" {
		return recoverableLocalState("quarantine diagnostics are required")
	}
	return nil
}

type metadataWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type metadataReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func writeRunMetadata(ctx context.Context, writer metadataWriter, stream SourceStream, metadata SyncRunMetadata, updatedAt string) error {
	metadata.LastError = sanitizeDiagnostic(metadata.LastError)
	_, err := writer.ExecContext(ctx, `
		INSERT INTO watermark_run_metadata(
			source_system, source_account, source_stream_id,
			last_started_at, last_finished_at, last_successful_at,
			created_count, duplicate_count, invalid_count, quarantined_count, error_count,
			last_error, updated_at
		)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_system, source_account, source_stream_id) DO UPDATE SET
			last_started_at = excluded.last_started_at,
			last_finished_at = excluded.last_finished_at,
			last_successful_at = excluded.last_successful_at,
			created_count = excluded.created_count,
			duplicate_count = excluded.duplicate_count,
			invalid_count = excluded.invalid_count,
			quarantined_count = excluded.quarantined_count,
			error_count = excluded.error_count,
			last_error = excluded.last_error,
			updated_at = excluded.updated_at
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID,
		formatMetadataTime(metadata.LastStartedAt), formatMetadataTime(metadata.LastFinishedAt), formatMetadataTime(metadata.LastSuccessfulAt),
		metadata.CreatedCount, metadata.DuplicateCount, metadata.InvalidCount, metadata.QuarantinedCount, metadata.ErrorCount,
		metadata.LastError, updatedAt)
	return err
}

func loadRunMetadata(ctx context.Context, reader metadataReader, stream SourceStream) (SyncRunMetadata, bool, error) {
	var metadata SyncRunMetadata
	var lastStartedAt, lastFinishedAt, lastSuccessfulAt string
	err := reader.QueryRowContext(ctx, `
		SELECT
			last_started_at, last_finished_at, last_successful_at,
			created_count, duplicate_count, invalid_count, quarantined_count, error_count,
			last_error
		FROM watermark_run_metadata
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID).Scan(
		&lastStartedAt, &lastFinishedAt, &lastSuccessfulAt,
		&metadata.CreatedCount, &metadata.DuplicateCount, &metadata.InvalidCount, &metadata.QuarantinedCount, &metadata.ErrorCount,
		&metadata.LastError,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncRunMetadata{}, false, nil
	}
	if err != nil {
		return SyncRunMetadata{}, false, err
	}
	var parseErr error
	if metadata.LastStartedAt, parseErr = parseMetadataTime("last_started_at", lastStartedAt); parseErr != nil {
		return SyncRunMetadata{}, false, parseErr
	}
	if metadata.LastFinishedAt, parseErr = parseMetadataTime("last_finished_at", lastFinishedAt); parseErr != nil {
		return SyncRunMetadata{}, false, parseErr
	}
	if metadata.LastSuccessfulAt, parseErr = parseMetadataTime("last_successful_at", lastSuccessfulAt); parseErr != nil {
		return SyncRunMetadata{}, false, parseErr
	}
	metadata.LastError = sanitizeDiagnostic(metadata.LastError)
	return metadata, true, nil
}

func formatMetadataTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func parseMetadataTime(field string, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, recoverableLocalState("decode run metadata %s: %v", field, err)
	}
	return parsed, nil
}

func streamStorageKey(stream SourceStream) string {
	return stream.SourceSystem + "\x00" + stream.SourceAccount + "\x00" + stream.SourceStreamID
}

type sqliteStreamLock struct {
	store *SQLiteStore
	key   string
	once  sync.Once
}

func (l *sqliteStreamLock) Release() error {
	if l == nil || l.store == nil {
		return nil
	}
	l.once.Do(func() {
		l.store.mu.Lock()
		defer l.store.mu.Unlock()
		delete(l.store.streamLocks, l.key)
	})
	return nil
}

func sanitizeDiagnostic(diagnostic string) string {
	redacted := diagnostic
	for _, pattern := range diagnosticRedactionPatterns {
		redacted = pattern.ReplaceAllString(redacted, "[redacted]")
	}
	return redacted
}

var diagnosticRedactionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s+[a-z0-9._~+/=-]+`),
	regexp.MustCompile(`(?i)raw-device-token[=:\s-]*[^\s,;]*`),
	regexp.MustCompile(`(?i)PAIR-[a-z0-9-]+`),
	regexp.MustCompile(`(?i)secret-pairing-code[=:\s-]*[^\s,;]*`),
	regexp.MustCompile(`(?is)message body:\s*.*`),
}

func cloneCursorEnvelope(cursor CursorEnvelope) CursorEnvelope {
	cloned := CursorEnvelope{
		Version:      cursor.Version,
		SourceSystem: cursor.SourceSystem,
		Values:       map[string]string{},
		Malformed:    cursor.Malformed,
	}
	for key, value := range cursor.Values {
		cloned.Values[key] = value
	}
	return cloned
}

func cursorEnvelopeEqual(left, right CursorEnvelope) bool {
	if left.Version != right.Version || left.SourceSystem != right.SourceSystem || left.Malformed != right.Malformed {
		return false
	}
	if len(left.Values) != len(right.Values) {
		return false
	}
	for key, leftValue := range left.Values {
		if right.Values[key] != leftValue {
			return false
		}
	}
	return true
}

func recoverableLocalState(format string, args ...any) error {
	return &RecoverableLocalStateError{Reason: fmt.Sprintf(format, args...)}
}
