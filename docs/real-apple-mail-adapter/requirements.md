# Feature: Real Apple Mail Adapter

## Summary
Add a read-only production Apple Mail store adapter that discovers supported local Mail layouts, reads SQLite metadata and local message files, and populates the existing `localmail.AppleMailStore` / `localmail.AppleMailRecord` boundary for syncing.

## Users
- macOS Mail local database: source of locally available Apple Mail account, mailbox, message metadata, and message-file references.
- Wails sync app: runs local access checks, probes compatibility, scans supported mailboxes, and reports source status.
- Existing Apple Mail reader: normalizes adapter-populated `AppleMailStore` records into `localmail.Message`.
- Local watermark store: persists per-account/per-mailbox Apple Mail cursor progress.
- Ingestion API: receives normalized `apple_mail` messages through the existing cloud sync path.

## Requirements
- Discover Apple Mail stores under `~/Library/Mail` by default.
- Accept an explicit Mail root override for fixture tests and manual controlled scans.
- Use Mail version folders only as discovery hints; determine support through runtime schema capability checks.
- Structure layout support behind explicit schema detector/extractor implementations so future schemas can be added safely.
- Support only known macOS 14 Sonoma and macOS 15 Sequoia compatible schema patterns in this phase.
- Open Apple Mail SQLite databases with read-only connection semantics.
- Read local message files read-only and never trigger Apple Mail automation, remote fetch, or mailbox mutation.
- Populate `localmail.AppleMailStore`, `AppleMailMailbox`, and `AppleMailRecord` for the existing `AppleMailReader`.
- Preserve source account, mailbox identity, source-local message ID, source thread ID when available, threading headers, subject, participants, occurred-at timestamp, and message body content.
- Prefer plaintext body content; retain HTML when available within limits; derive plaintext from HTML only when plaintext is missing.
- Preserve every mailbox appearance as an `AppleMailRecord`; deterministic dedupe remains in `AppleMailReader`.
- Scan all supported non-excluded mailboxes by default, excluding trash, junk/spam, and drafts by role.
- Treat unsupported layouts, permission denial, and locked/busy databases as recoverable source failures.
- Treat deterministic message-local file/body failures as item-level skips with sanitized diagnostics.
- Produce bounded chunks of at most 100 messages and provide cursor proposals per emitted chunk.
- Advance durable watermarks only after safe cloud outcomes.
- Keep diagnostics privacy-safe: no local paths, body text, raw headers, bearer tokens, or pairing codes.
- Add fixture tests using synthetic or copied Mail SQLite layouts and local message files.

## Acceptance Criteria

### AC-1: Supported Layout Discovery
- Given a Mail root containing a known macOS 14 or macOS 15 compatible schema
- When the production adapter probes the root
- Then it reports the store as supported and eligible for scan

### AC-2: Unsupported Layout Recovery
- Given a Mail root with missing required tables or columns
- When the production adapter probes or scans it
- Then it returns a recoverable `unsupported_store` failure and does not emit messages or advance progress

### AC-3: Runtime Schema Selection
- Given Mail version folders are present under the discovered Mail root
- When the adapter selects an extractor
- Then it chooses support based on required table and column capabilities, not folder names alone

### AC-4: Read-Only Source Access
- Given a supported Mail fixture with SQLite databases and `.emlx` files
- When a scan runs
- Then SQLite and message files are opened read-only and source file hashes or modification times remain unchanged

### AC-5: Real Adapter Fixture Scan
- Given a synthetic Mail SQLite layout and local message files
- When the adapter builds an `AppleMailStore` and `AppleMailReader.Scan` runs
- Then bounded normalized Apple Mail messages are emitted from the fixture

### AC-6: Message Identity Preservation
- Given a readable Apple Mail message
- When it is converted to `AppleMailRecord`
- Then source account, mailbox ID, Apple Mail source message ID, subject, occurred-at timestamp, and participants are populated

### AC-7: Stable Source Account Fallback
- Given Apple Mail does not expose a clean account email address
- When the adapter populates `SourceAccount`
- Then it uses a stable opaque Mail metadata key and emits only sanitized diagnostics

### AC-8: Source Message ID Selection
- Given both an Apple Mail local message identifier and an RFC `Message-ID` header are available
- When the adapter populates `SourceMessageID`
- Then `SourceMessageID` uses the Apple Mail stable local identifier and the RFC `Message-ID` is preserved only in `RawHeaders`

### AC-9: Threading Header Preservation
- Given a message file with valid `Message-ID`, `In-Reply-To`, and `References`
- When the message is scanned
- Then those headers are preserved in `RawHeaders`, and malformed threading headers do not block emission

### AC-10: Body Extraction Priority
- Given a message with plaintext and HTML bodies
- When the adapter reads the message file
- Then plaintext is used as `BodyText` first, with HTML retained when within limits

### AC-11: HTML Body Fallback
- Given only HTML body content is available locally
- When the message is scanned
- Then readable fallback text is derived from HTML

### AC-12: Mailbox Appearance Preservation
- Given one Apple Mail message appears in multiple mailboxes
- When the adapter reads mailbox streams
- Then every mailbox appearance is returned as an `AppleMailRecord`, and reader-level deterministic dedupe decides emitted identity

### AC-13: Default Mailbox Scope
- Given a supported store with inbox, sent, archive, custom, trash, junk, spam, and draft mailboxes
- When no mailbox is explicitly requested
- Then all supported non-excluded mailboxes are scanned, excluding trash, junk, spam, and drafts

### AC-14: Message-Local Failure Handling
- Given metadata is readable but an individual local message file is missing or corrupt
- When scanning that mailbox
- Then the message is skipped with sanitized warning metadata, and cursor proposal may advance past that deterministic message-local failure

### AC-15: Systemic Failure Handling
- Given permission denial, locked/busy databases, or unsupported schema
- When probing or scanning
- Then the adapter returns a recoverable source failure and durable progress is not advanced

### AC-16: Strict Local Operation
- Given a message body is not present in local Apple Mail files
- When the adapter scans the message
- Then it does not trigger Apple Mail automation, network fetches, or mailbox mutation

### AC-17: Root Override For Fixtures
- Given a test or manual check provides an explicit Mail root
- When the production adapter discovers stores
- Then it reads only from that root instead of the default `~/Library/Mail`

### AC-18: Per-Chunk Cursor Proposals
- Given a scan emits more than 100 messages
- When messages are chunked for cloud upload
- Then each chunk has a cursor proposal based on the last message in that chunk

## Non-Functional Criteria

### AC-19: Safe Watermark Advancement
- Given a chunk upload succeeds with created, duplicate, or quarantined-safe outcomes
- When sync processes the cloud result
- Then durable Apple Mail progress advances to that chunk's cursor

### AC-20: Unsafe Outcome Does Not Advance
- Given a request failure or unsafe item failure
- When sync processes the result
- Then progress remains at the previous cursor

### AC-21: Privacy-Safe Diagnostics
- Given adapter discovery, schema probing, parsing, or failure diagnostics
- When diagnostics are surfaced
- Then they may include coarse layout, schema detector, and aggregate count facts but never local paths, body text, raw headers, bearer tokens, or pairing codes

### AC-22: Bounded Memory And Pagination
- Given a large supported mailbox
- When scanning runs with batch size 100
- Then peak buffered emitted messages remains bounded by the batch size and the scan does not require loading the full mailbox before emitting chunks

### AC-23: No Source File Modification
- Given a controlled fixture records file hashes or modification times before scanning
- When the adapter probe and scan complete
- Then all source SQLite databases, sidecar files, and message files remain unchanged

## Edge Cases & Constraints
- `SourceAccount` uses account email when available, otherwise a stable opaque Mail metadata key.
- `SourceMessageID` uses Apple Mail's stable local database/message identifier, not RFC `Message-ID`.
- Path and version folders are discovery hints only; runtime schema checks decide support.
- Phase 5 is strictly local: no Apple Mail automation, remote fetch, or mailbox mutation.
- Unsupported future schemas must fail recoverably rather than best-effort parse.
- Isolated missing or corrupt message files must not block the whole mailbox forever.
- Systemic store failures must not advance durable progress.
- Trash, junk/spam, and drafts are excluded by default.
- Attachment binary ingestion remains out of scope.
- Fixture tests must avoid real user Mail data.

## Decisions & Assumptions
- Decision: keep the production adapter separate from `AppleMailReader` normalization.
- Decision: preserve every mailbox appearance and dedupe in the reader.
- Decision: discover by default under `~/Library/Mail`, with explicit root override for tests and manual fixture scans.
- Decision: use runtime schema capability checks with pluggable detector/extractor implementations.
- Decision: support only known macOS 14 Sonoma and macOS 15 Sequoia compatible schema patterns for this phase.
- Decision: message-local body/file failures are skipped with sanitized warnings and can be cursored past.
- Decision: permission denial, locked/busy databases, and unsupported schemas are recoverable source failures without durable cursor advancement.
- Decision: large scans produce per-chunk cursor proposals and durable progress advances after each safe cloud chunk.
- Decision: diagnostics can include coarse layout/schema/count facts but not local paths or message content.
- Decision: tests verify read-only SQLite/message-file behavior by checking source files before and after scans.
- Assumption: the existing `AppleMailReader`, cloud sync, and watermark boundaries remain the normalization and progress authority.
- Assumption: synthetic Mail SQLite fixtures can represent the required macOS 14 and macOS 15 schema capabilities without storing real user mail.

## Out of Scope
- Attachment binary sync.
- Apple Mail automation or scripting.
- Remote fetch of cloud-only or evicted message bodies.
- Support for unknown future Mail schemas without explicit schema extractor coverage.
- User-facing mailbox include/exclude configuration beyond the existing default exclusions.
- Changes to ingestion API semantics beyond existing Apple Mail normalized messages and per-item outcomes.

## Open / Deferred Questions
- None currently.

## Status
[x] Draft  [x] Reviewed  [x] Approved
