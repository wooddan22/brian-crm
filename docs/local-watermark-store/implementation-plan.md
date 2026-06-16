# Phase Plan: Local Watermark Store

## Phase ordering rationale
The implementation starts with the local watermark domain and cursor persistence because every later sync-engine rule depends on stable stream identity, recoverable validation failures, and durable save/load semantics. Batch advancement comes next because it is the core safety rule: the store may only move forward after safe cloud results or persisted quarantines. Run metadata and observability follow because they are separate from cursor JSON but must join batch writes before the data-integrity phase can close. Concurrency is then layered over the stable store through per-stream locking and compare-and-swap. Debug reset and purge come after the data model is complete. The final phase turns on restart, durability, and acceptance-harness integration across the completed store.

## Phase 1: Stream Cursor Domain And Durable Persistence
- **Seam / boundary:** New client watermark-store package, likely `client/internal/watermark`, with SQLite-backed cursor save/load rooted in the local app data directory.
- **Owns (interfaces/components):** `SourceStream` identity, source-specific cursor types or envelopes, Apple Mail cursor validator, iMessage cursor validator, recoverable local state error type, `InitialCursor`, `SaveCursor`, `LoadCursor`, and initial SQLite schema for per-stream cursor rows keyed by `source_system`, `source_account`, and `source_stream_id`.
- **Phase-scoped tests (written in Stage 5):** Unit tests for stream-key equality and validation; table tests for malformed, missing-version, wrong-source, missing-field Apple Mail/iMessage cursors; SQLite save/load tests for multiple streams; reopen-store cursor persistence tests.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (full), AC-3 (full), AC-4 (full), AC-5 (full), AC-15 (partial - cursor durability only), AC-17 (partial - recoverable validation errors only).
- **Context-fit note:** Working set is limited to requirements, acceptance tests AC-1 through AC-5, existing SQLite app-state style, and the new package. It avoids batch results, quarantine, metadata, locks, and debug operations, so it fits comfortably in the early context band.
- **Leaves system green:** Yes - `go test ./client/internal/watermark ./client/tests/acceptance` with AC-1 through AC-5 enabled and later acceptance tests still pending/skipped.

## Phase 2: Batch Advancement And Quarantine Transaction
- **Seam / boundary:** Watermark-store batch advancement API over cursor rows and quarantine rows.
- **Owns (interfaces/components):** `AdvanceAfterBatch`, safe-result classification for `created` and `duplicate`, unsafe-result handling for item `error`, request failure, timeout, and unknown results, quarantine persistence for item-level `invalid`, sanitized quarantine diagnostics, and transactional cursor-plus-quarantine writes.
- **Phase-scoped tests (written in Stage 5):** Table tests for safe and unsafe cloud result combinations; invalid-item quarantine tests requiring source identity, validation details, and sanitized diagnostics; transaction rollback tests when quarantine persistence fails; duplicate replay advancement tests.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-8 (full), AC-9 (partial - duplicate advancement rule complete; restart verified in Phase 6), AC-16 (partial - cursor/quarantine atomicity complete), AC-17 (partial - quarantine diagnostics sanitization).
- **Context-fit note:** Working set is Phase 1 store code, batch-related acceptance tests AC-6 through AC-9 and AC-16 slices, and fake cloud result structs. It deliberately excludes run metadata, locking, debug operations, and app shell concerns.
- **Leaves system green:** Yes - `go test ./client/internal/watermark ./client/tests/acceptance` with AC-1 through AC-8 partially/fully enabled and previous tests still passing.

## Phase 3: Sync Run Metadata And Diagnostic Status
- **Seam / boundary:** Watermark-store metadata and diagnostics repository separate from cursor JSON, integrated into batch writes where applicable.
- **Owns (interfaces/components):** `RecordRunMetadata`, `LoadStreamStatus`, run metadata rows with `last_started_at`, `last_finished_at`, `last_successful_at`, created/duplicate/invalid/quarantined/error counts, sanitized last error, diagnostic aggregation, and transaction participation for batch metadata writes.
- **Phase-scoped tests (written in Stage 5):** Metadata save/load tests independent of cursor JSON; count and timestamp persistence tests; sanitized last-error tests; batch advancement with cursor, quarantine, and metadata in one transaction; injected metadata-write failure rollback tests.
- **Acceptance criteria satisfied:** AC-10 (full), AC-16 (full), AC-17 (partial - metadata and quarantine diagnostics complete before restart verification), AC-15 (partial - metadata/quarantine durability by reopen-store component tests).
- **Context-fit note:** Working set is the watermark package plus metadata-specific acceptance tests. It does not require concurrency locks, compare-and-swap, reset/purge, Mail/iMessage readers, or cloud API code.
- **Leaves system green:** Yes - `go test ./client/internal/watermark ./client/tests/acceptance` with AC-10 and AC-16 enabled, prior enabled acceptance tests still passing.

## Phase 4: Per-Stream Concurrency Controls
- **Seam / boundary:** Store-level compare-and-swap plus engine-level per-stream lock boundary.
- **Owns (interfaces/components):** `AdvanceCompareAndSwap`, stale cursor conflict error, lock manager keyed by `SourceStream`, `TryAcquireStreamLock`, release semantics, and no-scan/no-upload outcomes for rejected or delayed overlapping runs.
- **Phase-scoped tests (written in Stage 5):** CAS success and stale-conflict tests; concurrent stream-key independence tests; lock acquisition/release tests; second-run rejection/delay tests proving scanner/uploader sentinels are not called.
- **Acceptance criteria satisfied:** AC-11 (full), AC-12 (full), AC-7 (reinforced - stale or unsafe attempts preserve durable cursor), AC-16 (reinforced - stale writes cannot partially overwrite progress).
- **Context-fit note:** Working set is narrow because cursor persistence and batch transactions already exist. The phase reads only lock/CAS code, related tests, and source-stream identity rules.
- **Leaves system green:** Yes - `go test ./client/internal/watermark ./client/tests/acceptance` with AC-11 and AC-12 enabled, previous tests still passing.

## Phase 5: Debug Reset And Full Purge
- **Seam / boundary:** Developer-only maintenance API over the watermark-store repository, not normal Wails UI.
- **Owns (interfaces/components):** `ResetCursor` for clearing only the active cursor, `PurgeStream` for removing cursor/quarantine/metadata records for one stream, guardrails that keep these operations out of normal user-facing controls, and scoped deletion by full source-stream key.
- **Phase-scoped tests (written in Stage 5):** Reset preserves quarantine and run metadata; purge removes cursor/quarantine/metadata only for the selected stream; neighboring stream state is preserved; API naming or package placement makes the operations developer/debug-only.
- **Acceptance criteria satisfied:** AC-13 (full), AC-14 (full), AC-2 (reinforced - operations are scoped by full stream key).
- **Context-fit note:** Working set is small and storage-focused: existing repository methods, reset/purge tests, and stream scoping. It avoids batch advancement and locking internals except for shared transaction helpers.
- **Leaves system green:** Yes - `go test ./client/internal/watermark ./client/tests/acceptance` with AC-13 and AC-14 enabled, prior tests still passing.

## Phase 6: Restart Durability And Acceptance Harness Integration
- **Seam / boundary:** Acceptance-test harness wiring plus final restart/reopen behavior over the completed store.
- **Owns (interfaces/components):** Concrete `newLocalWatermarkStoreHarness` for acceptance tests, local app data directory path handling, restart/reopen helper, final diagnostic redaction checks after restart, and end-to-end acceptance activation for the complete feature.
- **Phase-scoped tests (written in Stage 5):** Reopen-store tests for cursor, quarantine, metadata, and diagnostics; acceptance harness tests for duplicate replay after restart; final redaction surface tests; package-wide green run.
- **Acceptance criteria satisfied:** AC-9 (full), AC-15 (full), AC-17 (full), plus final end-to-end confirmation for AC-1 through AC-16 through the acceptance harness.
- **Context-fit note:** Working set is the full but already implemented watermark package plus the pending acceptance file. This phase should avoid adding new store behavior; it is an integration and activation pass, so context remains manageable.
- **Leaves system green:** Yes - `go test ./client/...` with all Local Watermark Store acceptance tests enabled and passing.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1, Phase 5 (reinforced) | Phase 1 |
| AC-3 | Phase 1 | Phase 1 |
| AC-4 | Phase 1 | Phase 1 |
| AC-5 | Phase 1 | Phase 1 |
| AC-6 | Phase 2 | Phase 2 |
| AC-7 | Phase 2, Phase 4 (reinforced) | Phase 2 |
| AC-8 | Phase 2 | Phase 2 |
| AC-9 | Phase 2 (partial), Phase 6 | Phase 6 |
| AC-10 | Phase 3 | Phase 3 |
| AC-11 | Phase 4 | Phase 4 |
| AC-12 | Phase 4 | Phase 4 |
| AC-13 | Phase 5 | Phase 5 |
| AC-14 | Phase 5 | Phase 5 |
| AC-15 | Phase 1 (partial), Phase 3 (partial), Phase 6 | Phase 6 |
| AC-16 | Phase 2 (partial), Phase 3, Phase 4 (reinforced) | Phase 3 |
| AC-17 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 6 | Phase 6 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
