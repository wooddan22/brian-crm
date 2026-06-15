# Feature Overview: Ingestion API Contract

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Requirements: `docs/ingestion-api-contract/requirements.md`
- Source Testing Strategy: `docs/ingestion-api-contract/testing-strategy.md`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Output File: `docs/ingestion-api-contract/feature-overview.md`

## Summary
This feature replaces the early email-only batch endpoint with a canonical communications ingestion API for the local Wails sync app. The backend will accept batches of Apple Mail and iMessage records, authenticate the sync device, validate each message independently, deduplicate immutable communications, group messages into conversations, preserve timestamp audit metadata, and persist records for later AI processing.

## In Scope
- `POST /api/communications:batch` as the only ingestion endpoint.
- Removal of `POST /api/email/messages:batch`.
- Sync-device bearer authentication and token-derived ownership.
- Per-item `created`, `duplicate`, `invalid`, and `error` results.
- Partial success for valid envelopes.
- Validation for required source identity, forbidden server-controlled fields, enum fields, and per-item size limits.
- Conversations table and required communication-to-conversation link.
- Email and iMessage conversation grouping rules.
- Canonical `occurred_at`, source timestamp metadata, timestamp confidence, and warnings.
- PostgreSQL repository support for dedupe, transactional create, and conversation aggregate updates.
- Client API update to call the canonical route and parse item results.

## Out Of Scope
- AI classification.
- Deal assignment.
- Embeddings.
- Attachment content ingestion.
- Review UI.
- Analytics.
- Cross-user or organization-wide communication visibility.
- Conversation blending views.
- OpenAPI/schema endpoint.
- Production compatibility for the removed email-specific endpoint.

## Key Contracts
- Endpoint: `POST /api/communications:batch`.
- Authentication: sync-device bearer token only.
- Ownership: `user_id` always comes from the authenticated device.
- Batch limit: maximum 100 messages.
- Request body limit: 10 MB.
- Item size limits: 1 MB `body_text`, 2 MB `body_html`, 64 KB raw headers.
- Dedupe key: `(user_id, source_system, source_account, source_message_id)`.
- New communication defaults: `processing_status = pending`, `organization_id = NULL`, non-null `conversation_id`.
- Timestamp confidence values: `exact`, `timezone_inferred`, `server_fallback`.

## Implementation Phases
1. `docs/ingestion-api-contract/phases/phase-01.md` - HTTP Contract Bootstrap.
2. `docs/ingestion-api-contract/phases/phase-02.md` - Ingestion DTOs, Validation, And Timestamps.
3. `docs/ingestion-api-contract/phases/phase-03.md` - Conversation Grouping.
4. `docs/ingestion-api-contract/phases/phase-04.md` - PostgreSQL Schema And Repository.
5. `docs/ingestion-api-contract/phases/phase-05.md` - Batch Service Integration.
6. `docs/ingestion-api-contract/phases/phase-06.md` - Client Contract Update.

## Cross-Phase Rules
- Each phase must start with the allowed bootstrap scaffolding and immediately run its phase tests.
- Red tests must fail for missing behavior or explicit not-implemented errors, not missing imports or files.
- Bootstrap code must not include business logic.
- Do not reintroduce the old `/api/email/messages:batch` route.
- Do not accept client-submitted ownership, grouping, AI, processing, or server identity fields.
- Do not mutate existing immutable communications when duplicates are received.
- Keep item processing independent so item-level failures do not abort valid later items.

## Verification Commands
```sh
go test ./server/...
go test ./client/...
go test -tags=integration ./server/tests/integration
```

Integration tests require Docker/Testcontainers. In restricted sandboxes, Go may also need access to the normal build cache and local test server ports.
