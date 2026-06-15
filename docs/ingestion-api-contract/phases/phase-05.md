# Phase 5: Batch Service Integration

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-05.md`

## Goal
Wire validation, timestamp resolution, duplicate detection, grouping, and repository persistence into a complete server-side ingestion service.

## Scope
- Batch processing in request order.
- In-batch duplicate handling.
- Existing duplicate handling.
- Partial success.
- Item-level persistence error isolation.
- Created/duplicate/invalid/error result generation.
- Server command wiring.

## Files

### New Files
- None expected if prior phases created the planned files.

### Modified Files
- `server/internal/ingestion/service.go` - Implement batch orchestration.
- `server/internal/ingestion/service_test.go` - Add/complete service tests.
- `server/internal/httpapi/communications_routes_test.go` - Expand route tests for mixed result propagation if needed.
- `server/cmd/api/main.go` - Wire communication repository and ingestion service.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs if not already present:
  - `server/internal/ingestion/service.go` -> `NewService(...)`.
  - `server/internal/ingestion/service.go` -> repository, grouping, timestamp, user timezone, clock, and ID generator interfaces.
  - `server/cmd/api/main.go` -> fail-closed placeholder for ingestion service when dependencies are missing.
- Stub methods may return not-implemented errors only.
- Do not add batch processing business logic during bootstrap.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test ./server/internal/ingestion ./server/internal/httpapi
go test -tags=integration ./server/tests/integration
```
- Expected red signal: duplicate, partial success, persistence error, or wiring assertions fail with not-implemented or wrong-result behavior.
- If failure is import/module missing, stop and correct scaffold only.

## Required Service Tests
- Duplicate inside same batch:
  - First valid item is `created`.
  - Later item with same source identity is `duplicate`.
  - Both reference same communication and conversation IDs.
  - Repository create is called once.
- Existing duplicate:
  - Result is `duplicate`.
  - Existing IDs are returned.
  - Immutable fields are not updated.
- Partial success:
  - Valid, duplicate, and invalid items return ordered per-item results.
  - Valid item persists.
  - Invalid item does not persist.
- Item-level persistence error:
  - Failing item returns `error`.
  - Independent later valid item still creates.
  - Batch does not become request-level `500`.
- Created item response:
  - Includes `client_message_id`, status, source identity, `communication_id`, `conversation_id`, and timestamp warnings when applicable.

## Implementation Flow
For each item:
1. Start a result with request order, `client_message_id` when available, and source identity when available.
2. Run item validation.
3. If invalid, append `invalid` result and continue.
4. Resolve timestamp and collect warnings.
5. Build a validated message with token-derived owner.
6. Check existing duplicate in repository.
7. Check in-batch dedupe map for prior successful create.
8. Resolve conversation.
9. Persist communication and conversation aggregate in one repository transaction.
10. Record successful source identity in the in-batch dedupe map.
11. Convert item-specific repository errors to item status `error`.

## Server Wiring
- When `cfg.DatabaseURL` is configured:
  - Construct `postgres.NewCommunicationRepository(db)`.
  - Reuse device auth service for `DeviceAuth`.
  - Construct ingestion service with repository, grouping resolver, timestamp resolver, clock, and ID generator.
  - Assign it to `httpapi.Dependencies.IngestionService`.
- When unavailable:
  - Fail closed with clear request-level server error for valid authenticated ingestion requests.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/ingestion ./server/internal/httpapi` passes.
- [ ] `go test -tags=integration ./server/tests/integration` passes when Docker/Testcontainers is available.
- [ ] Batch service preserves result order.
- [ ] Valid item commits are independent across item-level failures.
- [ ] Duplicates never mutate immutable existing communications.
- [ ] HTTP route surfaces service item results as `200 OK` for valid envelopes.
- [ ] Production server wiring includes ingestion service dependencies.

## Handoff Notes
Phase 6 updates the client to use this server contract. Do not change client behavior in this phase unless required to keep existing server tests compiling.
