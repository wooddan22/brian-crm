# Phase Plan: iMessage Reader MVP

## Phase ordering rationale
The implementation should start at the local source boundary: before any row can be trusted, the app must prove `chat.db` is readable, opened read-only, and structurally supported. Once that gate is stable, the next slice establishes deterministic scan bounds, cursor filtering, first-run lookback, and chunking so later normalization work operates over a safe, ordered stream. Core message normalization follows, covering identity, timestamps, direction, account, text, participants, and skip rules. Edits and attachments are split out because they add separate identity and privacy constraints. Sync/watermark advancement comes after the reader can propose a cursor and chunks. The final phase closes diagnostics, metadata, and full acceptance integration across all surfaces.

This plan was written after scaffold creation. The existing scaffold broadly matches these seams; implementation should still review it against this phase plan before Phase 1 starts, especially the production `chat.db` source adapter fields and the global iMessage stream contract.

## Phase 1: Source Access, Compatibility, And Read-Only Gate
- **Seam / boundary:** `client/internal/localmail` iMessage reader entrypoint and `chat.db` access/probe boundary.
- **Owns (interfaces/components):** `IMessageReader.ProbeCompatibility`, `IMessageReader.OpenTrace`, source-level error sentinels, read-only SQLite open policy, permission-denied classification, supported-schema probe for `message`, `handle`, `chat`, chat-message joins, and attachment joins, unsupported-schema scan gate, initial diagnostic sanitizer, and any production `chat.db` path/source adapter fields needed by `IMessageStore`.
- **Phase-scoped tests (written in Stage 5):** Unit tests for supported fixture schemas; missing table/join/column variants; permission-denied probe and scan; read-only SQLite DSN/open trace; unsupported schema does not scan; sanitizer coverage for message text, paths, bearer tokens, pairing codes, and unrelated DB content.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (partial - reader gate complete, durable watermark reinforcement in Phase 5), AC-3 (partial - source failure complete, durable watermark reinforcement in Phase 5), AC-21 (full), AC-24 (partial), AC-25 (partial).
- **Context-fit note:** Working set is limited to requirements AC-1 through AC-3/21/24/25, `localmail.IMessageReader`, SQLite access conventions, and acceptance probe/open-trace tests. It avoids row normalization, edit handling, attachments, and sync.
- **Leaves system green:** Yes - `go test ./client/internal/localmail ./client/tests/acceptance` passes with AC-1, AC-2, AC-3, and AC-21 enabled; later AC tests remain pending/skipped.

## Phase 2: Global Cursor, Lookback, And Bounded Scan Planner
- **Seam / boundary:** iMessage scan planner over supported stores, stable row ordering, global cursor filtering, and deterministic chunk emission.
- **Owns (interfaces/components):** `IMessageCursor` comparator, first-run lookback validation and boundary initialization, scan-start upper-bound capture if needed for real SQLite reads, deterministic row ordering by `message.ROWID`, source timestamp, and GUID/revision tie breaker, chunking capped at 100, peak-buffer metrics, and scan result cursor proposal.
- **Phase-scoped tests (written in Stage 5):** Cursor comparator tests for row ID, timestamp, and tie-breaker GUID/revision identities; first-run lookback boundary and >30-day rejection; deterministic chunks for 205+ rows; bounded buffering tests; no full-history scan on first run.
- **Acceptance criteria satisfied:** AC-19 (full), AC-20 (full), AC-22 (partial - bounded planner complete, final integration in Phase 6), AC-25 (partial).
- **Context-fit note:** Working set is the Phase 1 reader shell, cursor and chunking code, and AC-19/20/22 tests. It does not require field normalization, attachment projection, cloud outcomes, or watermark transactions.
- **Leaves system green:** Yes - prior enabled tests plus AC-19 and AC-20 pass; AC-22 planner assertions pass where enabled.

## Phase 3: Core Message Normalization And Safe Skips
- **Seam / boundary:** Normalization from Messages rows and chat/handle joins to `localmail.IMessageCommunication`, excluding edits and attachments.
- **Owns (interfaces/components):** GUID-only dedupe identity, no-ROWID fallback policy, timestamp conversion to UTC RFC3339, invalid timestamp skip/quarantine path, `is_from_me` direction mapping, missing direction skip/quarantine path, stable source account selection/fallback, text message fields, `source_chat_id`, direct/group participant handle normalization, deleted-message omission, empty non-communication skip, and related metadata counters.
- **Phase-scoped tests (written in Stage 5):** Normalizer tests for GUID identity and missing GUID; timestamp valid/invalid variants; direction true/false/missing; stable source account; text message field completeness; group participant sets; one-on-one participant sets; empty and deleted row skips; sanitized skip diagnostics.
- **Acceptance criteria satisfied:** AC-4 (full), AC-5 (full), AC-8 (full), AC-9 (full), AC-10 (full), AC-11 (full), AC-12 (full), AC-14 (full), AC-17 (full), AC-18 (full), AC-24 (partial), AC-25 (partial).
- **Context-fit note:** Working set is focused on source row shapes, `IMessageCommunication`, and normalization tests. It relies on Phase 2 for scan order and cursor proposal, and leaves edits, attachments, upload, and durable cursor writes out of scope.
- **Leaves system green:** Yes - prior enabled tests plus AC-4, AC-5, AC-8 through AC-12, AC-14, AC-17, and AC-18 pass.

## Phase 4: Edit Revisions And Attachment Metadata
- **Seam / boundary:** Optional iMessage revision and attachment projection rules at the reader boundary.
- **Owns (interfaces/components):** Reliable edit marker recognition, deterministic `<guid>#edit:<marker>` identity construction, no invented revisions from text changes alone, attachment-only emission, lightweight attachment metadata projection, filename basename extraction, binary/path exclusion, attachment-related diagnostics, and counters for attachment-only rows and edit revisions.
- **Phase-scoped tests (written in Stage 5):** Edit marker identity tests; previously synced changed text without marker tests; attachment-only message tests; metadata whitelist tests for attachment ID, basename, MIME/UTI, byte size, transfer state; forbidden path/binary emission tests; attachment diagnostics redaction tests.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-13 (full), AC-15 (full), AC-16 (full), AC-24 (partial), AC-25 (partial).
- **Context-fit note:** Working set is the completed core normalizer plus the attachment/edit acceptance cases. It avoids schema probing, scan planning internals, API upload, and watermark persistence.
- **Leaves system green:** Yes - all reader-side functional AC tests except sync/watermark and final observability pass.

## Phase 5: Sync Chunk Outcomes And Global Watermark Safety
- **Seam / boundary:** `client/internal/sync` iMessage upload outcome handling and `client/internal/watermark` cursor advancement.
- **Owns (interfaces/components):** `RunIMessageSyncChunk`, `IMessageSourceStream`, global iMessage stream key, iMessage cursor envelope encode/decode, upload item-result mapping, request-level failure handling, unsafe item-result handling, invalid/quarantine pass-through where needed by the watermark store, and no-advance behavior after source-level unsupported/permission failures.
- **Phase-scoped tests (written in Stage 5):** Sync chunk tests for request failures and unsafe item outcomes; created/duplicate advancement; cursor envelope required fields; global stream key behavior; source failure no-advance paths; invalid/quarantine behavior if the ingestion API returns item-level invalid.
- **Acceptance criteria satisfied:** AC-23 (full), AC-2 (full), AC-3 (full), AC-19 (reinforced).
- **Context-fit note:** Working set is deliberately cross-package but narrow: `localmail.IMessageCursor`, `sync/imessage.go`, `watermark.Store`, and AC-23 tests. Reader extraction behavior is already complete, so this phase reasons only about outcomes and cursor movement.
- **Leaves system green:** Yes - targeted `go test ./client/internal/sync ./client/internal/watermark ./client/tests/acceptance` passes with AC-23 enabled and earlier enabled tests still passing.

## Phase 6: Observability, Privacy, And Acceptance Integration
- **Seam / boundary:** End-to-end fixture harness, scan metadata aggregation, and diagnostics across reader and sync surfaces.
- **Owns (interfaces/components):** Final acceptance harness wiring, run metadata aggregation for scanned/emitted/skipped empty/missing GUID/invalid timestamp/invalid direction/attachment-only/edit revisions/unsupported schema/permission errors, privacy-safe diagnostics across probe, scan, skip, attachment, and sync failures, documentation of production fixture assumptions, and any small scaffold corrections discovered by the full suite.
- **Phase-scoped tests (written in Stage 5):** Mixed scan metadata tests; privacy-surface tests with message text, attachment paths, bearer tokens, pairing codes, and unrelated `chat.db` content; full `IMESSAGE_READER_MVP_ACCEPTANCE=1` acceptance run; full client package test run.
- **Acceptance criteria satisfied:** AC-22 (full), AC-24 (full), AC-25 (full), plus final end-to-end confirmation for AC-1 through AC-23.
- **Context-fit note:** Working set is the completed reader/sync code and the acceptance file. This phase should avoid new extraction behavior; it is an integration, metadata, and redaction closure pass.
- **Leaves system green:** Yes - `IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestIMessageAC` passes, followed by `go test ./client/...`.

## AC → Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|-----------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1 (partial), Phase 5 | Phase 5 |
| AC-3 | Phase 1 (partial), Phase 5 | Phase 5 |
| AC-4 | Phase 3 | Phase 3 |
| AC-5 | Phase 3 | Phase 3 |
| AC-6 | Phase 4 | Phase 4 |
| AC-7 | Phase 4 | Phase 4 |
| AC-8 | Phase 3 | Phase 3 |
| AC-9 | Phase 3 | Phase 3 |
| AC-10 | Phase 3 | Phase 3 |
| AC-11 | Phase 3 | Phase 3 |
| AC-12 | Phase 3 | Phase 3 |
| AC-13 | Phase 4 | Phase 4 |
| AC-14 | Phase 3 | Phase 3 |
| AC-15 | Phase 4 | Phase 4 |
| AC-16 | Phase 4 | Phase 4 |
| AC-17 | Phase 3 | Phase 3 |
| AC-18 | Phase 3 | Phase 3 |
| AC-19 | Phase 2, Phase 5 (reinforced) | Phase 2 |
| AC-20 | Phase 2 | Phase 2 |
| AC-21 | Phase 1 | Phase 1 |
| AC-22 | Phase 2 (partial), Phase 6 | Phase 6 |
| AC-23 | Phase 5 | Phase 5 |
| AC-24 | Phase 1 (partial), Phase 3 (partial), Phase 4 (partial), Phase 6 | Phase 6 |
| AC-25 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 6 | Phase 6 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
