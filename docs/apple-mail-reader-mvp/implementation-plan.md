# Phase Plan: Apple Mail Reader MVP

## Phase ordering rationale
The plan starts at the reader boundary with compatibility, read-only access, and recoverable error semantics because every scan must first prove the local Apple Mail store is safe and supported. It then adds mailbox stream planning, cursors, upper bounds, and chunking before any rich message extraction so later phases can rely on deterministic bounded input. Message normalization is split into two vertical slices: first identity, participants, direction, and cross-mailbox dedupe; then body, headers, and attachment omission. Sync/watermark advancement comes after the reader can propose cursors and chunks, because cursor movement must be based on cloud outcomes rather than scan success. The final phase closes observability, privacy-safe diagnostics, and acceptance-harness integration across the completed feature.

## Phase 1: Compatibility And Read-Only Access Gate
- **Seam / boundary:** `client/internal/localmail` Apple Mail reader entrypoint and storage access/probe boundary.
- **Owns (interfaces/components):** Reader-facing types for compatibility reports, scan requests/results, access traces, recoverable Apple Mail source errors, layout support detection for fixture-backed macOS 14 Sonoma and macOS 15 Sequoia stores, unsupported-store scan gate, permission-denied classification, locked/busy read-only retry policy, and initial diagnostic sanitizer.
- **Phase-scoped tests (written in Stage 5):** Unit tests for supported/unsupported layout probes; permission-denied probe and scan failures; unsupported scan not calling extraction; locked/busy retry count and timeout bounds; read-only SQLite/message-file trace; sanitizer tests for body/header/token/pairing-code inputs.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (full), AC-3 (full), AC-18 (full), AC-19 (full), AC-23 (partial - sanitizer foundation, final scan surfaces close in Phase 6).
- **Context-fit note:** Working set is limited to requirements, AC-1 through AC-3 and AC-18/19/23 tests, current `localmail` scanner stub, and source/error types. It deliberately avoids mailbox pagination, MIME parsing, API upload, and durable watermark writes, so it fits comfortably in the early context band.
- **Leaves system green:** Yes - targeted `client/internal/localmail` tests and acceptance tests for AC-1, AC-2, AC-3, AC-18, and AC-19 can be enabled, while later acceptance tests remain pending/skipped.

## Phase 2: Mailbox Streams, Cursors, And Bounded Scan Planning
- **Seam / boundary:** Apple Mail scan planner over supported stores, mailbox inventory, per-mailbox stream cursors, and chunk emission.
- **Owns (interfaces/components):** Apple Mail cursor type with `mailbox_id`, `highest_rowid`, `last_source_timestamp`, and `tie_breaker_message_id`; cursor comparator; first-run lookback validation and initialization; default mailbox inclusion/exclusion policy; scan-start upper-bound capture; deterministic pagination capped at 100; peak-buffer metrics.
- **Phase-scoped tests (written in Stage 5):** Table tests for compound cursor filtering and same-timestamp tie breakers; lookback window boundary and >30-day rejection; mailbox role filtering; upper-bound mutation fixture; deterministic chunking for 205+ messages; large-mailbox peak-buffer assertions.
- **Acceptance criteria satisfied:** AC-11 (full), AC-12 (full), AC-13 (full), AC-14 (full), AC-16 (full), AC-20 (full), AC-22 (partial - scanned/skipped counts begin here).
- **Context-fit note:** Working set is the Phase 1 reader shell, cursor/pager code, and AC-11 through AC-14/16/20 tests. It does not require body extraction, header parsing, upload outcomes, or app shell code.
- **Leaves system green:** Yes - `go test ./client/internal/localmail ./client/tests/acceptance` with Phase 1 tests plus AC-11, AC-12, AC-13, AC-14, AC-16, and AC-20 enabled.

## Phase 3: Identity, Metadata, Direction, And Mailbox Dedupe
- **Seam / boundary:** Normalization from Apple Mail rows/message records to the existing `localmail.Message` ingestion shape, excluding body/header MIME details.
- **Owns (interfaces/components):** Stable `apple_mail` source identity, `client_message_id` composition, source account/mailbox/message/thread fields, participant and timestamp mapping, empty-subject defaulting, direction inference using account identities before mailbox role, ambiguous-direction sanitized diagnostics, and deterministic preferred-mailbox selection for duplicate mailbox appearances.
- **Phase-scoped tests (written in Stage 5):** Normalizer tests for required identity fields; participant/timestamp/subject defaults; outbound identity and alias cases; mailbox-role fallback cases; ambiguous inbound default diagnostics; duplicate source identity preferred-mailbox stability across runs.
- **Acceptance criteria satisfied:** AC-4 (full), AC-15 (full), AC-17 (full), AC-5 (partial - metadata complete, body requirement closes in Phase 4), AC-23 (partial - direction diagnostics sanitized).
- **Context-fit note:** Working set is focused on the message normalizer and scan-planner output from Phase 2. It avoids SQLite schema probing details, MIME/body parsing internals, cloud upload, and watermark transactions.
- **Leaves system green:** Yes - prior enabled tests plus AC-4, AC-15, and AC-17 pass; AC-5 remains partial until body extraction lands.

## Phase 4: Body, Threading Headers, And Attachment Omission
- **Seam / boundary:** Apple Mail body/header extraction and safe MIME normalization feeding `localmail.Message`.
- **Owns (interfaces/components):** Plaintext-first body selector, HTML retention within ingestion limits, HTML-to-readable-text fallback, valid RFC threading header preservation for `Message-ID`, `In-Reply-To`, and `References`, malformed/missing threading tolerance with Apple Mail thread ID fallback, attachment binary omission, sanitized attachment diagnostics, corrupt-body item skip behavior where cursor safety is preserved, and parse-warning counters.
- **Phase-scoped tests (written in Stage 5):** Plaintext plus HTML priority tests; HTML-only fallback tests; valid threading header whitelist tests; malformed header non-blocking tests; attachment parse failure does not drop body; corrupt body skip tests; body/header warning metadata tests.
- **Acceptance criteria satisfied:** AC-5 (full), AC-6 (full), AC-7 (full), AC-8 (full), AC-9 (full), AC-10 (full), AC-22 (partial - parse warning counts complete).
- **Context-fit note:** Working set is the normalizer, MIME/body helpers, and AC-5 through AC-10 plus warning-count tests. It does not need cloud result handling or durable watermark code.
- **Leaves system green:** Yes - `go test ./client/internal/localmail ./client/tests/acceptance` with AC-4 through AC-10 enabled and earlier tests still passing.

## Phase 5: Sync Chunk Outcomes And Watermark-Safe Advancement
- **Seam / boundary:** Sync-engine integration between Apple Mail scan chunks, existing ingestion API client results, and the local watermark store.
- **Owns (interfaces/components):** Apple Mail stream key mapping to `client/internal/watermark.SourceStream`, cursor envelope encode/decode, proposed cursor generation per chunk, upload-result to watermark item-result mapping, request failure handling, unsafe item failure handling, invalid/quarantine pass-through if needed by existing store policy, and no-advance behavior for source-level scan failures.
- **Phase-scoped tests (written in Stage 5):** `RunSyncChunk` tests for request failure and unsafe item result; successful created/duplicate advancement tests; cursor envelope validation; scan failure paths proving unsupported, permission, and locked/busy errors do not advance; API result mapping tests for `created`, `duplicate`, `invalid`, and `error`.
- **Acceptance criteria satisfied:** AC-21 (full), AC-2 (reinforced), AC-3 (reinforced), AC-11 (reinforced - durable cursor shape), AC-13 (reinforced - chunk upload boundary), AC-18 (reinforced).
- **Context-fit note:** Working set is narrow but cross-package: `localmail`, `sync`, `api`, and `watermark` contracts. Reader extraction is already complete, so this phase only reasons about chunk outcomes and cursor movement.
- **Leaves system green:** Yes - targeted `client/internal/localmail`, `client/internal/sync`, and `client/internal/watermark` tests pass with AC-21 enabled and all prior acceptance tests passing.

## Phase 6: Observability, Privacy, And Acceptance Harness Integration
- **Seam / boundary:** Final acceptance harness wiring plus scan-run metadata and diagnostics surfaces.
- **Owns (interfaces/components):** Concrete `newAppleMailReaderHarness` wiring for fixture-backed acceptance tests, scan metadata aggregation for scanned/emitted/skipped/unsupported/permission/schema/body/header counts, sanitized source-level and item-level diagnostics, final privacy checks across compatibility, scan, attachment, direction, and sync failure surfaces, and documentation of deferred production fixture/source assumptions.
- **Phase-scoped tests (written in Stage 5):** Acceptance-harness integration tests for all AC-tagged cases; metadata aggregation tests for mixed success/skip/failure fixtures; privacy-surface tests with body, bearer token, pairing code, and full raw header forbidden strings; full client test run.
- **Acceptance criteria satisfied:** AC-22 (full), AC-23 (full), plus final end-to-end confirmation for AC-1 through AC-21 through the acceptance harness.
- **Context-fit note:** Working set is the completed reader/sync code and the acceptance file. This phase should avoid adding new extraction behavior; it is an integration, metadata, and redaction closure pass, keeping context manageable.
- **Leaves system green:** Yes - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/...` passes with all Apple Mail Reader MVP acceptance tests enabled.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1, Phase 5 (reinforced) | Phase 1 |
| AC-3 | Phase 1, Phase 5 (reinforced) | Phase 1 |
| AC-4 | Phase 3 | Phase 3 |
| AC-5 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-6 | Phase 4 | Phase 4 |
| AC-7 | Phase 4 | Phase 4 |
| AC-8 | Phase 4 | Phase 4 |
| AC-9 | Phase 4 | Phase 4 |
| AC-10 | Phase 4 | Phase 4 |
| AC-11 | Phase 2, Phase 5 (reinforced) | Phase 2 |
| AC-12 | Phase 2 | Phase 2 |
| AC-13 | Phase 2, Phase 5 (reinforced) | Phase 2 |
| AC-14 | Phase 2 | Phase 2 |
| AC-15 | Phase 3 | Phase 3 |
| AC-16 | Phase 2 | Phase 2 |
| AC-17 | Phase 3 | Phase 3 |
| AC-18 | Phase 1, Phase 5 (reinforced) | Phase 1 |
| AC-19 | Phase 1 | Phase 1 |
| AC-20 | Phase 2 | Phase 2 |
| AC-21 | Phase 5 | Phase 5 |
| AC-22 | Phase 2 (partial), Phase 4 (partial), Phase 6 | Phase 6 |
| AC-23 | Phase 1 (partial), Phase 3 (partial), Phase 6 | Phase 6 |

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
