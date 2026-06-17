# Feature: iMessage Reader MVP

## Summary
iMessage Reader MVP extracts new locally available macOS Messages text and attachment-metadata communications from `~/Library/Messages/chat.db`, normalizes them for the sync app, and sends only safe, dedupe-ready records to ingestion.

## Users
- macOS Messages database: source of locally available iMessage rows, chat joins, handles, and attachment metadata.
- Wails sync app: runs compatibility checks, scans supported Messages data, batches messages, and reports local sync status.
- Local watermark store: persists the global iMessage extraction cursor.
- Ingestion API: receives normalized `imessage` messages through `POST /api/communications:batch`.

## Requirements
- Read `chat.db` in read-only mode after Full Disk Access/readability is confirmed.
- Probe compatibility before scanning and require expected Messages tables, joins, and columns.
- Emit one normalized communication per new iMessage GUID or reliable edit revision.
- Use `message.guid` as the canonical dedupe identity; never fall back to `ROWID` for `source_message_id`.
- Use one global iMessage extraction stream with a compound cursor.
- Support one-on-one and group chats.
- Emit `source_chat_id`, participant handles, timestamp, direction, body text, and lightweight attachment metadata when available.
- Use a stable `source_account`, preferring the user's iMessage sending identity when available and falling back to a deterministic local device/account label.
- Skip or quarantine rows that cannot be safely normalized.
- Ignore deleted messages for this MVP.
- Do not sync attachment binaries, local attachment paths, reactions, or AI processing.
- Use the same first-run lookback behavior as Apple Mail, capped at 30 days.

## Acceptance Criteria

### AC-1: Compatible Messages database
- Given `chat.db` has expected `message`, `handle`, `chat`, chat-message join, and attachment join structures
- When the compatibility probe runs
- Then the reader reports the store as supported and eligible for scanning

### AC-2: Unsupported schema
- Given `chat.db` lacks required tables, joins, or required columns for GUID, text, date, direction, handle, chat id, or attachments
- When the compatibility probe runs
- Then scanning is rejected as unsupported and no iMessage watermark advances

### AC-3: Full Disk Access missing
- Given the app cannot read `chat.db` because permission is denied
- When the probe or scan runs
- Then the run fails as a recoverable source-level failure and no iMessage watermark advances

### AC-4: Required dedupe identity
- Given an eligible iMessage row has `message.guid`
- When the reader emits it
- Then `source_message_id` equals the GUID for the original message

### AC-5: Missing GUID
- Given an iMessage row has no usable `message.guid`
- When the reader scans it
- Then the row is skipped or quarantined and `ROWID` is not used as `source_message_id`

### AC-6: Edited message revisions
- Given a previously synced GUID has a reliable source edit/version marker
- When the reader scans the edited revision
- Then it emits a separate immutable message with deterministic identity such as `<guid>#edit:<version-or-source-timestamp>`

### AC-7: No invented edit revisions
- Given a previously synced GUID appears with changed text but no reliable edit/version marker
- When the reader scans it again
- Then the reader treats it as already synced and does not invent a new revision identity

### AC-8: Required timestamp
- Given an iMessage row has a valid Messages source date
- When the reader emits it
- Then it sets UTC RFC3339 `source_occurred_at`

### AC-9: Invalid timestamp
- Given an iMessage row has a missing, zero, or unparseable source date
- When the reader scans it
- Then the row is skipped or quarantined rather than emitted with server fallback time

### AC-10: Direction inference
- Given `message.is_from_me` is readable
- When the reader emits the row
- Then `true` maps to `outbound` and `false` maps to `inbound`

### AC-11: Missing direction
- Given `message.is_from_me` is missing or unreadable
- When the reader scans the row
- Then the row is skipped or quarantined rather than guessed

### AC-12: Text message normalization
- Given an eligible iMessage row has text
- When the reader emits it
- Then it includes `source_system = imessage`, `source_kind = imessage`, stable `source_account`, `source_chat_id` when available, participant handles, direction, timestamp, and `body_text`

### AC-13: Attachment-only messages
- Given an eligible iMessage has no text but has attachment metadata
- When the reader emits it
- Then it sends an attachment-metadata-only communication with empty `body_text`

### AC-14: Empty non-communication rows
- Given a row has GUID and timestamp but no text, no attachment metadata, and no reliable edit marker
- When the reader scans it
- Then it skips the row with sanitized observability

### AC-15: Attachment metadata limits
- Given a message has attachments
- When the reader emits metadata
- Then it includes only lightweight structural metadata such as attachment GUID/row identity, filename basename, MIME/UTI type, byte size, and transfer state when available

### AC-16: No attachment content or paths
- Given a message has local attachment files
- When the reader emits the message
- Then it does not include binary content or local filesystem paths

### AC-17: Group chat support
- Given an iMessage belongs to a group chat
- When the reader emits it
- Then it includes `source_chat_id` and the complete normalized participant handle set available from chat joins

### AC-18: One-on-one chat support
- Given an iMessage belongs to a one-on-one chat
- When the reader emits it
- Then it includes the same normalized fields as group chats, including available participant handles

### AC-19: Global watermark filtering
- Given the iMessage stream has a stored cursor
- When the reader scans
- Then it emits only rows after the cursor using highest `message.ROWID`, last source timestamp, and tie-breaker GUID or revision identity

### AC-20: First-run lookback
- Given no iMessage cursor exists
- When the user selects an initial lookback up to 30 days
- Then the reader scans only locally available eligible messages within that window

## Non-Functional Criteria

### AC-21: Read-only access
- Given the reader opens `chat.db`
- When it connects to SQLite
- Then it uses read-only access and does not modify Messages data

### AC-22: Bounded scanning
- Given many eligible iMessages exist
- When the reader scans
- Then it returns deterministic chunks capped to the ingestion API batch size of 100 and does not load all rows into memory

### AC-23: Watermark safety
- Given a chunk is uploaded
- When any item before the proposed cursor has an unsafe result or request-level failure
- Then the iMessage cursor does not advance past that item

### AC-24: Privacy-safe diagnostics
- Given rows are skipped, quarantined, or fail
- When sync status/logs are inspected
- Then diagnostics exclude message text, attachment paths, bearer tokens, pairing codes, and unrelated database content

### AC-25: Observability
- Given a scan succeeds, skips rows, emits revisions, emits attachments, or fails
- When run metadata is recorded
- Then counts include scanned, emitted, skipped empty, missing GUID, invalid timestamp, invalid direction, attachment-only, edit revisions, unsupported schema, and permission errors

## Edge Cases & Constraints
- Deleted messages are ignored; no tombstone events are emitted.
- Reactions/tapbacks are out of scope.
- Attachment sync and binary extraction are out of scope.
- Group participant changes do not split conversations in this phase.
- `source_chat_id` is primary for grouping; participant handles support fallback grouping and audit.
- `source_account` must be stable, preferring the user's iMessage sending identity and falling back to a deterministic local device/account label.
- Server-side iMessage grouping still applies the existing 48-hour inactivity split.

## Decisions & Assumptions
- Decision: GUID is required for source dedupe identity.
- Decision: edited messages emit separate immutable revision records only with reliable source edit markers.
- Decision: invalid timestamps or directions are skipped/quarantined rather than guessed.
- Decision: one global Messages stream is used for extraction watermarking.
- Decision: both one-on-one and group chats are in scope.
- Decision: attachment-only messages are emitted as metadata-only communications when identity and conversation metadata are available.
- Decision: deleted messages are ignored in the MVP.
- Assumption: the ingestion contract can accept or be extended to accept lightweight attachment metadata.

## Out of Scope
- Attachment binary sync.
- Local attachment path upload.
- Deleted-message tombstones.
- Reaction/tapback modeling.
- AI processing, classification, extraction, or CRM assignment.
- Cloud ingestion behavior beyond consuming normalized messages and metadata.

## Open / Deferred Questions
- Exact fixture source and naming for supported `chat.db` schemas.
- Exact reliable edit/version columns or joins supported by target macOS versions.
- Exact JSON field name and shape for `attachment_metadata`.
- Exact deterministic `source_account` fallback format.

## Status
[x] Draft  [x] Reviewed  [x] Approved
