# Implementation Plan: Ingestion API Contract

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Requirements: `docs/ingestion-api-contract/requirements.md`
- Source Testing Strategy: `docs/ingestion-api-contract/testing-strategy.md`
- Output File: `docs/ingestion-api-contract/implementation-plan.md`

## Inputs
- Requirements Document: `docs/ingestion-api-contract/requirements.md`
- Testing Strategy: `docs/ingestion-api-contract/testing-strategy.md`
- Codebase Analysis: `docs/ingestion-api-contract/qa-codebase-analysis.md`

## Architecture Notes
The repository is a Go workspace with separate `server` and `client` modules. Server HTTP routes are registered through `httpapi.NewRouter(Dependencies{...})`, with package-local fakes in route tests. Device-token authentication already exists through `httpapi.DeviceAuthenticator` and must be reused for ingestion ownership. Server business logic should live behind small interfaces, matching existing `users` and `devices` service/repository boundaries.

The current ingestion-like surface is `POST /api/email/messages:batch`, implemented directly in `server/internal/httpapi/routes.go` as a queue-style handler returning `202 Accepted`. This must be replaced by canonical `POST /api/communications:batch`, returning `200 OK` with ordered per-item results for valid envelopes. The client currently posts to the old path and treats any 2xx as success; it must parse item results.

PostgreSQL migrations are listed in `server/internal/storage/postgres/schema.go` and applied by integration tests from `server/tests/integration/postgres_container_test.go`. Existing schema already has `communications` with a user-scoped dedupe uniqueness constraint, but lacks explicit conversations, `conversation_id`, canonical timestamp fields, timestamp confidence, iMessage grouping fields, and user `default_timezone`.

---

## File Manifest

### New Files
- `server/internal/ingestion/types.go` - Public ingestion request, response, validation error, warning, source identity, and service DTOs.
- `server/internal/ingestion/service.go` - Batch service orchestration, in-batch dedupe, partial success, item-level error handling, and repository interfaces.
- `server/internal/ingestion/validation.go` - Required field, forbidden field, enum, supported source system, and per-item size validation.
- `server/internal/ingestion/timestamps.go` - Timestamp resolver, timezone precedence, confidence assignment, and warning generation.
- `server/internal/ingestion/grouping.go` - Conversation grouping resolver for Apple Mail and iMessage plus subject/participant normalization.
- `server/internal/ingestion/validation_test.go` - Validation unit tests from the testing strategy.
- `server/internal/ingestion/timestamps_test.go` - Timestamp resolver unit tests.
- `server/internal/ingestion/grouping_test.go` - Conversation grouping unit tests.
- `server/internal/ingestion/service_test.go` - Batch orchestration, duplicate, partial success, and item persistence error unit tests.
- `server/internal/httpapi/communications_routes.go` - Canonical communication batch HTTP route, request-level validation, body limit, and service delegation.
- `server/internal/httpapi/communications_routes_test.go` - Canonical route, removed old route, device auth, request-level limit, and response schema tests.
- `server/internal/storage/postgres/communication_repository.go` - PostgreSQL communication/conversation repository with transactional create and aggregate update methods.
- `server/tests/integration/communication_repository_test.go` - Migration and repository integration tests for dedupe, idempotency, ownership, timestamp metadata, and atomicity.
- `server/migrations/0005_ingestion_api_contract.sql` - Conversations, communication ingestion metadata, default timezone, constraints, and indexes.

### Modified Files
- `server/internal/domain/models.go` - Add `Conversation`, `Communication.ConversationID`, timestamp confidence, source kind, direction, source chat/participant metadata, and `User.DefaultTimezone`.
- `server/internal/storage/postgres/schema.go` - Register `server/migrations/0005_ingestion_api_contract.sql`.
- `server/internal/storage/postgres/user_repository.go` - Read/write `users.default_timezone` while preserving existing defaults.
- `server/internal/users/service.go` - Preserve default timezone through user create/update flows if domain/service inputs need adjustment.
- `server/internal/users/service_test.go` - Update user assertions for default timezone defaults if affected.
- `server/internal/httpapi/routes.go` - Register `POST /api/communications:batch`, remove `POST /api/email/messages:batch`, and add `IngestionService` to dependencies.
- `server/internal/httpapi/device_routes_test.go` - Replace old email-ingest auth expectations with canonical communications route coverage or move coverage into `communications_routes_test.go`.
- `server/internal/httpapi/user_routes_test.go` - Remove old email batch route as an expected functional route.
- `server/cmd/api/main.go` - Wire Postgres communication repository and ingestion service when database dependencies are available; fail closed otherwise.
- `client/internal/localmail/models.go` - Add client-side fields required by the new contract, including `client_message_id`, `source_kind`, `direction`, timestamp metadata, and iMessage fields as needed.
- `client/internal/api/client.go` - Post to `/api/communications:batch`, include device bearer token, and parse per-item upload results.
- `client/internal/api/client_test.go` - Update endpoint, request body, result parsing, forbidden field omission, and non-2xx tests.
- `client/internal/sync/run.go` - Consume the updated upload result shape if current call sites require it.

---

## Technical Approach

### API Surface
Use one canonical endpoint:

`POST /api/communications:batch`

The route accepts a JSON object with `messages` and optional batch-level `source_timezone`. It requires sync-device bearer authentication and derives `user_id` exclusively from the authenticated `domain.SyncDevice.UserID`. It returns request-level errors only when the whole request cannot be processed: missing/invalid device token, invalid JSON, malformed top-level shape, request body over 10 MB, or more than 100 messages. Valid envelopes return `200 OK` with ordered per-item results.

The old `POST /api/email/messages:batch` route must be removed. It should return `404 Not Found` or `405 Method Not Allowed`, and it must not call ingestion service code.

### HTTP Layer
Add an ingestion service dependency to `httpapi.Dependencies`:

```go
type IngestionService interface {
	IngestBatch(ctx context.Context, owner domain.ID, input ingestion.BatchInput) (ingestion.BatchResult, error)
}
```

`communications_routes.go` should authenticate with `DeviceAuth.Device(r)`, wrap the body reader with a 10 MB limit, decode into an ingestion batch input, validate the top-level envelope, reject batches over 100 messages with `400`, and delegate item processing to the service. Service-level unexpected batch errors should be rare and can return `500`; item errors belong in per-item results.

### Domain Model
Add domain types without putting JSON request details directly into persistence-only structs:
- `Conversation` with `ID`, `UserID`, nullable `OrganizationID`, source grouping fields, normalized subject, participant summary, first/last message timestamps, message count, and timestamps.
- `Communication.ConversationID domain.ID`.
- `Communication.SourceKind`, `Direction`, `OccurredAt`, `SourceOccurredAt`, `SourceTimezone`, and `TimestampConfidence`.
- iMessage source grouping metadata such as source chat ID and normalized participant handle set.
- `User.DefaultTimezone string`, defaulting to empty or a configured fallback if not set.

### Ingestion Service
The service processes items in request order and returns results in the same order. For each item:
1. Echo `client_message_id` and source identity when available.
2. Reject forbidden client-controlled server fields as item-level `invalid`.
3. Validate required fields, source system, source kind, direction, and per-item sizes.
4. Resolve timestamp and collect warnings.
5. Check existing duplicates by `(owner, source_system, source_account, source_message_id)`.
6. Check an in-batch dedupe map for later occurrences after a successful create.
7. Resolve or create a conversation.
8. Persist the communication and conversation aggregate atomically.
9. Convert item-specific repository failures to `error` and continue with later items.

Duplicates must return existing `communication_id` and `conversation_id` without mutating immutable communication fields. A unique constraint race should be handled by looking up the existing row and returning `duplicate` when possible.

### Validation
Validation is item-level after the top-level envelope is accepted. It must produce deterministic `ValidationError{Field, Code, Message}` values. Forbidden fields include `user_id`, `organization_id`, `deal_id`, `conversation_id`, server IDs, `processing_status`, and AI/classification fields. Per-item size limits are 1 MB for `body_text`, 2 MB for `body_html`, and 64 KB for raw headers. Unsupported source systems, missing `client_message_id`, missing source identity, invalid `source_kind`, and invalid `direction` are item-level invalid results.

### Timestamp Resolution
Use a resolver with injectable clock and user timezone lookup. Exact RFC 3339 timestamps with timezone store canonical UTC `occurred_at`, preserve source metadata, set `timestamp_confidence = exact`, and emit no warning. Ambiguous timestamps without timezone resolve by:
1. Per-message `source_timezone`.
2. Batch-level `source_timezone`.
3. User `default_timezone`.
4. Explicit server fallback timezone.

Inferred timestamps set `timestamp_confidence = timezone_inferred` and return a warning. Missing or unusable timestamps use the clock's fallback time, set `timestamp_confidence = server_fallback`, and return a warning.

### Conversation Grouping
Email grouping should prefer safe matches:
- Normalize subject by trimming, lowercasing, removing repeated `Re:`, `Fwd:`, and `FW:` prefixes, and collapsing spaces.
- Use stable source thread ID only when normalized subject matches the thread context.
- Use RFC header chains when subject and participants provide a confident match.
- Create a new conversation on material normalized subject change or low confidence.

iMessage grouping:
- Prefer `(user_id, source_system, source_account, source_chat_id)` within a 48-hour gap from the latest message in the conversation.
- Split when the gap exceeds 48 hours.
- If source chat ID is missing, use normalized participant handle set plus the same gap rule.
- Do not split solely because group participants changed when source chat ID and gap still match.

### PostgreSQL Schema And Repository
Add a migration that:
- Adds `users.default_timezone`.
- Creates `conversations` with user scope, nullable organization, source grouping fields, normalized subject, participant summary JSON, first/last timestamps, message count, and timestamps.
- Adds non-null `communications.conversation_id` once existing rows are handled. In this development project, either backfill existing rows into generated conversations in the migration or use a staged nullable-add/backfill/set-not-null sequence.
- Adds canonical `occurred_at`, `source_occurred_at`, `source_timezone`, `timestamp_confidence`, `source_kind`, `direction`, iMessage source chat ID, and participant handle-set metadata.
- Preserves `organization_id = NULL` for ingestion-created records.
- Adds indexes for conversation lookup paths and communication ordering.

The repository should expose methods for duplicate lookup and transactional creation with conversation aggregate update. Tests should cover rollback when an injected failure occurs after insert but before aggregate update.

### Client
Update `Client.UploadMessages` to call `/api/communications:batch` with the device bearer token and return parsed per-item results. Local mail payloads must include `client_message_id` and omit ownership, grouping, AI, and server-controlled fields. Existing sync call sites can initially treat request-level errors as fatal and expose item results for checkpoint/retry decisions.

---

## Phases

### Phase 1: HTTP Contract Bootstrap
Scope: canonical route, removed old route, request-level authentication and envelope behavior, and fake service delegation.

Bootstrap Step (Allowed Scaffolding):
- Create `server/internal/ingestion/types.go` with `BatchInput`, `BatchResult`, `ItemResult`, `ItemStatus`, `ValidationError`, and `Warning` types only.
- Create `server/internal/ingestion/service.go` with the `Service` interface only.
- Create `server/internal/httpapi/communications_routes.go` with a registered handler that authenticates, decodes, and returns explicit not-implemented or fake-service results.
- Add `IngestionService ingestion.Service` to `httpapi.Dependencies`.
- No business logic permitted in bootstrap beyond route registration and dependency plumbing.

Red-Test Validation:
- [ ] Run `go test ./server/internal/httpapi`.
- [ ] Confirm failures are behavior-focused: wrong status, missing result schema, old route still available, missing auth behavior, or limit handling missing.
- [ ] Import/module failures must be fixed by scaffold only.

Exit Criteria:
- [ ] `server/internal/httpapi/communications_routes_test.go` covers canonical `200 OK` response with ordered results.
- [ ] Old `/api/email/messages:batch` route is unavailable.
- [ ] Missing or invalid device token returns request-level `401` and does not call the service.
- [ ] Invalid JSON and malformed top-level shapes return request-level `400`.
- [ ] More than 100 messages returns request-level `400`.
- [ ] Body over 10 MB returns request-level `413`.

### Phase 2: Ingestion DTOs, Validation, And Timestamps
Scope: item DTOs, structured validation errors, forbidden fields, size limits, source enums, and timestamp resolution.

Bootstrap Step (Allowed Scaffolding):
- Create `server/internal/ingestion/validation.go` with validation constants and `ValidateMessage(raw RawMessage) []ValidationError`.
- Create `server/internal/ingestion/timestamps.go` with `ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error)`.
- Add domain enum/types needed by tests in `server/internal/domain/models.go`.
- No validation or timestamp business logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/ingestion`.
- [ ] Confirm failures are assertion mismatches or not-implemented errors, not missing symbols.

Exit Criteria:
- [ ] Forbidden client-controlled fields return item-level `invalid` field errors.
- [ ] Required identity fields, source systems, `source_kind`, and `direction` are validated.
- [ ] Per-item text, HTML, and raw-header size limits return item-level errors.
- [ ] Exact timestamps store canonical `occurred_at` with `timestamp_confidence = exact`.
- [ ] Ambiguous timestamps use per-message, batch, user default, then server fallback timezone.
- [ ] Missing source timestamps are accepted with `server_fallback` confidence and warnings.

### Phase 3: Conversation Grouping
Scope: grouping resolver behavior independent of PostgreSQL.

Bootstrap Step (Allowed Scaffolding):
- Create `server/internal/ingestion/grouping.go` with `ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error)`, `NormalizeEmailSubject(subject string) string`, and participant normalization signatures.
- Add repository interfaces needed by grouping tests.
- No grouping business logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/ingestion -run 'Grouping|Email|IMessage|Subject'`.
- [ ] Confirm failures are grouping decision mismatches or not-implemented errors.

Exit Criteria:
- [ ] Email stable thread plus matching normalized subject attaches to existing conversation.
- [ ] Email material subject change creates a new conversation even with header references.
- [ ] Email header fallback groups confident matches.
- [ ] Low-confidence email creates a new conversation.
- [ ] iMessage source chat groups within 48 hours and splits after the threshold.
- [ ] iMessage participant fallback groups without chat ID.
- [ ] iMessage participant changes do not split when source chat and gap still match.

### Phase 4: PostgreSQL Schema And Repository
Scope: migrations, domain persistence mapping, repository methods, and integration tests.

Bootstrap Step (Allowed Scaffolding):
- Add `server/migrations/0005_ingestion_api_contract.sql` with syntactically valid but behavior-free schema changes needed for imports/tests.
- Register the migration in `server/internal/storage/postgres/schema.go`.
- Create `server/internal/storage/postgres/communication_repository.go` with `NewCommunicationRepository`, duplicate lookup, and transactional create method signatures.
- No repository business logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test -tags=integration ./server/tests/integration`.
- [ ] Confirm failures are missing persistence behavior, constraint failures, assertion mismatches, or not-implemented errors.

Exit Criteria:
- [ ] Migrations apply cleanly through `storage/postgres.MigrationFiles`.
- [ ] Created communications and conversations use token-derived `user_id`, `organization_id IS NULL`, `processing_status = pending`, and non-null `conversation_id`.
- [ ] Existing duplicates return existing IDs and do not mutate immutable fields.
- [ ] User-scoped uniqueness allows the same source identity for different users.
- [ ] Timestamp metadata persists and reads back correctly.
- [ ] Communication insert and conversation aggregate update are atomic, including rollback on injected failure.
- [ ] Conversation participant summary, first/last message timestamps, message count, and updated timestamp update consistently.

### Phase 5: Batch Service Integration
Scope: end-to-end server ingestion behavior across validation, timestamping, dedupe, grouping, and repository writes.

Bootstrap Step (Allowed Scaffolding):
- Expand `server/internal/ingestion/service.go` with constructor and dependency interfaces for repository, grouping, timestamp resolver, user timezone lookup, clock, and ID generation.
- Add fail-closed wiring placeholders in `server/cmd/api/main.go`.
- No batch processing business logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/ingestion ./server/internal/httpapi`.
- [ ] Run targeted integration tests if Phase 4 is complete: `go test -tags=integration ./server/tests/integration`.
- [ ] Confirm failures are behavior-focused around duplicate, partial success, persistence error, or service wiring outcomes.

Exit Criteria:
- [ ] Duplicate inside the same batch returns `duplicate` for later occurrences after first create.
- [ ] Existing duplicate returns existing `communication_id` and `conversation_id`.
- [ ] Mixed valid, duplicate, and invalid batches return `200 OK` with ordered per-item results.
- [ ] Item-level persistence error returns `error` and independent later items still commit.
- [ ] Created items set pending processing status and include IDs/warnings as required.
- [ ] Server command wiring constructs device auth, ingestion service, and repositories when database config is present.

### Phase 6: Client Contract Update
Scope: local sync client request path, payload shape, bearer token use, result parsing, and call-site adaptation.

Bootstrap Step (Allowed Scaffolding):
- Add client result DTOs in `client/internal/api/client.go`.
- Change `UploadMessages` signature to return `([]UploadResult, error)` or an equivalent result type agreed by the tests.
- Add fields to `client/internal/localmail.Message` only as needed to compile tests.
- No request/response behavior logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./client/...`.
- [ ] Confirm failures are endpoint, body shape, result parsing, or call-site assertion failures.

Exit Criteria:
- [ ] Client posts to `/api/communications:batch`.
- [ ] Client sends `Authorization: Bearer <device-token>`.
- [ ] Each uploaded message includes `client_message_id`.
- [ ] Client omits forbidden server-controlled fields.
- [ ] Client parses `created`, `duplicate`, `invalid`, and `error` item results.
- [ ] Missing token fails before making a request.
- [ ] Non-2xx request-level errors remain clear and include status/body context.

---

## Risks and Open Questions
- Empty batch behavior is not explicit in requirements. This plan pins it as `200 OK` with `results: []`.
- Raw headers are represented as `map[string]string` for this phase. Repeated header values remain out of scope unless requirements change.
- `direction` is accepted from the client with validation in this phase; server-side computation can be added later.
- No OpenAPI or machine-readable schema endpoint is included in this implementation plan.
- Adding `communications.conversation_id NOT NULL` requires careful migration sequencing if local development data already exists. The migration should backfill existing rows or use staged constraints.
- Conversation grouping intentionally prefers new conversations over risky merges. This may create more conversations than desired until later AI triage or blending features exist.
- Body-size tests should generate payloads in test code rather than checked-in fixtures.
- Integration tests require Testcontainers and may fail in restricted environments without Docker or local port binding.

## Status
[x] Draft  [x] Reviewed  [x] Approved
