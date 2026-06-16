# Acceptance Suite: Apple Mail Reader MVP

## Artifact Metadata
- Feature Directory: `docs/apple-mail-reader-mvp/`
- Source Requirements: `docs/apple-mail-reader-mvp/requirements.md`
- Output File: `docs/apple-mail-reader-mvp/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/apple_mail_reader_mvp_acceptance_test.go`

## Source
- Requirements Document: `docs/apple-mail-reader-mvp/requirements.md`
- Codebase Analysis Summary: The client module already has Go acceptance tests under `client/tests/acceptance` and a normalized `localmail.Message` shape under `client/internal/localmail`. The Apple Mail Reader MVP suite uses those conventions and pins behavior at the reader/sync boundary: compatibility probing, permission and schema failures, message normalization, body/header extraction, mailbox filtering, dedupe, chunking, watermark safety, read-only access, observability, and privacy-safe diagnostics.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Apple Mail stores: fixture-backed harness representing macOS 14 Sonoma and macOS 15 Sequoia layouts, plus unsupported, locked, permission-denied, corrupt body, and malformed header fixtures.
- Message contract: `salesdeal/client/internal/localmail.Message` to ensure extracted Apple Mail messages normalize into the existing local sync shape.
- Sync/watermark contract: fake cloud item outcomes and cursor proposals until scaffolding wires the tests to the local watermark store and sync engine interfaces.
- External dependencies: no real Apple Mail database, Full Disk Access prompt, or cloud API call in the acceptance suite. Those are represented by controlled fixtures and fake outcomes.

## Testing Strategy Summary
The acceptance suite treats Apple Mail Reader MVP as a black-box source reader and sync participant. Tests assert observable outputs: compatibility reports, recoverable failures, emitted `localmail.Message` fields, raw threading header preservation, attachment omission, per-mailbox cursor filtering, deterministic chunking, stable scan bounds, mailbox exclusion, dedupe across mailbox appearances, bounded locked-database retry behavior, read-only access traces, data-integrity outcomes, run metadata counts, and sanitized diagnostics. Every test is pending by default through `APPLE_MAIL_READER_MVP_ACCEPTANCE`; code scaffolding should replace the placeholder harness with the real reader boundary without renaming AC-tagged tests.

---

## Test Cases

### Test: Supported Mail Compatibility
- **Maps to AC:** AC-1
- **Type:** Client Acceptance + Fixture Compatibility
- **Description:** Verifies macOS 14 Sonoma and macOS 15 Sequoia fixture layouts are reported as supported and eligible for scanning.
- **External Dependencies:** Fixture-backed Apple Mail store harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `ProbeCompatibility(ctx, store)`.
- **Meaningful Red Signal:** Unknown or supported fixture schemas are treated identically, or supported stores are not eligible for scan.

### Test: Unsupported Mail Layout Does Not Scan Or Advance Watermarks
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + Negative
- **Description:** Verifies an unknown Mail layout produces explicit `unsupported_store`, blocks scan, and leaves watermarks unchanged.
- **External Dependencies:** Unsupported schema fixture and watermark outcome.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** compatibility status and scan gate.
- **Meaningful Red Signal:** Reader best-effort parses an unknown schema or advances progress after unsupported status.

### Test: Full Disk Access Missing Fails Recoverably Without Watermark Advance
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Negative + Security Boundary
- **Description:** Verifies permission-denied probe/scan failures are source-level recoverable failures and do not advance Apple Mail cursors.
- **External Dependencies:** Permission-denied fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** recoverable source error classification.
- **Meaningful Red Signal:** Permission failure is fatal, ambiguous, or advances watermarks.

### Test: Required Normalized Identity
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Normalization
- **Description:** Verifies emitted messages include `source_system = apple_mail`, `source_account`, `source_mailbox`, and stable `source_message_id`.
- **External Dependencies:** Supported message fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Apple Mail row/source identity mapping.
- **Meaningful Red Signal:** Dedupe identity is derived from RFC `Message-ID` alone, mailbox-only data, or unstable client IDs.

### Test: Required Message Content And Metadata
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Normalization
- **Description:** Verifies required email fields, participant fields, timestamp, subject default, and at least one body representation.
- **External Dependencies:** Supported message fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** normalizer to `localmail.Message`.
- **Meaningful Red Signal:** Extracted messages are missing ingestion-required local sync fields.

### Test: Threading Header Preservation
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Header Extraction
- **Description:** Verifies valid `Message-ID`, `In-Reply-To`, and `References` headers are preserved in `raw_headers`.
- **External Dependencies:** Header fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** RFC threading header parser/filter.
- **Meaningful Red Signal:** Server-side grouping data is dropped or rewritten.

### Test: Missing Or Malformed Threading Headers Do Not Block Message
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + Negative
- **Description:** Verifies messages without usable threading headers still emit if identity and body are available, preserving Apple Mail thread IDs when present.
- **External Dependencies:** Missing/malformed header fixtures.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** optional threading normalization.
- **Meaningful Red Signal:** Optional header failure blocks ingestion.

### Test: Body Extraction Priority Uses Plaintext Before HTML
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + Body Extraction
- **Description:** Verifies plaintext populates `body_text` and HTML is retained in `body_html` when available and within limits.
- **External Dependencies:** Multipart fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** body representation selector.
- **Meaningful Red Signal:** HTML-derived text replaces available plaintext.

### Test: HTML Fallback Body Text
- **Maps to AC:** AC-9
- **Type:** Client Acceptance + Body Extraction
- **Description:** Verifies readable `body_text` is derived from HTML when plaintext is absent.
- **External Dependencies:** HTML-only fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** HTML-to-text fallback.
- **Meaningful Red Signal:** HTML-only messages emit without searchable/readable body text.

### Test: Attachments Out Of Scope Do Not Block Body Ingestion
- **Maps to AC:** AC-10
- **Type:** Client Acceptance + Negative
- **Description:** Verifies attachment binary content is not synced and attachment parse failures do not block message body ingestion.
- **External Dependencies:** Attachment and inline image fixtures.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** attachment omission/sanitized metadata path.
- **Meaningful Red Signal:** Binary payloads are uploaded or attachment failures drop otherwise valid messages.

### Test: Per Mailbox Watermark Filtering
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + Cursor Filtering
- **Description:** Verifies mailbox scans emit only messages after the compound cursor fields `mailbox_id`, `highest_rowid`, `last_source_timestamp`, and `tie_breaker_message_id`.
- **External Dependencies:** Cursor boundary fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Apple Mail cursor comparator.
- **Meaningful Red Signal:** Filtering collapses to an account timestamp and skips or duplicates same-timestamp messages.

### Test: First Run Lookback
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Boundary
- **Description:** Verifies first-run scans are limited to locally available messages within the selected lookback, with a maximum of 30 days.
- **External Dependencies:** Time-bounded fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** first-run boundary initialization.
- **Meaningful Red Signal:** Initial sync silently scans all history or accepts a lookback over 30 days.

### Test: Chunked Scanning
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Pagination
- **Description:** Verifies more than 100 eligible messages are returned in deterministic chunks no larger than 100.
- **External Dependencies:** Large mailbox fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** deterministic pager.
- **Meaningful Red Signal:** Reader loads or emits oversized batches that violate ingestion API limits.

### Test: Stable Scan Upper Bound
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Concurrency Boundary
- **Description:** Verifies a mailbox scan captures an upper bound at start and leaves newly arrived messages for the next run.
- **External Dependencies:** Mutation-during-scan fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** scan-start upper-bound capture.
- **Meaningful Red Signal:** A moving scan window causes nondeterministic chunks or cursor safety issues.

### Test: Direction Inference
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies sender identity/alias wins, mailbox role is fallback, and ambiguous messages default to inbound with sanitized diagnostics.
- **External Dependencies:** Account identity and mailbox role fixtures.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** direction inference policy.
- **Meaningful Red Signal:** Ambiguous direction blocks ingestion or outbound mail is misclassified when sender aliases are known.

### Test: Mailbox Filtering
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Filtering
- **Description:** Verifies enabled account scans include supported non-excluded mailboxes and skip Trash, Junk/Spam, and Drafts by default.
- **External Dependencies:** Mailbox role fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** default mailbox inclusion policy.
- **Meaningful Red Signal:** Deleted, junk, spam, or draft messages are synced by default.

### Test: Duplicate Mailbox Appearances
- **Maps to AC:** AC-17
- **Type:** Client Acceptance + Dedupe
- **Description:** Verifies the same underlying message appearing in multiple mailboxes emits once per `source_account + source_message_id` with a deterministic preferred mailbox.
- **External Dependencies:** Duplicate source identity fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** cross-mailbox dedupe selector.
- **Meaningful Red Signal:** Provider label/mailbox copies create duplicate cloud records.

### Test: Locked Or Busy Database Fails Recoverably Without Watermark Advance
- **Maps to AC:** AC-18
- **Type:** Client Acceptance + Failure
- **Description:** Verifies locked/busy SQLite access uses a short read-only timeout and bounded retry window, then fails recoverably without advancing watermarks.
- **External Dependencies:** Locked database fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** read-only busy timeout/retry policy.
- **Meaningful Red Signal:** Reader hangs, writes to Mail storage, or advances progress after failing to read.

### Test: Read Only Local Access
- **Maps to AC:** AC-19
- **Type:** Client Acceptance + Non-Functional
- **Description:** Verifies SQLite and message-file access are read-only and no Apple Mail write operations are attempted.
- **External Dependencies:** Access trace fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** observable open/read trace.
- **Meaningful Red Signal:** Reader opens Apple Mail storage in a writable mode.

### Test: Performance Bounds Use Chunked Pagination
- **Maps to AC:** AC-20
- **Type:** Client Acceptance + Non-Functional
- **Description:** Verifies large mailbox scans remain bounded by chunk size and do not load the entire mailbox before emitting results.
- **External Dependencies:** Large mailbox fixture and scan metrics.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** pagination metrics.
- **Meaningful Red Signal:** Memory behavior scales with full mailbox size rather than page size.

### Test: Data Integrity Does Not Advance Past Unsafe Chunk Item
- **Maps to AC:** AC-21
- **Type:** Client Acceptance + Data Integrity
- **Description:** Verifies request failures and unsafe item failures before the proposed cursor prevent Apple Mail cursor advancement.
- **External Dependencies:** Fake cloud outcomes and watermark result.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** chunk advancement safety classifier.
- **Meaningful Red Signal:** Partial cloud failures can skip unsynced messages.

### Test: Observability Metadata Counts
- **Maps to AC:** AC-22
- **Type:** Client Acceptance + Observability
- **Description:** Verifies run metadata includes scanned, emitted, skipped, unsupported, permission/schema error, and parse warning counts.
- **External Dependencies:** Mixed success/skip/failure fixture.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** scan metadata collector.
- **Meaningful Red Signal:** Operators cannot distinguish successful scans from partial or source-level failures.

### Test: Privacy Safe Diagnostics
- **Maps to AC:** AC-23
- **Type:** Client Acceptance + Security
- **Description:** Verifies errors and warnings exclude message body content, bearer tokens, pairing codes, and full raw headers.
- **External Dependencies:** Diagnostic fixture containing forbidden input strings.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** diagnostics sanitizer.
- **Meaningful Red Signal:** Logs/status surfaces leak local mail contents or credentials.

---

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Supported Mail compatibility | `TestAC1SupportedMailCompatibility` | behavior + fixture |
| AC-2 | Unsupported Mail layout | `TestAC2UnsupportedMailLayoutDoesNotScanOrAdvanceWatermarks` | negative |
| AC-3 | Full Disk Access missing | `TestAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance` | negative + source failure |
| AC-4 | Required normalized identity | `TestAC4RequiredNormalizedIdentity` | behavior |
| AC-5 | Required content and metadata | `TestAC5RequiredMessageContentAndMetadata` | behavior |
| AC-6 | Threading header preservation | `TestAC6ThreadingHeaderPreservation` | behavior |
| AC-7 | Missing/malformed threading headers | `TestAC7MissingOrMalformedThreadingHeadersDoNotBlockMessage` | negative |
| AC-8 | Body extraction priority | `TestAC8BodyExtractionPriorityUsesPlaintextBeforeHTML` | behavior |
| AC-9 | HTML fallback body text | `TestAC9HTMLFallbackBodyText` | behavior |
| AC-10 | Attachments out of scope | `TestAC10AttachmentsOutOfScopeDoNotBlockBodyIngestion` | negative |
| AC-11 | Per-mailbox watermark filtering | `TestAC11PerMailboxWatermarkFiltering` | cursor behavior |
| AC-12 | First-run lookback | `TestAC12FirstRunLookback` | boundary + negative |
| AC-13 | Chunked scanning | `TestAC13ChunkedScanning` | pagination |
| AC-14 | Stable scan upper bound | `TestAC14StableScanUpperBound` | concurrency boundary |
| AC-15 | Direction inference | `TestAC15DirectionInference` | behavior + parameterized |
| AC-16 | Mailbox filtering | `TestAC16MailboxFiltering` | filtering |
| AC-17 | Duplicate mailbox appearances | `TestAC17DuplicateMailboxAppearances` | dedupe |
| AC-18 | Locked or busy database | `TestAC18LockedOrBusyDatabaseFailsRecoverablyWithoutWatermarkAdvance` | failure + retry |
| AC-19 | Read-only local access | `TestAC19ReadOnlyLocalAccess` | non-functional |
| AC-20 | Performance bounds | `TestAC20PerformanceBoundsUseChunkedPagination` | non-functional |
| AC-21 | Data integrity | `TestAC21DataIntegrityDoesNotAdvancePastUnsafeChunkItem` | non-functional + failure |
| AC-22 | Observability | `TestAC22ObservabilityMetadataCounts` | observability |
| AC-23 | Privacy-safe diagnostics | `TestAC23PrivacySafeDiagnostics` | security |

## Coverage Notes
- ACs with parameterized tests: AC-1, AC-7, AC-15, AC-21.
- Cross-component ACs: AC-2, AC-3, AC-11, AC-13, AC-14, AC-17, AC-18, AC-21, AC-22, AC-23.
- Non-functional ACs: AC-19 read-only local access, AC-20 bounded memory/pagination, AC-21 data integrity, AC-22 observability, AC-23 privacy-safe diagnostics.
- Security-sensitive ACs: AC-3, AC-10, AC-19, AC-23.
- Gaps or risks: the exact fixture source/naming, deterministic preferred-mailbox rule, lightweight attachment metadata shape, alias storage location, and exact busy timeout/retry values remain deferred in the requirements. The acceptance tests pin observable intent while leaving those implementation details to the architecture stage.

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
