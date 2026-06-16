package watermark

import "context"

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
	AppDataDir string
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
	return CursorEnvelope{}, ErrNotImplemented
}

// SaveCursor validates and persists a versioned cursor for exactly one source
// stream without changing quarantine or run metadata.
func (s *SQLiteStore) SaveCursor(ctx context.Context, stream SourceStream, cursor CursorEnvelope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrNotImplemented
}

// LoadCursor returns the durable cursor for exactly one source stream.
func (s *SQLiteStore) LoadCursor(ctx context.Context, stream SourceStream) (CursorEnvelope, error) {
	if err := ctx.Err(); err != nil {
		return CursorEnvelope{}, err
	}
	return CursorEnvelope{}, ErrNotImplemented
}

// AdvanceAfterBatch atomically applies safe cloud results, quarantines, and
// metadata for one proposed stream cursor advancement.
func (s *SQLiteStore) AdvanceAfterBatch(ctx context.Context, attempt BatchAdvance) (AdvanceResult, error) {
	if err := ctx.Err(); err != nil {
		return AdvanceResult{}, err
	}
	return AdvanceResult{}, ErrNotImplemented
}

// AdvanceCompareAndSwap advances a stream only when expected still matches the
// current durable cursor.
func (s *SQLiteStore) AdvanceCompareAndSwap(ctx context.Context, stream SourceStream, expected CursorEnvelope, proposed CursorEnvelope) (AdvanceResult, error) {
	if err := ctx.Err(); err != nil {
		return AdvanceResult{}, err
	}
	return AdvanceResult{}, ErrNotImplemented
}

// RecordRunMetadata persists sync-run metadata separately from cursor JSON.
func (s *SQLiteStore) RecordRunMetadata(ctx context.Context, stream SourceStream, metadata SyncRunMetadata) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrNotImplemented
}

// LoadStreamStatus returns cursor, quarantine, metadata, and sanitized
// diagnostic status for one stream.
func (s *SQLiteStore) LoadStreamStatus(ctx context.Context, stream SourceStream) (StreamStatus, error) {
	if err := ctx.Err(); err != nil {
		return StreamStatus{}, err
	}
	return StreamStatus{}, ErrNotImplemented
}

// TryAcquireStreamLock attempts to reserve one stream before scanning or
// uploading can begin.
func (s *SQLiteStore) TryAcquireStreamLock(ctx context.Context, stream SourceStream) (StreamLock, LockOutcome, error) {
	if err := ctx.Err(); err != nil {
		return nil, LockOutcome{}, err
	}
	return nil, LockOutcome{}, ErrNotImplemented
}

// ResetCursor clears only the active cursor for one stream, preserving
// quarantine records and run metadata.
func (s *SQLiteStore) ResetCursor(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrNotImplemented
}

// PurgeStream deletes cursor, quarantine, and run metadata records for one
// stream without affecting neighboring stream keys.
func (s *SQLiteStore) PurgeStream(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrNotImplemented
}

// Restart returns a new store instance rooted at the same app data directory.
func (s *SQLiteStore) Restart(ctx context.Context) (Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ErrNotImplemented
}

// InjectAtomicWriteFailure configures the scaffold or test harness to fail the
// next atomic write for a stream.
func (s *SQLiteStore) InjectAtomicWriteFailure(ctx context.Context, stream SourceStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrNotImplemented
}

// DataDirectory returns the app data directory used for durable watermark
// storage.
func (s *SQLiteStore) DataDirectory() string {
	return s.AppDataDir
}
