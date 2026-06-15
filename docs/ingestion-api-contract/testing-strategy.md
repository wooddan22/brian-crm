# Testing Strategy: Ingestion API Contract

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Requirements: `docs/ingestion-api-contract/requirements.md`
- Source Codebase Analysis: `docs/ingestion-api-contract/qa-codebase-analysis.md`
- Output File: `docs/ingestion-api-contract/testing-strategy.md`

## Source
- Requirements Document: `docs/ingestion-api-contract/requirements.md`
- Codebase Analysis Summary: `docs/ingestion-api-contract/qa-codebase-analysis.md`

## Testing Stack
- Backend unit framework: Go standard `testing` package.
- Backend HTTP tests: `net/http/httptest` against `httpapi.NewRouter(Dependencies{...})` with package-local fake device authenticators and fake ingestion services.
- Backend service tests: Go standard tests with hand-written in-memory repositories, fake clocks, deterministic ID generators, and item-specific failure fakes.
- Backend database tests: PostgreSQL via Testcontainers under `server/tests/integration`, using migrations listed in `server/internal/storage/postgres/schema.go`.
- Client tests: Go standard tests with `httptest.NewServer`, fake token stores, and JSON request/response assertions.
- Frontend tests: Not primary for this feature. Existing Vitest/React Testing Library coverage remains available for auth/sync-device UI only.
- External dependencies: Device-token auth is faked for HTTP/service tests and exercised through existing device repository/service integration tests where needed. PostgreSQL is real through Testcontainers. Apple Mail, iMessage, Wails, Cognito, and AI systems are not called.

## Testing Strategy Summary
The ingestion contract should be tested from the outside in: HTTP route tests pin the public API contract, service unit tests cover validation, dedupe, partial success, timestamp inference, and grouping decisions, and PostgreSQL integration tests prove schema, uniqueness, atomicity, and persisted metadata. The sync client should also be updated with focused tests that prove it posts to the canonical route, sends device bearer tokens, includes correlation IDs, omits forbidden server fields, and handles per-item results deterministically. Browser E2E is not needed for this backend/client API phase.

---

## Test Cases

### Test: Canonical Communications Batch Returns Per-Item Results
- **Maps to AC:** AC-1, AC-11
- **Type:** HTTP Integration
- **Description:** Verifies the canonical route accepts a valid device-authenticated batch and returns `200 OK` with ordered per-item result objects.
- **Given:** A fake device authenticator returns a device for user A, and a fake ingestion service returns one `created` result.
- **When:** The request posts a valid JSON body to `POST /api/communications:batch`.
- **Then:** The response is `200 OK`; `results[0].client_message_id`, `status`, `communication_id`, and `conversation_id` are present; and the service receives user A from the device context.
- **External Dependencies:** Mocked with fakes.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/service.go` -> `type Service interface { IngestBatch(ctx context.Context, owner domain.ID, input BatchInput) (BatchResult, error) }`; `server/internal/httpapi/communications_routes.go` -> route registration for `POST /api/communications:batch`.
- **Meaningful Red Signal:** Test fails with `404 Not Found`, `202 Accepted`, missing `results`, or no owner passed to the service.

### Test: Email-Specific Batch Route Is Removed
- **Maps to AC:** AC-2
- **Type:** HTTP Integration
- **Description:** Verifies the old email-only ingestion route is no longer available as a compatibility alias.
- **Given:** The router is constructed with the normal dependencies.
- **When:** A client posts to `POST /api/email/messages:batch`.
- **Then:** The route returns `404 Not Found` or `405 Method Not Allowed`, and no ingestion service call is made.
- **External Dependencies:** None.
- **Bootstrapping Required:** No.
- **Minimal Stub(s):** None; this should fail against current code because the old route still exists.
- **Meaningful Red Signal:** Test fails because the old route returns `202 Accepted`.

### Test: Device Token Determines Communication And Conversation Owner
- **Maps to AC:** AC-3, AC-6
- **Type:** Integration
- **Description:** Verifies created communications and conversations are scoped only to the token-derived user.
- **Given:** A valid device token for user A and a valid message with a new dedupe key.
- **When:** The batch is ingested.
- **Then:** The persisted communication and conversation have `user_id = user A`, `organization_id IS NULL`, `processing_status = pending`, and a non-null `conversation_id`.
- **External Dependencies:** Testcontainers (PostgreSQL) plus fake clock/IDs.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/communication_repository.go` -> `CreateCommunicationWithConversation(ctx context.Context, owner domain.ID, input ingestion.ValidMessage) (ingestion.CreatedCommunication, error)`.
- **Meaningful Red Signal:** Test fails because no repository exists, ownership is missing, or `conversation_id` is null.

### Test: Missing Or Invalid Device Token Is Request-Level Unauthorized
- **Maps to AC:** AC-4
- **Type:** HTTP Integration
- **Description:** Verifies requests without valid sync-device bearer authentication are rejected before item processing.
- **Given:** A router with a fake device authenticator that returns invalid-token errors for empty or bad bearer tokens.
- **When:** Requests post otherwise valid batches without Authorization or with an invalid bearer token.
- **Then:** Each response is `401 Unauthorized` and the ingestion service is not called.
- **External Dependencies:** Mocked with fakes.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/httpapi/communications_routes.go` -> route uses existing `DeviceAuthenticator` before reading or processing items.
- **Meaningful Red Signal:** Test fails because the service is called or the request returns a per-item `invalid` instead of request-level unauthorized.

### Test: Forbidden Client-Controlled Fields Return Item Invalid
- **Maps to AC:** AC-5
- **Type:** Unit
- **Description:** Verifies client-submitted server ownership, grouping, identity, processing, and AI fields are rejected per item.
- **Given:** A valid batch envelope and one message containing fields such as `user_id`, `organization_id`, `deal_id`, `conversation_id`, `id`, `communication_id`, `processing_status`, or AI/classification fields.
- **When:** The ingestion service validates the item.
- **Then:** The item result is `invalid`, includes field-level errors with `field`, `code`, and `message`, and no repository insert occurs for that item.
- **External Dependencies:** In-memory fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/validation.go` -> `func ValidateMessage(raw RawMessage) []ValidationError`; `server/internal/ingestion/types.go` -> request/result DTOs.
- **Meaningful Red Signal:** Test fails because forbidden fields are ignored, persisted, or reported without structured field errors.

### Test: Idempotent Duplicate From Existing Record
- **Maps to AC:** AC-7
- **Type:** Integration
- **Description:** Verifies retrying a source message with the same token-derived dedupe key returns the existing IDs without mutating immutable fields.
- **Given:** PostgreSQL already contains a communication for `(user_id, source_system, source_account, source_message_id)` with known body, subject, `communication_id`, and `conversation_id`.
- **When:** The same source message is submitted again with changed immutable fields.
- **Then:** The item result is `duplicate`, returns the existing IDs, and the stored immutable fields remain unchanged.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/communication_repository.go` -> `FindCommunicationBySourceIdentity(ctx context.Context, owner domain.ID, source SourceIdentity) (domain.Communication, bool, error)`.
- **Meaningful Red Signal:** Test fails because a second row is inserted or existing fields are overwritten.

### Test: Duplicate Inside Same Batch
- **Maps to AC:** AC-8
- **Type:** Unit
- **Description:** Verifies later items in the same batch with the same dedupe key return `duplicate` after the first item is created.
- **Given:** A batch contains two valid messages for the same user, source system, source account, and source message ID with distinct `client_message_id` values.
- **When:** The ingestion service processes the batch in order.
- **Then:** The first result is `created`, the second is `duplicate`, both reference the same persisted IDs, and the repository is asked to create only one communication.
- **External Dependencies:** In-memory fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/service.go` -> batch processor preserving an in-batch dedupe map.
- **Meaningful Red Signal:** Test fails because both items are created, the second is invalid, or result order changes.

### Test: Partial Success Mixed Batch
- **Maps to AC:** AC-9
- **Type:** HTTP Integration
- **Description:** Verifies valid, duplicate, and invalid items can be reported together for an otherwise valid request envelope.
- **Given:** A valid device token and a batch containing one new valid item, one existing duplicate, and one invalid item missing required fields.
- **When:** The client posts to `POST /api/communications:batch`.
- **Then:** The response is `200 OK`; result statuses are `created`, `duplicate`, and `invalid` in request order; the valid item is persisted; and the invalid item is not persisted.
- **External Dependencies:** Mocked service for route contract; Testcontainers for repository-backed variant.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same communication route and ingestion service stubs as canonical route test.
- **Meaningful Red Signal:** Test fails because any item-level failure causes a request-level error or stops processing later items.

### Test: Item-Level Persistence Error Does Not Abort Batch
- **Maps to AC:** AC-10
- **Type:** Unit
- **Description:** Verifies item-specific persistence failures become `error` results while independent valid items still commit.
- **Given:** A fake repository configured to fail only for the second valid item.
- **When:** The ingestion service processes three valid items.
- **Then:** The failed item result is `error`; the first and third results are `created`; and the fake repository records committed inserts for the independent items.
- **External Dependencies:** In-memory fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/service.go` -> item loop that isolates repository errors per item.
- **Meaningful Red Signal:** Test fails because the whole batch returns request-level `500` or stops before processing the third item.

### Test: Batch Size Over Limit Is Request-Level Bad Request
- **Maps to AC:** AC-12
- **Type:** HTTP Integration
- **Description:** Verifies more than 100 messages is rejected at the request level before item processing.
- **Given:** A valid device token and a JSON body containing 101 minimally valid messages.
- **When:** The request posts to the ingestion endpoint.
- **Then:** The response is `400 Bad Request` and the ingestion service/repository is not called.
- **External Dependencies:** Mocked with fakes.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/httpapi/communications_routes.go` -> request envelope validation with `const MaxBatchMessages = 100`.
- **Meaningful Red Signal:** Test fails because 101 messages are processed or returned as item-level invalid results.

### Test: Request Body Over Limit Is Payload Too Large
- **Maps to AC:** AC-13
- **Type:** HTTP Integration
- **Description:** Verifies request bodies above 10 MB return `413 Payload Too Large`.
- **Given:** A valid device token and a request body generated in test that exceeds 10 MB.
- **When:** The request posts to the ingestion endpoint.
- **Then:** The response is `413 Payload Too Large` and no item processing occurs.
- **External Dependencies:** Mocked with fakes.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/httpapi/communications_routes.go` -> body reader guarded by `http.MaxBytesReader` or equivalent.
- **Meaningful Red Signal:** Test fails because the request is accepted, decoded fully, or returns the wrong status.

### Test: Per-Item Size Violations Are Item Invalid
- **Maps to AC:** AC-14
- **Type:** Unit
- **Description:** Verifies oversized `body_text`, `body_html`, or raw headers are reported per item while other valid items proceed.
- **Given:** A valid batch envelope with one item over the `body_text`, `body_html`, or raw-header limit and one normal valid item.
- **When:** The ingestion service validates and processes the batch.
- **Then:** The oversized item returns `invalid` with a field-level size error, and the normal item returns `created`.
- **External Dependencies:** In-memory fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/validation.go` -> item size validation constants for 1 MB text, 2 MB HTML, and 64 KB headers.
- **Meaningful Red Signal:** Test fails because oversized items reject the whole request or are persisted.

### Test: Email Groups By Stable Thread And Matching Subject
- **Maps to AC:** AC-15
- **Type:** Unit
- **Description:** Verifies an Apple Mail item with a matching stable thread and normalized subject attaches to the existing conversation.
- **Given:** An existing email conversation for user A, source account, source thread ID, and normalized subject `project update`.
- **When:** A new Apple Mail message arrives with the same thread ID and subject `Re:  Project Update`.
- **Then:** The grouping service returns the existing conversation ID.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/grouping.go` -> `func ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error)`; `func NormalizeEmailSubject(subject string) string`.
- **Meaningful Red Signal:** Test fails because a new conversation is created or subject prefixes are not normalized.

### Test: Email Subject Change Starts New Conversation
- **Maps to AC:** AC-16
- **Type:** Unit
- **Description:** Verifies RFC header links do not force grouping when the normalized subject materially changes.
- **Given:** An existing conversation referenced by `In-Reply-To` or `References` with normalized subject `pricing`.
- **When:** A new Apple Mail message references the prior message but has normalized subject `contract renewal`.
- **Then:** The grouping service creates a new conversation.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same grouping stubs as the stable-thread test.
- **Meaningful Red Signal:** Test fails because the message is incorrectly attached through headers.

### Test: Email Header Fallback Groups Confident Match
- **Maps to AC:** AC-17
- **Type:** Unit
- **Description:** Verifies RFC `Message-ID`, `In-Reply-To`, and `References` can group email without a stable source thread ID when subject and participants still match.
- **Given:** An existing conversation indexed by message ID/header references, normalized subject, and participant overlap.
- **When:** A new Apple Mail message has no `source_thread_id` but references the existing header chain with matching subject and participants.
- **Then:** The grouping service returns the existing conversation ID.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/grouping.go` -> header-reference lookup path.
- **Meaningful Red Signal:** Test fails because all no-thread emails create new conversations.

### Test: Low-Confidence Email Creates New Conversation
- **Maps to AC:** AC-18
- **Type:** Unit
- **Description:** Verifies the grouping service prefers a new conversation when source thread, headers, normalized subject, and participants do not confidently match.
- **Given:** Existing conversations for the same user and account but no reliable thread/header/subject/participant match.
- **When:** A new Apple Mail message is ingested.
- **Then:** A new conversation is created.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same grouping stubs as other email grouping tests.
- **Meaningful Red Signal:** Test fails because unrelated emails are merged.

### Test: iMessage Groups By Source Chat Within Gap
- **Maps to AC:** AC-19
- **Type:** Unit
- **Description:** Verifies iMessage items sharing user, source system, source account, and source chat ID are grouped when the time gap is within 48 hours.
- **Given:** An existing iMessage conversation for `source_chat_id = chat-1` with latest message at a fixed time.
- **When:** A new iMessage arrives 47 hours later in the same chat.
- **Then:** The grouping service returns the existing conversation ID.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/grouping.go` -> iMessage source-chat grouping path and `const IMessageConversationGap = 48 * time.Hour`.
- **Meaningful Red Signal:** Test fails because the item creates a new conversation despite being within the threshold.

### Test: iMessage Gap Over Threshold Splits Conversation
- **Maps to AC:** AC-20
- **Type:** Unit
- **Description:** Verifies a gap greater than 48 hours in the same source chat starts a new conversation.
- **Given:** An existing iMessage conversation for the same chat with latest message at a fixed time.
- **When:** A new iMessage arrives 48 hours plus 1 nanosecond later.
- **Then:** The grouping service creates a new conversation.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same iMessage grouping stubs as source-chat test.
- **Meaningful Red Signal:** Test fails because all messages in one chat are merged regardless of inactivity gap.

### Test: iMessage Participant Fallback Groups Without Chat ID
- **Maps to AC:** AC-21
- **Type:** Unit
- **Description:** Verifies messages without `source_chat_id` can group by normalized participant handle set within the 48-hour threshold.
- **Given:** An existing fallback iMessage conversation with participant handles `+15550100` and `+15550101`.
- **When:** A new iMessage lacks `source_chat_id`, has the same normalized participant set in a different order, and occurs within 48 hours.
- **Then:** The grouping service returns the existing fallback conversation ID.
- **External Dependencies:** In-memory fake conversation repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/grouping.go` -> participant-handle normalization and fallback lookup.
- **Meaningful Red Signal:** Test fails because missing-chat messages never group or participant order changes grouping.

### Test: Exact Timestamp Stores Canonical Occurred At
- **Maps to AC:** AC-22
- **Type:** Integration
- **Description:** Verifies RFC 3339 timestamps with timezone are stored as canonical `occurred_at` with `timestamp_confidence = exact`.
- **Given:** A valid message with `source_occurred_at = 2026-06-12T09:30:00-06:00`.
- **When:** The item is ingested.
- **Then:** PostgreSQL stores normalized UTC `occurred_at`, preserves source timestamp metadata, sets confidence to `exact`, and returns no timestamp warning.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Migration adding `occurred_at`, `source_occurred_at`, `source_timezone`, and `timestamp_confidence`; repository readback helper for communications.
- **Meaningful Red Signal:** Test fails because `occurred_at` is absent, confidence is wrong, or a warning is emitted.

### Test: Ambiguous Timestamp Uses Timezone Resolution Order
- **Maps to AC:** AC-23
- **Type:** Unit
- **Description:** Verifies timestamp inference uses per-message timezone, then batch timezone, then user default timezone, then server fallback.
- **Given:** Messages with timestamps lacking timezone and controlled combinations of per-message, batch, user default, and server fallback timezone values.
- **When:** The timestamp resolver runs.
- **Then:** It stores normalized `occurred_at`, records the timezone used, sets `timestamp_confidence = timezone_inferred`, and emits a timestamp warning for inferred cases.
- **External Dependencies:** Fake user default timezone lookup and fake clock.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/ingestion/timestamps.go` -> `func ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error)`.
- **Meaningful Red Signal:** Test fails because timezone precedence is wrong or ambiguous timestamps are rejected.

### Test: Missing Source Timestamp Uses Server Fallback
- **Maps to AC:** AC-24
- **Type:** Unit
- **Description:** Verifies otherwise valid messages with no usable source timestamp are ingested with explicit server fallback metadata.
- **Given:** A valid message without source timestamp and a fake clock set to a known fallback time.
- **When:** The timestamp resolver and ingestion service process the item.
- **Then:** The result is not invalid; stored confidence is `server_fallback`; `occurred_at` equals the fallback time; and the response includes a warning.
- **External Dependencies:** Fake clock.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same timestamp resolver stub as ambiguous timestamp test.
- **Meaningful Red Signal:** Test fails because missing timestamps are rejected or no warning is produced.

### Test: Conversation Aggregate Updates Atomically
- **Maps to AC:** AC-25
- **Type:** Integration
- **Description:** Verifies inserting a communication and updating conversation aggregates happen in the same item transaction.
- **Given:** A conversation with known participants, first/last timestamps, message count, and updated timestamp.
- **When:** A new communication is created and assigned to that conversation.
- **Then:** The communication row exists; participant summary, first/last message timestamps, message count, and conversation `updated_at` are updated consistently; and an injected failure rolls back both insert and aggregate update.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/communication_repository.go` -> transactional create/update method; migration for `conversations` aggregate columns.
- **Meaningful Red Signal:** Test fails because communication insert commits without aggregate updates or rollback leaves partial state.

### Test: Client Posts Canonical Communications Batch
- **Maps to AC:** AC-1, AC-11
- **Type:** Unit
- **Description:** Verifies the local sync client posts to the canonical endpoint and sends request/response fields needed by the API contract.
- **Given:** A fake token store containing a device token and an `httptest` server.
- **When:** `client/internal/api.Client.UploadMessages` is called.
- **Then:** The request path is `/api/communications:batch`, Authorization is `Bearer <token>`, each message includes `client_message_id`, and the client parses `created`, `duplicate`, `invalid`, and `error` item results.
- **External Dependencies:** Local `httptest` server.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `client/internal/api/client.go` -> result DTOs and updated `UploadMessages` return type such as `([]UploadResult, error)`.
- **Meaningful Red Signal:** Test fails because the current client posts to `/api/email/messages:batch` and ignores per-item results.

---

## Bootstrap Contract Summary
- [ ] Canonical HTTP route tests need bootstrap: `server/internal/httpapi/communications_routes.go` with route registration for `POST /api/communications:batch`.
- [ ] Ingestion service tests need bootstrap: `server/internal/ingestion/service.go` with `Service`, `BatchInput`, `BatchResult`, item result status constants, and a behavior-free `IngestBatch` method.
- [ ] Validation tests need bootstrap: `server/internal/ingestion/validation.go` with field validation function signatures and constants for batch/item limits.
- [ ] Timestamp tests need bootstrap: `server/internal/ingestion/timestamps.go` with resolver input/output types and an injectable clock or fallback time.
- [ ] Grouping tests need bootstrap: `server/internal/ingestion/grouping.go` with subject normalization, participant normalization, and conversation resolver signatures.
- [ ] Domain tests need bootstrap: `server/internal/domain/models.go` with `Conversation`, `Communication.ConversationID`, `TimestampConfidence`, source kind, direction, and default user timezone fields.
- [ ] Migration/repository tests need bootstrap: new migration added to `server/migrations`, included in `server/internal/storage/postgres/schema.go`, and `server/internal/storage/postgres/communication_repository.go` with transactional create/find methods.
- [ ] HTTP tests need a fake ingestion service dependency added to `httpapi.Dependencies`, for example `IngestionService ingestion.Service`.
- [ ] Client tests need bootstrap: `client/internal/api/client.go` request/result DTOs and an updated upload return shape.
- Rule: After bootstrap, tests must fail with contract assertion mismatches or explicit not-implemented errors, never import errors or missing symbols.

---

## Edge Case Tests
- [ ] Invalid JSON returns request-level `400 Bad Request` and processes no items.
- [ ] Malformed top-level shape, such as missing `messages` or non-array `messages`, returns request-level `400 Bad Request`.
- [ ] Empty batch behavior is pinned explicitly as either `200 OK` with empty results or request-level `400`; this remains a product decision because requirements only define a maximum.
- [ ] Unsupported `source_system` returns item-level `invalid`.
- [ ] Missing `client_message_id` returns item-level `invalid`.
- [ ] Missing required source identity fields returns item-level `invalid`.
- [ ] Invalid `direction` or `source_kind` returns item-level `invalid`.
- [ ] Duplicate source identity scoped to another user is not treated as duplicate for the current token-derived user.
- [ ] Users in the same organization remain siloed by `user_id`.
- [ ] iMessage group participant changes do not split a conversation when `source_chat_id` and gap threshold still match.
- [ ] Email subject normalization trims whitespace, lowercases, removes repeated reply/forward prefixes, and collapses repeated spaces.
- [ ] Invalid IANA timezone value falls through to the next configured timezone source or returns item-level validation only if no fallback policy is possible.
- [ ] Raw headers size calculation is deterministic for the selected representation, string map or repeated values.
- [ ] Request-level limits process no items, while per-item validation keeps independent valid items eligible for creation.
- [ ] Repository uniqueness handles concurrent duplicate inserts by returning exactly one created row and duplicate results for contenders.

---

## Concrete Test File Plan
- `server/internal/httpapi/communications_routes_test.go`: route availability, device auth, request envelope errors, body/batch limits, removed old route, ordered response schema.
- `server/internal/ingestion/validation_test.go`: required fields, forbidden fields, source systems, enum values, per-item size limits, deterministic validation errors.
- `server/internal/ingestion/service_test.go`: partial success, duplicate in batch, existing duplicate behavior through fake repository, item-level persistence errors.
- `server/internal/ingestion/grouping_test.go`: email subject normalization, email grouping modes, iMessage chat grouping, gap split, participant fallback, group participant no-split behavior.
- `server/internal/ingestion/timestamps_test.go`: exact timestamps, timezone precedence, user default timezone, server fallback, warnings.
- `server/tests/integration/communication_repository_test.go`: migrations, dedupe uniqueness, idempotency, scoped persistence, conversation assignment, timestamp metadata, aggregate atomicity, rollback on item failure.
- `client/internal/api/client_test.go`: canonical endpoint path, bearer token, client message IDs, forbidden field omission, item result parsing, non-2xx request-level errors.

## Dependency Strategy
- PostgreSQL schema, uniqueness, transactions, and aggregate updates: Testcontainers.
- Device authentication at route level: existing fake `DeviceAuthenticator`; repository-backed token tests stay in existing device integration coverage.
- Ingestion service dependencies: in-memory fakes for repository, conversation lookup, user timezone lookup, clock, and ID generation.
- Client HTTP behavior: `httptest.NewServer`.
- Apple Mail/iMessage source stores: not used; payloads are synthetic DTO fixtures.
- AI/classification/deal assignment: not used and must remain out of scope.

## Open Questions
- What exact DTO field names should be used for iMessage participant handles and `source_chat_id`?
- What should an empty `messages` array return: `200 OK` with empty results or `400 Bad Request`?
- Should raw headers remain a string map or support repeated header values? Size tests should follow that decision.
- Should `direction` be trusted as client-provided with validation in this phase, or computed server-side later?
- Is an OpenAPI or machine-readable schema endpoint in scope for this feature? If yes, add golden/contract tests for it.

## Review Checkpoint
- Does every acceptance criterion have adequate coverage?
- Are any edge cases missing?
- Is the dependency strategy acceptable?
- Is the bootstrap contract acceptable?

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
