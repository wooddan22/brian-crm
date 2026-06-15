# Phase 4: PostgreSQL Schema And Repository

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-04.md`

## Goal
Add durable storage for conversations and ingestion metadata, then prove repository behavior against real PostgreSQL migrations.

## Scope
- User default timezone column.
- Conversations table.
- Required communication-to-conversation link.
- Communication canonical timestamp and audit metadata.
- Communication source kind, direction, iMessage grouping metadata.
- Repository duplicate lookup.
- Transactional create with conversation aggregate update.
- Integration tests for constraints, idempotency, ownership, and rollback.

## Files

### New Files
- `server/migrations/0005_ingestion_api_contract.sql` - Schema changes.
- `server/internal/storage/postgres/communication_repository.go` - Communication/conversation repository.
- `server/tests/integration/communication_repository_test.go` - Integration tests.

### Modified Files
- `server/internal/storage/postgres/schema.go` - Register migration.
- `server/internal/domain/models.go` - Add persistence fields and `Conversation`.
- `server/internal/storage/postgres/user_repository.go` - Include `default_timezone` in scans and writes.
- `server/internal/users/service.go` - Preserve default timezone if user writes touch the field.
- `server/internal/users/service_test.go` - Update expected user defaults if needed.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs:
  - `server/migrations/0005_ingestion_api_contract.sql` -> syntactically valid schema migration with required tables/columns.
  - `server/internal/storage/postgres/schema.go` -> add migration path to `MigrationFiles`.
  - `server/internal/storage/postgres/communication_repository.go` -> `NewCommunicationRepository`, duplicate lookup method, and transactional create method signatures.
- Do not add repository business logic during bootstrap beyond constructors returning the repository struct.
- Migration DDL is allowed in bootstrap because tests must compile and migrations must apply before repository behavior can fail meaningfully.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test -tags=integration ./server/tests/integration
```
- Expected red signal: repository not-implemented errors, persistence assertion failures, missing constraints, or aggregate mismatch.
- If failure is import/module missing, stop and correct scaffold only.

## Required Migration Shape
- Add `users.default_timezone text NOT NULL DEFAULT ''`.
- Create `conversations` with:
  - `id uuid PRIMARY KEY`
  - `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`
  - `organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL`
  - source grouping fields for system/account/thread/chat/fallback key
  - `normalized_subject text NOT NULL DEFAULT ''`
  - participant summary JSON
  - `first_message_at timestamptz`
  - `last_message_at timestamptz`
  - `message_count integer NOT NULL DEFAULT 0`
  - `created_at timestamptz NOT NULL DEFAULT now()`
  - `updated_at timestamptz NOT NULL DEFAULT now()`
- Add to `communications`:
  - `conversation_id uuid REFERENCES conversations(id)`
  - `source_kind text`
  - `direction text`
  - `occurred_at timestamptz`
  - `source_occurred_at text`
  - `source_timezone text`
  - `timestamp_confidence text`
  - `source_chat_id text`
  - `participant_handles_json jsonb`
- Backfill existing local development communications into conversations or use staged nullable/backfill/set-not-null migration.
- End state: `communications.conversation_id`, `occurred_at`, `source_kind`, `direction`, and `timestamp_confidence` are non-null for new persisted ingestion records.

## Required Repository Tests
- Created communication and conversation are scoped to token-derived user.
- Ingestion-created communication and conversation have `organization_id IS NULL`.
- Created communication has `processing_status = pending`.
- Created communication has non-null `conversation_id`.
- Duplicate lookup by `(user_id, source_system, source_account, source_message_id)` returns existing communication and conversation IDs.
- Duplicate from another user is not treated as current user's duplicate.
- Immutable fields are not mutated on duplicate handling.
- Timestamp metadata persists and reads back.
- Conversation aggregate update changes participant summary, first/last timestamps, message count, and updated timestamp.
- Injected failure after communication insert rolls back both insert and aggregate update.

## Implementation Notes
- Follow existing repository style in `server/internal/storage/postgres`.
- Use `pgxpool.Pool` and explicit transactions.
- Reuse `mapPostgresError` and `rollback` helpers if available.
- Keep JSON fields marshaled deterministically in tests.
- Handle unique constraint races by allowing the service/repository to re-query duplicates.

## Phase Tests and Exit Criteria
- [ ] `go test -tags=integration ./server/tests/integration` passes.
- [ ] Migrations apply in declared order.
- [ ] Repository enforces user-scoped dedupe and idempotency.
- [ ] Conversation assignment and aggregate updates are atomic.
- [ ] Timestamp and ownership metadata persist as required.

## Handoff Notes
Phase 5 will consume this repository from the ingestion service. Avoid adding service-level validation or grouping orchestration in this phase.
