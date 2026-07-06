# Phase Plan: Real Apple Mail Adapter

## Phase ordering rationale
The plan starts at the production adapter boundary with root selection, store discovery, read-only probe behavior, and runtime schema detection because every later scan depends on proving the Mail root is safe, supported, and selected by capability rather than folder name. It then builds the thinnest end-to-end extraction path from a supported fixture into the existing `localmail.AppleMailStore` contract before adding richer message-file parsing and privacy hardening. Pagination and per-chunk cursor proposals come after records can be emitted because cursor safety must be based on the actual ordered records handed to sync. Watermark-safe cloud outcomes are mostly already present in `client/internal/sync`, so that phase is deliberately small and closes only the real-adapter chunk integration and acceptance harness mapping. The final phase is an integration and hardening pass over file immutability, diagnostics, bounded memory, and full acceptance enablement.

This order keeps the existing `localmail.AppleMailReader` as the normalization/dedupe authority and treats the real adapter as a separate read-only store producer. Each phase owns a narrow seam: discovery/probe, schema-backed metadata extraction, message-file/body extraction, chunk cursor planning, sync outcome integration, then observability and acceptance wiring.

## Phase 1: Discovery, Root Selection, And Schema Probe
- **Seam / boundary:** Production Apple Mail store adapter entrypoint and read-only Mail-root probe boundary.
- **Owns (interfaces/components):** Adapter-facing `Probe`, `Scan`, and `DiscoverAndScan` request/result types; default `~/Library/Mail` root resolution; explicit root override precedence; version-folder discovery as hints only; read-only SQLite open options; recoverable classification for permission denied, locked/busy, and unsupported layouts; schema detector registry for macOS 14 Sonoma and macOS 15 Sequoia capability checks; coarse sanitized probe diagnostics; acceptance harness replacement for probe-only scenarios.
- **Phase-scoped tests (written in Stage 5):** Unit tests for default-vs-override root selection; runtime schema capability selection with misleading `V9`/`V10` folders; missing table/column unsupported reports; permission and locked/busy classification; SQLite URI/open-mode construction proving read-only intent; diagnostic sanitizer tests for probe errors and local paths.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (partial - scan failure path completes in Phase 2), AC-3 (full), AC-4 (partial - SQLite read-only trace only), AC-15 (partial - systemic scan no-advance reinforced in Phase 5), AC-17 (full), AC-21 (partial - probe diagnostics only), AC-23 (partial - probe immutability only).
- **Context-fit note:** Working set is limited to the requirements, AC-1/AC-3/AC-17 probe tests, the pending acceptance harness shape, `localmail.AppleMailStore` status constants, and SQLite open/probe code. It avoids message extraction, MIME parsing, chunking, and cloud sync, so it fits comfortably in the early context band.
- **Leaves system green:** Yes - targeted adapter probe tests and acceptance tests for AC-1, AC-3, and AC-17 can be enabled with later scan/body/sync tests still pending or skipped.

## Phase 2: Schema-Backed Store Extraction
- **Seam / boundary:** Schema extractor implementations that populate `localmail.AppleMailStore`, `AppleMailMailbox`, and metadata-only `AppleMailRecord` values from supported Mail SQLite layouts.
- **Owns (interfaces/components):** Sonoma and Sequoia extractor interfaces; fixture SQLite schema builders for synthetic acceptance roots; account/mailbox/message query planning; stable source account selection with opaque metadata-key fallback; Apple Mail local message ID selection separate from RFC `Message-ID`; source thread ID, subject, participants, occurred-at, mailbox ID, and row ID mapping; default mailbox role inventory and exclusion policy; scan-level recoverable unsupported/permission/locked results with no watermark advancement flags.
- **Phase-scoped tests (written in Stage 5):** Extractor tests over synthetic Sonoma and Sequoia SQLite fixtures; source account fallback stability tests; local ID vs RFC Message-ID tests; participant/timestamp/subject mapping tests; every-mailbox-appearance preservation before reader dedupe; default mailbox-scope filtering; unsupported scan returns no records; systemic failures do not advance.
- **Acceptance criteria satisfied:** AC-2 (full), AC-5 (partial - metadata records produced, body parsing completes in Phase 3), AC-6 (partial - identity metadata excluding body/header details), AC-7 (full), AC-8 (partial - local ID selection full, raw header preservation completes in Phase 3), AC-12 (full), AC-13 (full), AC-15 (partial - adapter result no-advance, durable sync reinforced in Phase 5), AC-21 (partial - extraction diagnostics), AC-23 (partial - metadata scan immutability).
- **Context-fit note:** Required reading is the Phase 1 adapter shell, acceptance AC-2/AC-5 through AC-8/AC-12/AC-13/AC-15 cases, `localmail.AppleMailStore` types, and fixture schema helpers. It does not require body parsing internals, chunk cursor design, or cloud-sync code, keeping the phase bounded.
- **Leaves system green:** Yes - prior probe tests plus metadata extraction tests pass; AC-2, AC-7, AC-12, and AC-13 can be switched on while body-dependent ACs remain partial.

## Phase 3: Message File And Body Extraction
- **Seam / boundary:** Read-only `.emlx`/message-file parser that enriches extracted metadata records before `localmail.AppleMailReader` normalization.
- **Owns (interfaces/components):** Message-file locator and read-only opener; local-only body availability checks; plaintext-first body selection; HTML retention within existing limits; HTML-to-text fallback when plaintext is missing; validated threading header preservation for `Message-ID`, `In-Reply-To`, and `References`; malformed threading tolerance; deterministic item-level skip handling for missing, corrupt, or cloud-only local bodies; sanitized parse warnings; access trace fields for message-file read-only access and no automation/network/write operations.
- **Phase-scoped tests (written in Stage 5):** `.emlx` fixture parser tests for plaintext+HTML, HTML-only, missing body, corrupt body, missing file, valid threading headers, malformed headers, and body/header size limits; access-trace tests proving no Apple Mail automation, network fetch, or write operation is invoked; adapter-through-reader tests for normalized body fallback.
- **Acceptance criteria satisfied:** AC-4 (full), AC-5 (full), AC-6 (full), AC-8 (full), AC-9 (full), AC-10 (full), AC-11 (full), AC-14 (full), AC-16 (full), AC-21 (partial - parse diagnostics), AC-23 (partial - message-file immutability).
- **Context-fit note:** Working set is the Phase 2 extractor output, message-file fixtures, parser helpers, and AC-4 through AC-11/AC-14/AC-16 tests. It deliberately avoids pagination internals and durable watermark behavior, so the implementation can stay in the parser/adapter surface.
- **Leaves system green:** Yes - prior enabled tests plus body/header/read-only acceptance cases pass through the adapter and existing `AppleMailReader`.

## Phase 4: Streaming Pagination And Per-Chunk Cursor Proposals
- **Seam / boundary:** Adapter scan planner that emits bounded record chunks and cursor proposals per chunk before reader/cloud upload.
- **Owns (interfaces/components):** Ordered per-mailbox record iterator; batch-size normalization with hard cap of 100; chunk-level record buffers; `ChunkCursorProposals` based on the last record in each emitted chunk; cursor advancement past deterministic item-level failures; peak-buffer metrics; `LoadedFullMailboxBeforeEmit` tracking; large-mailbox fixture scanning without loading all records before the first chunk.
- **Phase-scoped tests (written in Stage 5):** Iterator tests for deterministic ordering across row ID, timestamp, mailbox, and source message ID; 205-record and 1000-record chunking tests; per-chunk cursor proposal tests; missing/corrupt message cursor advancement tests; bounded peak-buffer tests; regression tests that the adapter does not sort or retain the full mailbox before emitting chunks.
- **Acceptance criteria satisfied:** AC-14 (reinforced), AC-18 (full), AC-22 (full), AC-21 (partial - pagination diagnostics), AC-23 (partial - large scan immutability).
- **Context-fit note:** This phase reads the completed adapter extraction/parser seams plus AC-14/AC-18/AC-22 tests. It should not reopen schema detector or MIME parsing decisions except through interfaces, keeping the working set smaller than a full adapter pass.
- **Leaves system green:** Yes - all probe, extraction, and parser tests remain green; AC-18 and AC-22 can be enabled with bounded-memory assertions.

## Phase 5: Sync Chunk Integration And Watermark Safety
- **Seam / boundary:** Integration between real-adapter chunks, `localmail.AppleMailReader` messages, cloud outcomes, and `client/internal/sync.RunAppleMailSyncChunk`.
- **Owns (interfaces/components):** Adapter-to-reader chunk conversion helpers; mapping each emitted record chunk to normalized messages and that chunk's proposed cursor; acceptance harness `RunSyncChunk` wiring to production sync behavior; source account/mailbox stream propagation; quarantine-safe outcome pass-through if needed; request failure and unsafe item result no-advance behavior; systemic source failure no-advance confirmation.
- **Phase-scoped tests (written in Stage 5):** Component tests for chunk-to-reader message conversion preserving cursor proposals; sync tests for `created`, `duplicate`, and `quarantined_safe` advancement; request failure and unsafe item no-advance tests; source failure no-advance tests for unsupported, permission denied, and locked/busy scans; acceptance bodies for AC-19 and AC-20.
- **Acceptance criteria satisfied:** AC-15 (full), AC-19 (full), AC-20 (full), AC-18 (reinforced - durable use of per-chunk proposal), AC-21 (partial - sync diagnostics).
- **Context-fit note:** Core watermark behavior already exists in `client/internal/sync` and `client/internal/watermark`, so the phase reads that narrow contract plus the Phase 4 chunk result shape and AC-19/AC-20 tests. It avoids schema and body parser code except via completed adapter outputs.
- **Leaves system green:** Yes - targeted adapter, `localmail`, `sync`, and `watermark` tests pass with AC-19 and AC-20 enabled and prior acceptance tests still green.

## Phase 6: Privacy, Immutability, And Full Acceptance Wiring
- **Seam / boundary:** Final production acceptance harness, scan metadata, diagnostics, and source-file immutability verification across the completed adapter.
- **Owns (interfaces/components):** Final `newRealAppleMailAdapterHarness` wiring to production adapter APIs; scan metadata aggregation for scanned/emitted/skipped counts; unified sanitizer across discovery, schema, parser, pagination, and sync diagnostics; source file hash/mtime preservation checks for SQLite databases, sidecars, and message files; access trace completeness; docs/run-log notes for fixture schema assumptions and supported layouts; full gated acceptance command.
- **Phase-scoped tests (written in Stage 5):** Full `REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1` acceptance run; diagnostics leak tests containing local paths, body text, raw headers, bearer tokens, and pairing codes; probe+scan file immutability tests; mixed success/skip/failure metadata tests; cross-package `go test ./client/...` run.
- **Acceptance criteria satisfied:** AC-21 (full), AC-23 (full), plus final end-to-end confirmation for AC-1 through AC-20 and AC-22.
- **Context-fit note:** This is an integration closure phase over completed seams. It reads the acceptance file, adapter result types, sanitizer, access trace, and fixture builders, but should not introduce new schema or parser behavior beyond fixes exposed by the full suite.
- **Leaves system green:** Yes - full `REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/...` passes with all Real Apple Mail Adapter acceptance tests enabled.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|-----------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1 (partial), Phase 2 | Phase 2 |
| AC-3 | Phase 1 | Phase 1 |
| AC-4 | Phase 1 (partial), Phase 3 | Phase 3 |
| AC-5 | Phase 2 (partial), Phase 3 | Phase 3 |
| AC-6 | Phase 2 (partial), Phase 3 | Phase 3 |
| AC-7 | Phase 2 | Phase 2 |
| AC-8 | Phase 2 (partial), Phase 3 | Phase 3 |
| AC-9 | Phase 3 | Phase 3 |
| AC-10 | Phase 3 | Phase 3 |
| AC-11 | Phase 3 | Phase 3 |
| AC-12 | Phase 2 | Phase 2 |
| AC-13 | Phase 2 | Phase 2 |
| AC-14 | Phase 3, Phase 4 (reinforced) | Phase 3 |
| AC-15 | Phase 1 (partial), Phase 2 (partial), Phase 5 | Phase 5 |
| AC-16 | Phase 3 | Phase 3 |
| AC-17 | Phase 1 | Phase 1 |
| AC-18 | Phase 4, Phase 5 (reinforced) | Phase 4 |
| AC-19 | Phase 5 | Phase 5 |
| AC-20 | Phase 5 | Phase 5 |
| AC-21 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 5 (partial), Phase 6 | Phase 6 |
| AC-22 | Phase 4 | Phase 4 |
| AC-23 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 6 | Phase 6 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
