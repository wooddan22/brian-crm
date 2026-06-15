# Feature: Ingestion API Contract

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Research Brief: `docs/ingestion-api-contract/research-brief.md` (optional; not present)
- Output File: `docs/ingestion-api-contract/requirements.md`

## Summary
Define the cloud-side communications ingestion API contract for the local Wails sync app. The backend must receive batches of Apple Mail and iMessage communications, validate each item, deduplicate immutable messages, group them into conversations, and persist scoped records for later AI processing.

## Users
- Local Wails sync app: submits communication batches collected from local Apple Mail and iMessage stores.
- Cloud API: authenticates sync devices, validates payloads, owns canonical IDs and persistence.
- PostgreSQL message and conversation tables: store immutable communications and their conversation grouping state.

## Requirements
- The canonical ingestion endpoint must be `POST /api/communications:batch`.
- The existing `POST /api/email/messages:batch` route must be removed rather than kept as a compatibility alias because the app has not been used in production.
- The endpoint must require sync-device bearer authentication and derive `user_id` only from the validated device token.
- The endpoint must accept a top-level JSON object containing a `messages` array and may accept a batch-level `source_timezone`.
- The endpoint must accept source systems `apple_mail` and `imessage`.
- Every message item must include a client-generated `client_message_id` for response correlation.
- Every message item must include `source_system`, `source_account`, `source_message_id`, `source_kind`, `direction`, source participant data, message content, and timestamp data when available.
- Server deduplication must use token-derived `user_id`, `source_system`, `source_account`, and `source_message_id`.
- Duplicate communications must not mutate existing immutable communication records.
- Duplicate items inside the same batch must return duplicate results for all occurrences after the first successfully processed instance.
- The endpoint must support partial success: valid non-duplicate items are persisted even when other items in the same batch are invalid, duplicate, or fail with item-level persistence errors.
- Request-level errors must be reserved for failures that prevent processing the whole request, such as invalid JSON, missing or invalid device token, malformed top-level shape, body-size limit violations, or batch-size limit violations.
- Valid batch envelopes must return `200 OK` with per-item results.
- Per-item result statuses must include `created`, `duplicate`, `invalid`, and `error`.
- Per-item responses must include `client_message_id` and should include source identity fields when available.
- Created and duplicate item responses must include `communication_id` and `conversation_id`.
- Validation errors must include field, code, and message values that the sync client can log or display.
- The server must reject client-submitted ownership, identity, grouping, AI, or processing fields as item-level validation errors, including `user_id`, `organization_id`, `deal_id`, `conversation_id`, server IDs, `processing_status`, and AI/classification fields.
- The server must set new communications to `processing_status = pending`.
- The server must add an explicit conversations table and a non-null `communications.conversation_id` foreign key.
- Every newly ingested communication must belong to exactly one conversation.
- Ingestion must store `organization_id` as `NULL` for new conversations and communications because organization/customer matching is handled later by AI triage.
- Email conversation grouping must prefer stable source thread identifiers when the normalized subject still matches the thread context.
- Email grouping may use RFC header chains from `Message-ID`, `In-Reply-To`, and `References`, but a material normalized subject change must start a separate conversation.
- Email subject normalization must trim whitespace, lowercase, remove common reply/forward prefixes such as `Re:`, `Fwd:`, and `FW:`, and collapse repeated spaces.
- If email subjects are empty, the server may use header references and participant overlap to group; otherwise it must create a new conversation when grouping confidence is low.
- iMessage conversation grouping must primarily use token-derived `user_id`, `source_system`, `source_account`, and source chat identifier.
- iMessage conversations must split into separate conversations when the gap between adjacent messages in the same source chat exceeds 48 hours.
- iMessage group participant changes must not automatically create a new conversation in this phase.
- If an iMessage `source_chat_id` is missing, the server must fall back to normalized participant handle set plus the 48-hour gap rule.
- The schema must add a canonical `occurred_at` timestamp used for ordering and grouping.
- The schema must preserve source timestamp audit metadata: `source_occurred_at`, `source_timezone`, and `timestamp_confidence`.
- Timestamp confidence values must include `exact`, `timezone_inferred`, and `server_fallback`.
- The API must not reject a message solely because its timestamp is ambiguous or missing.
- Ambiguous timestamps without timezone must be interpreted using timezone resolution order: per-message `source_timezone`, batch-level `source_timezone`, user `default_timezone`, then explicit server fallback timezone.
- The user profile must support a `default_timezone` IANA timezone value, such as `America/Denver`.
- Per-item responses must include warnings when timestamp confidence is not `exact`.
- The endpoint must enforce a maximum of 100 messages per batch.
- The endpoint must enforce a maximum request body size of 10 MB.
- The endpoint must enforce per-item limits of 1 MB for `body_text`, 2 MB for `body_html`, and 64 KB for raw headers.
- Top-level body-size or batch-size violations must return request-level `413 Payload Too Large` or `400 Bad Request`.
- Per-item size violations inside an otherwise acceptable envelope must return item-level `invalid`.
- Newly persisted communication and conversation updates must be atomic for each item.
- The implementation must support idempotency so retrying a previously created message returns `duplicate` rather than creating another record.

## Acceptance Criteria

### AC-1: Canonical communications endpoint
- Given a sync client has a valid device token
- When it posts a valid JSON batch to `POST /api/communications:batch`
- Then the API processes the batch and returns `200 OK` with per-item results

### AC-2: Removed email-specific endpoint
- Given the application is in initial development with no production compatibility requirement
- When a client posts to `POST /api/email/messages:batch`
- Then that route is not available as the canonical ingestion endpoint

### AC-3: Device-token ownership
- Given a sync client has a valid device token for user A
- When it submits a communication batch
- Then every created communication and conversation is scoped to user A

### AC-4: Missing or invalid device token
- Given a request has no valid sync-device bearer token
- When it posts to `POST /api/communications:batch`
- Then the API returns a request-level unauthorized response and no items are processed

### AC-5: Reject client-controlled server fields
- Given a message item includes `user_id`, `organization_id`, `deal_id`, `conversation_id`, server IDs, `processing_status`, or AI/classification fields
- When the batch is processed
- Then that item returns status `invalid` with field-level validation errors and is not persisted

### AC-6: Create valid communications
- Given a valid message item with a new dedupe key
- When the batch is processed
- Then the server creates a communication with `processing_status = pending`, a non-null `conversation_id`, token-derived `user_id`, and `organization_id = NULL`

### AC-7: Idempotent duplicate handling
- Given a communication already exists for the same token-derived `user_id`, `source_system`, `source_account`, and `source_message_id`
- When the sync client submits the same source message again
- Then the item returns status `duplicate` with the existing `communication_id` and `conversation_id`

### AC-8: Duplicate within same batch
- Given a batch contains two items with the same dedupe key
- When the first item is created successfully
- Then the later item returns status `duplicate` and does not mutate the created communication

### AC-9: Partial success
- Given a batch contains one valid item, one duplicate item, and one invalid item
- When the top-level request envelope is valid
- Then the API returns `200 OK`, persists the valid item, reports the duplicate, and reports validation errors for the invalid item

### AC-10: Item-level persistence errors
- Given an item passes validation but encounters an item-specific persistence failure
- When other items in the batch can still be processed
- Then the failed item returns status `error` and valid independent items are still committed

### AC-11: Per-item result schema
- Given a valid batch envelope is processed
- When the API returns its response
- Then results are returned in request order and each result includes `client_message_id`, status, and relevant IDs or errors

### AC-12: Batch-size limit
- Given a request contains more than 100 messages
- When it posts to the ingestion endpoint
- Then the API returns a request-level `400 Bad Request` and processes no items

### AC-13: Request body-size limit
- Given a request body exceeds 10 MB
- When it posts to the ingestion endpoint
- Then the API returns `413 Payload Too Large` and processes no items

### AC-14: Per-item size validation
- Given a batch envelope is within request limits but one message exceeds `body_text`, `body_html`, or raw header size limits
- When the batch is processed
- Then that item returns status `invalid` and other valid items may still be processed

### AC-15: Email grouping by stable thread and subject
- Given an Apple Mail item has a stable `source_thread_id` and its normalized subject matches an existing conversation for the same user, source system, and account
- When the item is ingested
- Then it is attached to that existing conversation

### AC-16: Email subject change starts a new conversation
- Given an Apple Mail item references an existing message through `In-Reply-To` or `References`
- When its normalized subject materially differs from the referenced conversation subject
- Then the server creates a new conversation rather than attaching it to the existing one

### AC-17: Email header fallback
- Given an Apple Mail item has no stable source thread identifier
- When RFC header references and normalized subject provide a confident match
- Then the server attaches the item to the matching conversation

### AC-18: Low-confidence email grouping
- Given an Apple Mail item cannot be confidently matched by source thread, headers, normalized subject, and participants
- When it is ingested
- Then the server creates a new conversation

### AC-19: iMessage source chat grouping
- Given iMessage items share the same token-derived user, source system, source account, and source chat identifier
- When adjacent messages are within the 48-hour gap threshold
- Then they are grouped into the same conversation

### AC-20: iMessage time-gap split
- Given an iMessage item belongs to the same source chat as the latest conversation
- When the gap from the previous message in that chat exceeds 48 hours
- Then the server creates a new conversation

### AC-21: iMessage participant fallback
- Given an iMessage item does not include a source chat identifier
- When the participant handle set matches a previous fallback conversation and the 48-hour gap threshold is not exceeded
- Then the server groups the item into that conversation

### AC-22: Exact timestamps
- Given a message includes an RFC 3339 timestamp with timezone
- When it is ingested
- Then the server stores normalized `occurred_at` and marks `timestamp_confidence = exact`

### AC-23: Ambiguous timestamp inference
- Given a message includes a timestamp without timezone
- When a per-message, batch-level, user default, or server fallback timezone is available
- Then the server ingests the message, stores normalized `occurred_at`, records the timezone used, and returns a timestamp warning if inference was required

### AC-24: Missing source timestamp fallback
- Given a message has no usable source timestamp
- When it otherwise passes validation
- Then the server ingests it using an explicit server fallback timestamp, marks `timestamp_confidence = server_fallback`, and returns a warning

### AC-25: Conversation aggregate updates
- Given a new communication is created
- When it is assigned to a conversation
- Then the conversation updates participant summary, first message timestamp, last message timestamp, message count, and updated timestamp atomically with the communication insert

## Edge Cases & Constraints
- Messages are immutable after creation.
- Duplicates must never overwrite existing immutable communication fields.
- All data is scoped by token-derived `user_id`; `organization_id` remains `NULL` until AI triage.
- Users within the same organization remain siloed by user scope.
- Conversation grouping should prefer creating a new conversation over incorrectly merging unrelated context.
- Email subject changes can represent new business context even when RFC headers link messages.
- iMessage grouping uses a 48-hour inactivity gap for this phase.
- Group chat participant changes do not split iMessage conversations in this phase.
- The API must preserve enough timestamp metadata to explain ordering decisions later.
- Item-level validation and persistence results must be deterministic enough for sync-client retry and checkpoint behavior.
- PostgreSQL integration tests should verify dedupe constraints, conversation assignment, timestamp metadata, and scoped persistence against real migrations.

## Out of Scope
- AI classification.
- Deal assignment by AI triage.
- Embeddings.
- Review UI.
- Analytics.
- Cross-user sharing or organization-wide communication visibility.
- Conversation blending views that combine related but separately grouped conversations.
- Attachment content ingestion.
- Production compatibility for the removed email-specific endpoint.

## Open Questions
- What exact request DTO names should be used for iMessage participant handles and source chat identifier?
- Should `source_account` for iMessage use Apple ID, phone number, a stable local account label, or a client-generated account namespace when multiple are available?
- Should raw headers remain a string map or support repeated header values?
- Should `direction` be computed client-side, server-side from known local account identities, or accepted from the client with validation?
- Should the server expose a machine-readable ingestion schema endpoint or OpenAPI document in the same phase?

## Research Attribution
- From research brief: None.
- From stakeholder interview: Phase 2 cloud-side ingestion scope, canonical communications batch endpoint, no legacy email endpoint, sync-device ownership, partial success behavior, dedupe identity, required payload shape, email subject-change conversation split, iMessage 48-hour gap grouping, independent item commits, per-item result schema, rejection of client-submitted server fields including `deal_id`, timestamp inference requirements, user default timezone, timestamp audit metadata, explicit conversations table, required communication-to-conversation link, and `organization_id = NULL` until AI triage.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
