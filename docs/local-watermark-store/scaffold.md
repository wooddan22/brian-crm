# Scaffold: Local Watermark Store

## Module structure
- Phase 1 stream cursor domain and durable persistence:
  - `client/internal/watermark/types.go`
  - `client/internal/watermark/errors.go`
  - `client/internal/watermark/store.go`
- Phase 2 batch advancement and quarantine transaction:
  - `client/internal/watermark/types.go`
  - `client/internal/watermark/store.go`
- Phase 3 sync run metadata and diagnostic status:
  - `client/internal/watermark/types.go`
  - `client/internal/watermark/store.go`
- Phase 4 per-stream concurrency controls:
  - `client/internal/watermark/types.go`
  - `client/internal/watermark/store.go`
- Phase 5 debug reset and full purge:
  - `client/internal/watermark/store.go`
- Phase 6 restart durability and acceptance harness integration:
  - `client/internal/watermark/store.go`
  - `client/tests/acceptance/local_watermark_store_acceptance_test.go`

## Public surface
- `watermark.SourceStream`
  - Full stream key: `SourceSystem`, `SourceAccount`, and `SourceStreamID`.
- `watermark.CursorEnvelope`
  - Versioned source-specific cursor envelope with source system and cursor field values.
- `watermark.Store`
  - `InitialCursor(ctx context.Context, stream SourceStream, readerInitialCursor CursorEnvelope) (CursorEnvelope, error)` - returns the reader-provided initial cursor when no durable cursor exists.
  - `SaveCursor(ctx context.Context, stream SourceStream, cursor CursorEnvelope) error` - validates and persists one stream cursor.
  - `LoadCursor(ctx context.Context, stream SourceStream) (CursorEnvelope, error)` - loads one stream cursor.
  - `AdvanceAfterBatch(ctx context.Context, attempt BatchAdvance) (AdvanceResult, error)` - atomically applies safe batch results, quarantines, metadata, and cursor advancement.
  - `AdvanceCompareAndSwap(ctx context.Context, stream SourceStream, expected CursorEnvelope, proposed CursorEnvelope) (AdvanceResult, error)` - advances only if the durable cursor still equals the expected cursor.
  - `RecordRunMetadata(ctx context.Context, stream SourceStream, metadata SyncRunMetadata) error` - records run metadata outside cursor JSON.
  - `LoadStreamStatus(ctx context.Context, stream SourceStream) (StreamStatus, error)` - returns cursor, quarantine, metadata, and diagnostics for one stream.
  - `TryAcquireStreamLock(ctx context.Context, stream SourceStream) (StreamLock, LockOutcome, error)` - reserves one stream before scanning or uploading.
  - `ResetCursor(ctx context.Context, stream SourceStream) error` - clears only the active cursor for one stream.
  - `PurgeStream(ctx context.Context, stream SourceStream) error` - deletes cursor, quarantine, and metadata records for one stream.
  - `Restart(ctx context.Context) (Store, error)` - returns a new store rooted at the same app data directory.
  - `InjectAtomicWriteFailure(ctx context.Context, stream SourceStream) error` - test hook for atomicity verification.
  - `DataDirectory() string` - exposes the app data directory used for durability tests.
- `watermark.SQLiteStore`
  - `NewSQLiteStore(appDataDir string) *SQLiteStore` - constructs the app-data-rooted store scaffold.
- Supporting types:
  - `BatchAdvance`, `ItemResult`, `ItemResultStatus`, `QuarantineRecord`, `SyncRunMetadata`, `AdvanceResult`, `StreamStatus`, `StreamLock`, and `LockOutcome`.
- Error values:
  - `ErrNotImplemented` - loud scaffold failure.
  - `ErrRecoverableLocalState` - malformed or incompatible local cursor state.
  - `ErrStaleCursorConflict` - compare-and-swap conflict.

## Acceptance suite status
- Tests resolving against scaffold: 17/17 top-level AC tests.
- Tests reaching good red: 17/17 top-level AC tests, with AC-7 table subcases also reaching `local watermark store not implemented`.
- Default suite behavior: acceptance tests remain skipped unless `LOCAL_WATERMARK_STORE_ACCEPTANCE=1` is set.
- Any test still failing for the wrong reason: none observed.

## Design notes / open interface questions
- The `Store` interface is intentionally broad enough to expose every planned phase seam while the implementation remains in `SQLiteStore`.
- `InjectAtomicWriteFailure` is included for the acceptance harness and should stay isolated from normal app/UI flows during implementation.
- Cursor shape remains source-specific via `CursorEnvelope.Values`; source validators can be implemented without changing acceptance-test imports.
- `Restart` lives on the store scaffold because the acceptance harness needs to prove same-directory reopen behavior without adding a separate test-only wrapper yet.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved - scaffold complete, suite at good red
