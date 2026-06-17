# Acceptance Suite: iMessage Reader MVP

## Artifact Metadata
- Feature Directory: `docs/imessage-reader-mvp/`
- Source Requirements: `docs/imessage-reader-mvp/requirements.md`
- Output File: `docs/imessage-reader-mvp/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/imessage_reader_mvp_acceptance_test.go`

## Source
- Requirements Document: `docs/imessage-reader-mvp/requirements.md`
- Codebase Analysis Summary: The client module already keeps feature acceptance tests under `client/tests/acceptance` using Go's standard `testing` package. Apple Mail reader tests pin the reader/sync boundary with fixture-backed stores, compatibility probes, normalized local messages, chunks, watermarks, and diagnostics. The iMessage Reader MVP suite follows that shape but keeps iMessage-specific payload fields explicit until scaffolding introduces concrete reader interfaces and the ingestion payload extension for attachment metadata.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Messages stores: fixture-backed `chat.db` harness representing supported macOS Messages layouts, unsupported schemas, permission-denied access, mixed valid/invalid rows, group chats, direct chats, attachments, edits, and large scans.
- Message contract: black-box emitted `imessage` communications with observable source fields, participant handles, body text, and lightweight attachment metadata.
- Sync/watermark contract: fake cloud item outcomes and cursor proposals until scaffolding wires the suite to the local watermark store and sync engine interfaces.
- External dependencies: no real Messages database, Full Disk Access prompt, attachment file reads, or cloud API call in the acceptance suite. Those are represented by controlled fixtures and fake outcomes.

## Testing Strategy Summary
The acceptance suite treats iMessage Reader MVP as a black-box local source reader and sync participant. Tests assert observable outcomes: compatibility reports, recoverable source failures, GUID-only identity, edit revision identity, timestamp/direction normalization, text and attachment-only emissions, skipped unsafe rows, participant handling for group and one-on-one chats, global compound cursor filtering, first-run lookback, read-only SQLite access, bounded chunking, safe watermark advancement, privacy-safe diagnostics, and run metadata counts. Every test is pending by default through `IMESSAGE_READER_MVP_ACCEPTANCE`; code scaffolding should replace the placeholder harness with the real reader boundary without renaming AC-tagged tests.

---

## Test Cases

### Test: Compatible Messages Database
- **Maps to AC:** AC-1
- **Type:** Client Acceptance + Fixture Compatibility
- **Description:** Verifies supported Messages fixture layouts report supported and eligible for scanning.
- **Minimal Stub(s):** `ProbeCompatibility(ctx, store)`.
- **Meaningful Red Signal:** Supported schemas are rejected or treated as unknown.

### Test: Unsupported Schema Does Not Scan Or Advance Watermark
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + Negative
- **Description:** Verifies missing required tables, joins, or columns produce explicit `unsupported_schema`, block scanning, and leave the iMessage watermark unchanged.
- **Minimal Stub(s):** compatibility status, scan gate, watermark result.
- **Meaningful Red Signal:** Unknown schemas are best-effort parsed or progress advances after unsupported status.

### Test: Full Disk Access Missing Fails Recoverably Without Watermark Advance
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Negative + Security Boundary
- **Description:** Verifies permission-denied probe/scan failures are recoverable source-level failures and do not advance the cursor.
- **Minimal Stub(s):** permission error classification.
- **Meaningful Red Signal:** Permission failures are fatal, ambiguous, or advance progress.

### Test: Required Dedupe Identity Uses GUID
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Normalization
- **Description:** Verifies emitted communications use `message.guid` as `source_message_id` and never use `ROWID`.
- **Minimal Stub(s):** iMessage row identity mapping.
- **Meaningful Red Signal:** GUID identity is missing or falls back to row identity.

### Test: Missing GUID Is Skipped And Never Uses ROWID
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Negative
- **Description:** Verifies rows without usable GUIDs are skipped/quarantined and counted without assigning a ROWID identity.
- **Minimal Stub(s):** row safety classifier.
- **Meaningful Red Signal:** Missing-GUID rows are emitted or diagnostics imply ROWID dedupe.

### Test: Edited Message Revision Gets Deterministic Identity
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Revision Behavior
- **Description:** Verifies a previously synced GUID with a reliable edit marker emits an immutable revision identity `<guid>#edit:<marker>`.
- **Minimal Stub(s):** edit marker support and identity builder.
- **Meaningful Red Signal:** Edits overwrite the original message or emit unstable revision IDs.

### Test: Changed Text Without Edit Marker Does Not Invent Revision
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + Negative
- **Description:** Verifies changed text for a previously synced GUID without a reliable edit marker does not emit a new revision.
- **Minimal Stub(s):** edit safety classifier.
- **Meaningful Red Signal:** Reader invents revisions from text differences alone.

### Test: Required Timestamp Is UTC And RFC3339
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + Normalization
- **Description:** Verifies valid Messages source dates emit UTC RFC3339 `source_occurred_at`.
- **Minimal Stub(s):** Messages timestamp converter.
- **Meaningful Red Signal:** Emitted timestamps are local, missing, non-RFC3339, or server-time derived.

### Test: Invalid Timestamp Is Skipped
- **Maps to AC:** AC-9
- **Type:** Client Acceptance + Negative + Parameterized
- **Description:** Verifies missing, zero, and unparseable Messages source dates are skipped/quarantined.
- **Minimal Stub(s):** timestamp validator.
- **Meaningful Red Signal:** Invalid source dates emit with fallback time.

### Test: Direction Inference From IsFromMe
- **Maps to AC:** AC-10
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies `is_from_me=true` maps to `outbound` and `false` maps to `inbound`.
- **Minimal Stub(s):** direction mapper.
- **Meaningful Red Signal:** Direction is inverted, blank, or inferred from weaker signals.

### Test: Missing Direction Is Skipped
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + Negative
- **Description:** Verifies missing/unreadable `is_from_me` rows are skipped/quarantined.
- **Minimal Stub(s):** required direction validator.
- **Meaningful Red Signal:** Reader guesses direction.

### Test: Text Message Normalization
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Normalization
- **Description:** Verifies eligible text messages include `source_system`, `source_kind`, stable account, chat id, participants, direction, timestamp, and body text.
- **Minimal Stub(s):** iMessage normalizer.
- **Meaningful Red Signal:** Required ingestion fields are missing or source account is unstable.

### Test: Attachment-Only Messages Emit Metadata-Only Communication
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Attachment Behavior
- **Description:** Verifies rows with no text but usable attachment metadata emit a communication with empty body text and attachment metadata.
- **Minimal Stub(s):** attachment-only emission path.
- **Meaningful Red Signal:** Attachment-only messages are dropped despite safe identity/conversation metadata.

### Test: Empty Non-Communication Rows Are Skipped With Sanitized Observability
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Negative + Observability
- **Description:** Verifies rows with no text, no attachment metadata, and no edit marker are skipped and diagnostics stay sanitized.
- **Minimal Stub(s):** empty-row classifier and sanitizer.
- **Meaningful Red Signal:** Empty rows emit or logs leak message content.

### Test: Attachment Metadata Limits
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Attachment Metadata
- **Description:** Verifies emitted attachment metadata is limited to attachment identity, filename basename, MIME/UTI, byte size, and transfer state.
- **Minimal Stub(s):** attachment metadata projection.
- **Meaningful Red Signal:** Attachment payload includes heavyweight or unsafe fields.

### Test: Attachment Payload Excludes Binary Content And Local Paths
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Security Boundary
- **Description:** Verifies no binary content or local filesystem paths are emitted.
- **Minimal Stub(s):** attachment payload sanitizer.
- **Meaningful Red Signal:** Local file paths or attachment bytes leave the source reader.

### Test: Group Chat Includes Source Chat ID And Complete Participant Set
- **Maps to AC:** AC-17
- **Type:** Client Acceptance + Conversation Normalization
- **Description:** Verifies group chats emit `source_chat_id` and the complete participant handle set available from chat joins.
- **Minimal Stub(s):** group chat join reader.
- **Meaningful Red Signal:** Group participants are incomplete or chat id is missing.

### Test: One-On-One Chat Includes Same Normalized Fields
- **Maps to AC:** AC-18
- **Type:** Client Acceptance + Conversation Normalization
- **Description:** Verifies direct chats emit the same normalized fields as group chats.
- **Minimal Stub(s):** direct chat join reader.
- **Meaningful Red Signal:** Direct chat rows use a weaker schema or omit participants.

### Test: Global Watermark Filtering Uses Compound Cursor
- **Maps to AC:** AC-19
- **Type:** Client Acceptance + Cursor Behavior
- **Description:** Verifies scans emit only rows after the global cursor using highest `message.ROWID`, last source timestamp, and tie-breaker GUID/revision identity.
- **Minimal Stub(s):** iMessage cursor comparator.
- **Meaningful Red Signal:** Filtering collapses to a single timestamp or duplicates/skips same-timestamp rows.

### Test: First Run Lookback Caps At Thirty Days
- **Maps to AC:** AC-20
- **Type:** Client Acceptance + Boundary
- **Description:** Verifies first-run scans include only locally available eligible messages inside the selected lookback and reject lookbacks over 30 days.
- **Minimal Stub(s):** first-run boundary initialization.
- **Meaningful Red Signal:** Initial sync scans all history or accepts over-30-day lookback.

### Test: Read-Only Messages Database Access
- **Maps to AC:** AC-21
- **Type:** Client Acceptance + Non-Functional
- **Description:** Verifies SQLite opens are read-only and no Messages write operations are attempted.
- **Minimal Stub(s):** observable access trace.
- **Meaningful Red Signal:** Reader opens `chat.db` in writable mode.

### Test: Bounded Scanning Uses Deterministic Chunks
- **Maps to AC:** AC-22
- **Type:** Client Acceptance + Non-Functional + Pagination
- **Description:** Verifies large scans return deterministic chunks capped at 100 and do not buffer the full database before emitting.
- **Minimal Stub(s):** deterministic pager and scan metrics.
- **Meaningful Red Signal:** Batch size exceeds ingestion limit or memory scales with full local history.

### Test: Watermark Does Not Advance Past Unsafe Chunk Item
- **Maps to AC:** AC-23
- **Type:** Client Acceptance + Data Integrity
- **Description:** Verifies request failures and unsafe item outcomes before the proposed cursor preserve the previous iMessage cursor.
- **Minimal Stub(s):** chunk advancement safety classifier.
- **Meaningful Red Signal:** Partial cloud failures skip unsynced iMessages.

### Test: Privacy Safe Diagnostics
- **Maps to AC:** AC-24
- **Type:** Client Acceptance + Security
- **Description:** Verifies diagnostics exclude message text, attachment paths, bearer tokens, pairing codes, and unrelated database content.
- **Minimal Stub(s):** diagnostics sanitizer.
- **Meaningful Red Signal:** Status/log surfaces leak local message contents or credentials.

### Test: Observability Metadata Counts
- **Maps to AC:** AC-25
- **Type:** Client Acceptance + Observability
- **Description:** Verifies run metadata counts scanned, emitted, skipped empty, missing GUID, invalid timestamp, invalid direction, attachment-only, edit revisions, unsupported schema, and permission errors.
- **Minimal Stub(s):** scan metadata collector.
- **Meaningful Red Signal:** Operators cannot distinguish clean runs, partial skips, and source failures.

---

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Compatible Messages database | `TestIMessageAC1CompatibleMessagesDatabase` | behavior + fixture |
| AC-2 | Unsupported schema | `TestIMessageAC2UnsupportedSchemaDoesNotScanOrAdvanceWatermark` | negative |
| AC-3 | Full Disk Access missing | `TestIMessageAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance` | negative + source failure |
| AC-4 | Required dedupe identity | `TestIMessageAC4RequiredDedupeIdentityUsesGUID` | behavior |
| AC-5 | Missing GUID | `TestIMessageAC5MissingGUIDIsSkippedAndNeverUsesROWID` | negative |
| AC-6 | Edited message revisions | `TestIMessageAC6EditedMessageRevisionGetsDeterministicIdentity` | revision behavior |
| AC-7 | No invented edit revisions | `TestIMessageAC7ChangedTextWithoutEditMarkerDoesNotInventRevision` | negative |
| AC-8 | Required timestamp | `TestIMessageAC8RequiredTimestampIsUTCAndRFC3339` | behavior |
| AC-9 | Invalid timestamp | `TestIMessageAC9InvalidTimestampIsSkipped` | negative + parameterized |
| AC-10 | Direction inference | `TestIMessageAC10DirectionInferenceFromIsFromMe` | behavior + parameterized |
| AC-11 | Missing direction | `TestIMessageAC11MissingDirectionIsSkipped` | negative |
| AC-12 | Text message normalization | `TestIMessageAC12TextMessageNormalization` | behavior |
| AC-13 | Attachment-only messages | `TestIMessageAC13AttachmentOnlyMessagesEmitMetadataOnlyCommunication` | behavior |
| AC-14 | Empty non-communication rows | `TestIMessageAC14EmptyNonCommunicationRowsAreSkippedWithSanitizedObservability` | negative + observability |
| AC-15 | Attachment metadata limits | `TestIMessageAC15AttachmentMetadataLimits` | behavior + security |
| AC-16 | No attachment content or paths | `TestIMessageAC16AttachmentPayloadExcludesBinaryContentAndLocalPaths` | security |
| AC-17 | Group chat support | `TestIMessageAC17GroupChatIncludesSourceChatIDAndCompleteParticipantSet` | behavior |
| AC-18 | One-on-one chat support | `TestIMessageAC18OneOnOneChatIncludesSameNormalizedFields` | behavior |
| AC-19 | Global watermark filtering | `TestIMessageAC19GlobalWatermarkFilteringUsesCompoundCursor` | cursor behavior |
| AC-20 | First-run lookback | `TestIMessageAC20FirstRunLookbackCapsAtThirtyDays` | boundary + negative |
| AC-21 | Read-only access | `TestIMessageAC21ReadOnlyMessagesDatabaseAccess` | non-functional |
| AC-22 | Bounded scanning | `TestIMessageAC22BoundedScanningUsesDeterministicChunks` | non-functional + pagination |
| AC-23 | Watermark safety | `TestIMessageAC23WatermarkDoesNotAdvancePastUnsafeChunkItem` | non-functional + failure |
| AC-24 | Privacy-safe diagnostics | `TestIMessageAC24PrivacySafeDiagnostics` | security + observability |
| AC-25 | Observability | `TestIMessageAC25ObservabilityMetadataCounts` | observability |

## Coverage Notes
- ACs with property-based or parameterized tests: AC-9 invalid timestamp variants, AC-10 direction mapping variants, AC-23 unsafe cloud outcome variants.
- Cross-component ACs that will depend on multiple phases: AC-19 cursor filtering, AC-20 first-run lookback, AC-22 chunking and bounded memory, AC-23 watermark safety, AC-25 observability.
- Gaps or risks: exact supported `chat.db` fixture names, reliable edit marker fields, attachment metadata JSON shape, and deterministic `source_account` fallback format are still deferred in the requirements and should be made concrete during scaffolding without changing AC-tagged test names.

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
