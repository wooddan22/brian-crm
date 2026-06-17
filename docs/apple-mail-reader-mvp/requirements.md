# Feature: Apple Mail Reader MVP

## Summary
Apple Mail Reader MVP extracts new locally available Apple Mail messages from supported macOS Mail stores and normalizes them into the existing local sync message shape for ingestion. It prioritizes reliable new-message sync, deterministic dedupe/threading metadata, and safe recoverable behavior when Mail storage is inaccessible, locked, or unsupported.

## Users
- macOS Mail local database: source of locally available Apple Mail metadata, headers, and bodies.
- Wails sync app: runs compatibility checks, scans supported mailboxes, batches messages, and reports local sync status.
- Local watermark store: persists per-mailbox Apple Mail progress.
- Ingestion API: receives normalized `apple_mail` messages through `POST /api/communications:batch`.

## Requirements
- Support fixture-verified Apple Mail layouts for macOS 14 Sonoma and macOS 15 Sequoia in the MVP.
- Return explicit unsupported-store errors for unknown Mail database layouts.
- Require Full Disk Access/readability before scanning Mail data.
- Provide a compatibility probe before extraction.
- Scan enabled Apple Mail accounts and supported mailboxes, excluding Trash, Junk/Spam, and Drafts by default.
- Use per-mailbox streams and cursors, not a single account-level timestamp watermark.
- Emit one normalized message per underlying `source_account + source_message_id`, even if the same message appears in multiple mailboxes.
- Normalize messages to the existing `localmail.Message` and ingestion API fields.
- Use Apple Mail local row/source identity as the required source dedupe identity.
- Preserve RFC threading headers when available.
- Extract plaintext body as `body_text` first, derive text from HTML only when plaintext is missing, and include `body_html` when available within limits.
- Ignore attachment binary content; preserve lightweight sanitized attachment metadata only when cheaply available.
- Page scan results in deterministic chunks capped to the ingestion API batch size of 100 messages.
- Advance watermarks only after cloud results make the chunk safe.
- On first run, allow a user-selectable lookback window up to 30 days, warning that sync may take time and is limited to locally available Apple Mail data.
- Compute direction from sender identity first, mailbox role second, and default ambiguous cases to `inbound` with sanitized diagnostics.
- Treat source-level Mail access/schema failures as recoverable run failures without watermark advancement.
- Treat isolated unreadable/corrupt mailbox or message body failures as item-level recoverable failures when cursor safety is preserved.

## Acceptance Criteria

### AC-1: Supported Mail compatibility
- Given Apple Mail data uses a fixture-verified macOS 14 Sonoma or macOS 15 Sequoia layout
- When the compatibility probe runs
- Then the reader reports the store as supported and eligible for scanning

### AC-2: Unsupported Mail layout
- Given Apple Mail data uses an unknown or unsupported schema
- When the compatibility probe runs
- Then the reader reports an explicit unsupported-store status and does not scan or advance watermarks

### AC-3: Full Disk Access missing
- Given the app cannot read required Apple Mail storage because permission is denied
- When the compatibility probe or scan runs
- Then Apple Mail extraction fails as a recoverable source-level failure and no Apple Mail watermark advances

### AC-4: Required normalized identity
- Given a supported Mail message is eligible for extraction
- When the reader emits it
- Then it includes `source_system = apple_mail`, `source_account`, `source_mailbox`, and stable `source_message_id`

### AC-5: Required message content and metadata
- Given a supported Mail message has identity, participants, timestamp, and body content
- When the reader emits it
- Then it includes `source_kind = email`, `direction`, `subject` defaulting to empty string, `from`, available recipients, `source_occurred_at`, and at least one of `body_text` or `body_html`

### AC-6: Threading header preservation
- Given a Mail message has valid `Message-ID`, `In-Reply-To`, or `References` headers
- When the reader emits it
- Then those headers are preserved in `raw_headers` for server-side grouping

### AC-7: Missing or malformed threading headers
- Given a Mail message lacks usable RFC threading headers
- When the reader can still extract the message identity and body
- Then the reader emits the message, preserves `source_thread_id` if Apple Mail provides one, and otherwise leaves thread fields empty

### AC-8: Body extraction priority
- Given a Mail message has plaintext and HTML body representations
- When the reader emits it
- Then `body_text` contains plaintext and `body_html` contains HTML when available and within ingestion limits

### AC-9: HTML fallback body text
- Given a Mail message has HTML but no plaintext body
- When the reader emits it
- Then the reader derives readable `body_text` from HTML and may also include `body_html`

### AC-10: Attachments out of scope
- Given a Mail message has attachments, inline images, or unsupported MIME parts
- When the reader extracts the message
- Then attachment binary content is not synced and attachment parsing failures do not block ingestion of the message body

### AC-11: Per-mailbox watermark filtering
- Given a mailbox stream has a stored Apple Mail cursor
- When the reader scans that mailbox
- Then it emits only messages after the cursor using `mailbox_id`, `highest_rowid`, `last_source_timestamp`, and `tie_breaker_message_id`

### AC-12: First-run lookback
- Given no Apple Mail cursor exists for a mailbox stream
- When the user selects an initial lookback window up to 30 days
- Then the reader scans only locally available eligible messages within that window and initializes progress from that boundary

### AC-13: Chunked scanning
- Given more than 100 eligible Mail messages are available
- When the sync engine requests messages
- Then the reader returns deterministic chunks no larger than 100 messages

### AC-14: Stable scan upper bound
- Given Apple Mail changes while a scan is running
- When the reader starts scanning a mailbox
- Then it captures a stable upper bound and leaves newer messages for the next run

### AC-15: Direction inference
- Given the sender matches a configured/source account identity or alias
- When the reader emits the message
- Then it sets `direction = outbound`; otherwise it uses mailbox role as fallback and defaults ambiguous cases to `inbound` with sanitized diagnostics

### AC-16: Mailbox filtering
- Given Apple Mail exposes Inbox, Sent, Archive, custom folders, Trash, Junk/Spam, and Drafts
- When the MVP scans enabled accounts
- Then it scans supported non-excluded mailboxes and skips Trash, Junk/Spam, and Drafts by default

### AC-17: Duplicate mailbox appearances
- Given the same underlying Apple Mail message appears in multiple mailboxes or labels
- When the reader scans those mailboxes
- Then it emits the message once per `source_account + source_message_id` using a deterministic preferred mailbox

### AC-18: Locked or busy database
- Given Apple Mail's database is locked or busy
- When the reader attempts a scan
- Then it uses a short read-only busy timeout and bounded retry window, and if still busy fails that Apple Mail run as recoverable without advancing watermarks

## Non-Functional Criteria

### AC-19: Read-only local access
- Given the reader opens Apple Mail storage
- When it connects to SQLite or reads message files
- Then access is read-only and does not modify Apple Mail data

### AC-20: Performance bounds
- Given a mailbox has many eligible messages
- When the reader scans it
- Then memory use remains bounded by chunked pagination and the reader does not load the full mailbox into memory before emitting results

### AC-21: Data integrity
- Given a chunk is uploaded to the ingestion API
- When any item before the proposed cursor returns unsafe failure or the request fails
- Then the Apple Mail cursor does not advance past that item

### AC-22: Observability
- Given a scan succeeds, skips items, or fails
- When sync-run metadata is recorded
- Then it includes counts for scanned, emitted, skipped, unsupported, permission/schema errors, and body/header parse warnings

### AC-23: Privacy-safe diagnostics
- Given an error or warning is recorded
- When status or logs are inspected
- Then diagnostics exclude message body content, bearer tokens, pairing codes, and full raw headers

## Edge Cases & Constraints
- Apple Mail storage is private and may vary by macOS and Mail version.
- MVP support is limited to fixture-verified macOS 14 and macOS 15 Mail layouts.
- The reader must prefer explicit unsupported status over best-effort parsing of unknown schemas.
- Full Disk Access is required for real local Mail extraction.
- First-run sync is limited to locally available Mail data; cloud-only or evicted Mail content is not guaranteed.
- Trash, Junk/Spam, and Drafts are skipped by default.
- Messages should be emitted once even if provider labels or mailbox copies expose them more than once.
- Missing optional headers must not block ingestion.
- Ambiguous direction must not block ingestion.
- Attachment sync and binary extraction are excluded.
- Watermark safety takes priority over maximizing progress during partial failures.
- The app may retry locked/busy databases on a later scheduled attempt.

## Decisions & Assumptions
- Decision: support macOS 14 Sonoma and macOS 15 Sequoia first with fixture-backed schemas.
- Decision: required dedupe identity is Apple Mail local source identity, not RFC `Message-ID`.
- Decision: RFC threading headers are preserved for grouping but are not required for ingestion.
- Decision: body extraction prioritizes plaintext, falls back to HTML-derived text, and preserves HTML when available.
- Decision: direction is inferred from sender identity first, mailbox role second, then defaults to `inbound`.
- Decision: first-run sync offers a user-selected lookback up to 30 days.
- Decision: scans are paged in chunks capped at 100 messages.
- Decision: scan runs use a stable upper bound captured at scan start.
- Decision: compatibility probing happens before extraction.
- Assumption: the existing ingestion API idempotency and local watermark store behavior remain available.
- Assumption: account identities and aliases can be discovered or configured by the sync app enough to infer most outbound mail.

## Out of Scope
- Attachment binary sync.
- AI processing, classification, extraction, or CRM assignment.
- Frontend CRM views.
- iMessage reader behavior.
- Mail compose/send behavior.
- Cloud ingestion API changes beyond consuming the existing contract.
- User-facing mailbox include/exclude configuration beyond the MVP defaults.
- Backfilling more than 30 days of history in normal user flow.

## Open / Deferred Questions
- Exact fixture source and naming for macOS 14 and macOS 15 Apple Mail schemas.
- Exact deterministic preferred-mailbox rule when one message appears in multiple mailboxes.
- Exact shape for lightweight attachment metadata, if implemented.
- Exact user setting/storage location for Apple Mail account aliases used in direction inference.
- Exact timeout and retry values for locked/busy SQLite access.

## Status
[x] Draft  [x] Reviewed  [x] Approved
