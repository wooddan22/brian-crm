# Feature: Local Watermark Store

## Summary
Local Watermark Store persists per-source sync progress for the macOS Wails sync app so sync state survives restarts and duplicate sends are avoided or safely handled. It favors at-least-once delivery: a message is never marked synced until cloud persistence has succeeded or the item has been explicitly quarantined as permanently invalid.

## Users
- Sync engine: loads, locks, advances, resets, and reports source-stream progress.
- Local Wails app data directory: stores durable SQLite state across restarts.
- Apple Mail reader: reads and writes Apple Mail stream cursors.
- iMessage reader: reads and writes iMessage stream cursors.

## Requirements
- Persist watermark state in the local Wails app data directory using durable local storage.
- Track watermarks per source stream, keyed by `source_system`, `source_account`, and `source_stream_id`.
- Store source-specific, versioned cursor JSON rather than a single shared timestamp or ID.
- Advance a cursor only after cloud results prove all messages up to that cursor are safe.
- Treat cloud `created` and `duplicate` item results as safe success states.
- Do not advance past transient item errors, request-level failures, timeouts, or unknown results.
- Allow item-level `invalid` messages to be quarantined and skipped after diagnostics are persisted.
- Persist sync-run metadata separately from cursor state.
- Prevent overlapping sync runs from overwriting newer progress.
- Support debug-only reset/resync operations without adding normal Wails UI controls in this phase.

## Acceptance Criteria

### AC-1: Empty stream initialization
- Given a source stream has no stored cursor
- When the sync engine asks for its starting cursor
- Then the store returns an explicit reader-provided initial cursor that defaults to the beginning of available local history

### AC-2: Per-stream cursor persistence
- Given Apple Mail and iMessage have multiple source streams
- When each stream saves progress
- Then each cursor is persisted independently by `source_system`, `source_account`, and `source_stream_id`

### AC-3: Versioned cursor validation
- Given cursor JSON is missing its version, has the wrong source system, or is malformed
- When the store loads or saves it
- Then the operation fails with a recoverable local state error and does not silently advance progress

### AC-4: Apple Mail cursor fields
- Given an Apple Mail stream cursor is saved
- When it is validated
- Then it includes cursor version, source system, mailbox identity, highest stable message row/source ID, last source timestamp, and same-timestamp tie-breaker message ID

### AC-5: iMessage cursor fields
- Given an iMessage stream cursor is saved
- When it is validated
- Then it includes cursor version, source system, chat or service stream identity, highest `message.ROWID`, last source timestamp, and source GUID/message ID when available

### AC-6: Advance after durable cloud success
- Given a batch is uploaded for one source stream
- When every message up to a proposed cursor returns `created` or `duplicate`
- Then the store advances the stream cursor to the proposed cursor

### AC-7: Do not advance on unsafe failures
- Given a batch upload returns an item `error`, request-level failure, timeout, or unknown result before the proposed cursor
- When the sync engine attempts to save progress
- Then the cursor remains at the previous durable value

### AC-8: Quarantine invalid item
- Given a message returns item-level `invalid`
- When the sync engine records its source identity, validation details, and sanitized diagnostics as a quarantine
- Then the store allows the cursor to advance past that message

### AC-9: Restart after cloud success before local save
- Given cloud persistence succeeded but the app crashed before the cursor save completed
- When the app restarts
- Then the sync engine resumes from the last stored cursor and safely resends already-created messages, relying on cloud `duplicate` results to advance

### AC-10: Sync metadata persistence
- Given a sync run starts, finishes, succeeds, or fails
- When the sync engine records run metadata
- Then the store persists `last_started_at`, `last_finished_at`, `last_successful_at`, created/duplicate/invalid/quarantined/error counts, and sanitized last error separately from cursor JSON

### AC-11: Per-stream lock
- Given a sync run is already active for a source stream
- When another run attempts to sync the same stream
- Then the second run is rejected or delayed without scanning or uploading that stream concurrently

### AC-12: Compare-and-swap advancement
- Given a sync run scanned from cursor A
- When it tries to advance to cursor B
- Then the store writes B only if the current stored cursor is still A; otherwise it reports a stale cursor conflict

### AC-13: Debug reset
- Given a developer resets a selected source stream
- When the reset runs
- Then the active cursor is cleared while quarantine records and sync-run history are preserved

### AC-14: Debug full purge
- Given a developer requests a full purge for a selected source stream
- When the purge runs
- Then cursor, quarantine records, and run metadata for that stream are removed

## Non-Functional Criteria

### AC-15: Durability
- Given the app process exits and restarts
- When the sync engine loads source-stream state
- Then the latest committed cursor, quarantines, and run metadata are still available from the local app data directory

### AC-16: Data integrity
- Given cursor, quarantine, and metadata updates occur together after a batch result
- When any part of the write fails
- Then the store does not leave partially advanced progress that could skip unsynced messages

### AC-17: Observability
- Given a sync failure or quarantine is recorded
- When status is read after restart
- Then diagnostics are available without raw secrets, message body content, bearer tokens, or pairing codes

## Edge Cases & Constraints
- Duplicate sends are acceptable because the cloud ingestion API is idempotent for `user_id`, `source_system`, `source_account`, and `source_message_id`.
- The store must prefer resending over skipping when local state and cloud state are uncertain.
- A malformed local cursor is recoverable state corruption, not permission to start from an arbitrary later point.
- Reset/resync support is debug-only in this phase.
- Actual Mail/iMessage parsing, cloud ingestion implementation, and AI processing are out of scope.

## Decisions & Assumptions
- Decision: cursors are versioned, source-specific JSON compound cursors.
- Decision: state is stored per source stream, not as one large account-level cursor.
- Decision: `created` and `duplicate` are safe success states for watermark advancement.
- Decision: item-level `invalid` may be quarantined and skipped; transient failures may not.
- Decision: use engine-level per-stream locking plus store-level compare-and-swap.
- Assumption: cloud ingestion idempotency from the existing ingestion contract remains available.

## Out of Scope
- Actual Apple Mail SQLite parsing.
- Actual iMessage SQLite parsing.
- Cloud ingestion behavior beyond consuming its item results.
- AI classification, extraction, or processing.
- Normal user-facing reset/resync UI.

## Open / Deferred Questions
- Exact developer command/API shape for reset and full purge.
- Exact `source_stream_id` format for Apple Mail mailbox streams and iMessage streams.
- Future user setting for "sync from now forward" versus "sync all available history."

## Status
[x] Draft  [x] Reviewed  [x] Approved
