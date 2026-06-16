# Acceptance Suite: Local Watermark Store

## Artifact Metadata
- Feature Directory: `docs/local-watermark-store/`
- Source Requirements: `docs/local-watermark-store/requirements.md`
- Output File: `docs/local-watermark-store/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/local_watermark_store_acceptance_test.go`

## Source
- Requirements Document: `docs/local-watermark-store/requirements.md`
- Codebase Analysis Summary: The client module already has local SQLite app-state storage and acceptance tests under `client/tests/acceptance`. Existing sync bookkeeping is too coarse for this feature because it stores one watermark string by source system/account; the new suite pins source-stream keys, versioned source-specific cursor JSON, atomic advancement rules, quarantine handling, run metadata, locking, compare-and-swap, debug reset/purge, durability, and sanitized diagnostics.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Local persistence tests: real temporary SQLite database rooted in the local app data directory abstraction once scaffolding introduces it.
- Sync-engine tests: app or engine-level harness with fake Apple Mail/iMessage readers and fake cloud upload results.
- Concurrency tests: deterministic per-stream lock and compare-and-swap harness; no real Mail/iMessage databases or cloud API calls.
- External dependencies: Cloud ingestion is represented by item result objects (`created`, `duplicate`, `invalid`, `error`, unknown, request failure, timeout). Apple Mail and iMessage parsing are out of scope and should remain fake source streams.

## Testing Strategy Summary
The acceptance suite treats the local watermark store as the durable contract between source readers, the sync engine, and local app state. Tests assert only observable behavior: initial cursor selection, per-stream persistence, cursor validation, safe and unsafe advancement, quarantine semantics, restart recovery, metadata visibility, locking, compare-and-swap conflicts, debug reset/purge behavior, atomic writes, durability, and redacted diagnostics. All tests are pending today because the concrete watermark-store interface does not exist yet; code scaffolding should wire the local acceptance harness to the real interface without renaming AC-tagged tests.

---

## Test Cases

### Test: Empty Stream Initialization Returns Reader Initial Cursor
- **Maps to AC:** AC-1
- **Type:** Client Acceptance
- **Description:** Verifies a stream with no saved state starts from the explicit reader-provided initial cursor, defaulting to the beginning of available local history.
- **Given:** A source stream has no stored cursor.
- **When:** The sync engine asks the store for the starting cursor.
- **Then:** The returned cursor equals the reader initial cursor and is not inferred from an arbitrary later point.
- **External Dependencies:** Fake source stream and local store harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `InitialCursor(ctx, stream, readerInitialCursor)`.
- **Meaningful Red Signal:** Test fails because a missing cursor returns an empty string, current time, latest local row, or another skip-prone default.

### Test: Per Stream Cursor Persistence Is Keyed Independently
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + Persistence
- **Description:** Verifies Apple Mail and iMessage streams persist independently by `source_system`, `source_account`, and `source_stream_id`.
- **Given:** Multiple Apple Mail mailbox streams and iMessage chat streams.
- **When:** Each stream saves a different cursor.
- **Then:** Loading each stream returns only its own cursor.
- **External Dependencies:** Temporary local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `SaveCursor` and `LoadCursor`.
- **Meaningful Red Signal:** Test fails because state is keyed only by account, only by source system, or by one shared watermark.

### Test: Versioned Cursor Validation Rejects Invalid Cursors Recoverably
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Negative
- **Description:** Verifies missing versions, source-system mismatches, and malformed cursor payloads fail as recoverable local state errors without advancing.
- **Given:** A valid durable cursor already exists.
- **When:** invalid cursor JSON is loaded or saved.
- **Then:** the operation returns a recoverable local state error and the prior cursor remains durable.
- **External Dependencies:** Temporary local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** cursor validator and recoverable error type.
- **Meaningful Red Signal:** Test fails because malformed local state silently resets to a later cursor or overwrites valid progress.

### Test: Apple Mail Cursor Requires Stable Compound Fields
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies Apple Mail cursors include version, source system, mailbox identity, highest stable row/source ID, last source timestamp, and same-timestamp tie-breaker message ID.
- **Given:** An Apple Mail stream cursor is saved.
- **When:** it is validated and loaded.
- **Then:** all required compound fields are present, and missing-field variants are rejected recoverably.
- **External Dependencies:** Fake Apple Mail stream.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Apple Mail cursor schema validator.
- **Meaningful Red Signal:** Test fails because the cursor can be reduced to a single timestamp or row ID.

### Test: iMessage Cursor Requires Chat Row Timestamp And Guid Fields
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies iMessage cursors include version, source system, chat/service stream identity, highest `message.ROWID`, last source timestamp, and source GUID/message ID when available.
- **Given:** An iMessage stream cursor is saved.
- **When:** it is validated and loaded.
- **Then:** all required iMessage fields are present, and missing required fields are rejected recoverably.
- **External Dependencies:** Fake iMessage stream.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** iMessage cursor schema validator.
- **Meaningful Red Signal:** Test fails because iMessage state is stored as one account-level timestamp.

### Test: Advance After Created And Duplicate Results
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Sync Behavior
- **Description:** Verifies the cursor advances only after every message up to the proposed cursor returns safe `created` or `duplicate`.
- **Given:** A batch for one source stream and a proposed cursor.
- **When:** every item result up to the cursor is `created` or `duplicate`.
- **Then:** the store advances to the proposed cursor.
- **External Dependencies:** Fake cloud item results.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** batch advancement command.
- **Meaningful Red Signal:** Test fails because duplicates are treated as unsafe or cursor advancement is detached from upload results.

### Test: Unsafe Batch Results Do Not Advance Cursor
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + Negative + Parameterized
- **Description:** Verifies item errors, request-level failures, timeouts, and unknown results before the proposed cursor preserve the prior durable cursor.
- **Given:** A previous cursor and an attempted batch advancement.
- **When:** any unsafe result occurs before the proposed cursor.
- **Then:** the cursor remains at the previous durable value.
- **External Dependencies:** Fake cloud item and request outcomes.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** unsafe-result classifier.
- **Meaningful Red Signal:** Test fails because uncertain cloud state can skip unsynced messages.

### Test: Quarantine Invalid Item Allows Cursor Advance With Sanitized Diagnostics
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + Persistence + Security
- **Description:** Verifies an item-level `invalid` result can be skipped only after source identity, validation details, and sanitized diagnostics are persisted as a quarantine.
- **Given:** One invalid item exists before the proposed cursor.
- **When:** the sync engine records a complete quarantine.
- **Then:** the cursor can advance and the quarantine remains inspectable without sensitive content.
- **External Dependencies:** Fake cloud item results and local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** quarantine writer included in batch transaction.
- **Meaningful Red Signal:** Test fails because invalid items block forever, advance without diagnostics, or leak message body/secrets.

### Test: Restart After Cloud Success Before Local Save Resends And Advances On Duplicates
- **Maps to AC:** AC-9
- **Type:** Client Acceptance + Crash Recovery
- **Description:** Verifies at-least-once recovery when cloud persistence succeeded but the local cursor save did not complete before crash.
- **Given:** The cloud accepted a batch but the store still contains the previous cursor.
- **When:** the app restarts and resends those messages.
- **Then:** cloud `duplicate` results are accepted and advance the cursor.
- **External Dependencies:** Restartable local store harness and fake duplicate results.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** restart/reopen store harness.
- **Meaningful Red Signal:** Test fails because the engine skips ahead after crash or treats duplicates as fatal.

### Test: Sync Metadata Persists Separately From Cursor JSON
- **Maps to AC:** AC-10
- **Type:** Client Acceptance + Persistence
- **Description:** Verifies sync-run metadata is persisted independently from cursor JSON.
- **Given:** A run starts, finishes, succeeds, or fails.
- **When:** metadata is recorded.
- **Then:** `last_started_at`, `last_finished_at`, `last_successful_at`, created/duplicate/invalid/quarantined/error counts, and sanitized last error are available separately from the cursor.
- **External Dependencies:** Temporary local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** run metadata repository.
- **Meaningful Red Signal:** Test fails because run status is embedded in cursor JSON or lost on load.

### Test: Per Stream Lock Rejects Or Delays Overlapping Runs
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + Concurrency
- **Description:** Verifies a second run for the same source stream cannot scan or upload while the first run is active.
- **Given:** One run holds the stream lock.
- **When:** another run attempts to sync the same stream.
- **Then:** it is rejected or delayed before scanning/uploading.
- **External Dependencies:** Deterministic lock harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** per-stream lock manager.
- **Meaningful Red Signal:** Test fails because overlapping runs can race and overwrite progress.

### Test: Compare And Swap Advances Only From Expected Cursor
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Concurrency
- **Description:** Verifies a run that scanned from cursor A can write cursor B only while A is still current.
- **Given:** A concurrent run has already advanced the stream from A to C.
- **When:** a stale run tries to advance from A to B.
- **Then:** the store reports a stale cursor conflict and preserves C.
- **External Dependencies:** Deterministic local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** compare-and-swap advancement method.
- **Meaningful Red Signal:** Test fails because stale runs overwrite newer progress.

### Test: Debug Reset Clears Cursor And Preserves Quarantine And History
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Debug Operation
- **Description:** Verifies debug reset clears only the active cursor for a selected stream.
- **Given:** A stream has cursor, quarantine records, and run metadata.
- **When:** debug reset runs.
- **Then:** the cursor is cleared while quarantines and sync-run history remain.
- **External Dependencies:** Debug command harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** stream reset command/API.
- **Meaningful Red Signal:** Test fails because reset deletes diagnostics/history or leaves active cursor intact.

### Test: Debug Full Purge Removes Stream Cursor Quarantines And Metadata
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Debug Operation
- **Description:** Verifies full purge removes all local watermark-store records for a selected stream.
- **Given:** A stream has cursor, quarantine records, and run metadata.
- **When:** full purge runs.
- **Then:** cursor, quarantine records, and metadata for that stream are removed.
- **External Dependencies:** Debug command harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** stream purge command/API.
- **Meaningful Red Signal:** Test fails because purge leaves stale records or purges the wrong stream.

### Test: Durability Survives Process Restart From App Data Directory
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Non-Functional + Persistence
- **Description:** Verifies latest committed cursor, quarantines, and run metadata survive app restart from the local Wails app data directory.
- **Given:** Stream state has been committed.
- **When:** the app process exits and a new store instance opens the same app data directory.
- **Then:** cursor, quarantines, and run metadata are still available.
- **External Dependencies:** Restartable temporary app data directory.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** app-data-rooted SQLite store.
- **Meaningful Red Signal:** Test fails because state is held only in memory or written outside the app data directory.

### Test: Batch State Writes Are Atomic Across Cursor Quarantine And Metadata
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Non-Functional + Failure
- **Description:** Verifies a batch-result write cannot partially advance progress if cursor, quarantine, or metadata persistence fails.
- **Given:** cursor, quarantine, and metadata updates are attempted together.
- **When:** any part of the write fails.
- **Then:** no partially advanced cursor or partial quarantine/metadata state remains.
- **External Dependencies:** Store harness with injected write failure.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** transactional batch state write.
- **Meaningful Red Signal:** Test fails because a cursor advances while related quarantine or metadata writes roll back.

### Test: Observability Diagnostics Survive Restart And Redact Sensitive Content
- **Maps to AC:** AC-17
- **Type:** Client Acceptance + Non-Functional + Security
- **Description:** Verifies failure/quarantine diagnostics remain available after restart without raw secrets, message body content, bearer tokens, or pairing codes.
- **Given:** a sync failure or quarantine is recorded.
- **When:** status is read after restart.
- **Then:** diagnostics are available and redacted.
- **External Dependencies:** Restartable local store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** diagnostics sanitizer used by metadata and quarantine persistence.
- **Meaningful Red Signal:** Test fails because diagnostics are lost or expose sensitive content.

---

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Empty stream initialization | `TestAC1EmptyStreamInitializationReturnsReaderInitialCursor` | behavior |
| AC-2 | Per-stream cursor persistence | `TestAC2PerStreamCursorPersistenceIsKeyedIndependently` | persistence |
| AC-3 | Versioned cursor validation | `TestAC3VersionedCursorValidationRejectsInvalidCursorsRecoverably` | negative |
| AC-4 | Apple Mail cursor fields | `TestAC4AppleMailCursorRequiresStableCompoundFields` | behavior + parameterized |
| AC-5 | iMessage cursor fields | `TestAC5IMessageCursorRequiresChatRowTimestampAndGuidFields` | behavior + parameterized |
| AC-6 | Advance after durable cloud success | `TestAC6AdvanceAfterCreatedAndDuplicateResults` | behavior |
| AC-7 | Do not advance on unsafe failures | `TestAC7UnsafeBatchResultsDoNotAdvanceCursor` | negative + parameterized |
| AC-8 | Quarantine invalid item | `TestAC8QuarantineInvalidItemAllowsCursorAdvanceWithSanitizedDiagnostics` | behavior + security |
| AC-9 | Restart after cloud success before local save | `TestAC9RestartAfterCloudSuccessBeforeLocalSaveResendsAndAdvancesOnDuplicates` | crash recovery |
| AC-10 | Sync metadata persistence | `TestAC10SyncMetadataPersistsSeparatelyFromCursorJSON` | persistence |
| AC-11 | Per-stream lock | `TestAC11PerStreamLockRejectsOrDelaysOverlappingRuns` | concurrency |
| AC-12 | Compare-and-swap advancement | `TestAC12CompareAndSwapAdvancesOnlyFromExpectedCursor` | concurrency |
| AC-13 | Debug reset | `TestAC13DebugResetClearsCursorAndPreservesQuarantineAndHistory` | debug operation |
| AC-14 | Debug full purge | `TestAC14DebugFullPurgeRemovesStreamCursorQuarantinesAndMetadata` | debug operation |
| AC-15 | Durability | `TestAC15DurabilitySurvivesProcessRestartFromAppDataDirectory` | non-functional + persistence |
| AC-16 | Data integrity | `TestAC16BatchStateWritesAreAtomicAcrossCursorQuarantineAndMetadata` | non-functional + failure |
| AC-17 | Observability | `TestAC17ObservabilityDiagnosticsSurviveRestartAndRedactSensitiveContent` | non-functional + security |

## Coverage Notes
- ACs with parameterized tests: AC-3, AC-4, AC-5, AC-7.
- Cross-component ACs: AC-6, AC-7, AC-8, AC-9, AC-10, AC-11, AC-12, AC-15, AC-16, AC-17.
- Security-sensitive ACs: AC-8, AC-10, AC-17.
- Non-functional ACs: AC-15 durability, AC-16 atomic data integrity, AC-17 observability/redaction.
- Concurrency ACs: AC-11 and AC-12 require deterministic lock/CAS tests, not timing-sensitive goroutine sleeps.
- Gaps or risks: the exact developer command/API shape for reset and purge is deferred in the requirements, so tests pin behavior through a harness-level debug API and should be wired to the final command shape during scaffolding. Exact `source_stream_id` formats are also deferred, so acceptance tests use representative stable IDs without making the format itself normative.

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
