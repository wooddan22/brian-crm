# Phase 1: HTTP Contract Bootstrap

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-01.md`

## Goal
Replace the email-only batch route with the canonical communications route at the HTTP contract boundary. This phase uses a fake ingestion service and does not implement ingestion business logic.

## Scope
- Add `POST /api/communications:batch`.
- Remove `POST /api/email/messages:batch`.
- Require sync-device bearer authentication.
- Enforce request-level invalid JSON, top-level shape, batch-size, and body-size behavior.
- Return `200 OK` with ordered per-item results from a fake service for valid envelopes.

## Files

### New Files
- `server/internal/ingestion/types.go` - Minimal DTOs used by route tests and fake service.
- `server/internal/ingestion/service.go` - `Service` interface.
- `server/internal/httpapi/communications_routes.go` - Canonical route handler.
- `server/internal/httpapi/communications_routes_test.go` - HTTP contract tests.

### Modified Files
- `server/internal/httpapi/routes.go` - Register communications route, remove email route, add dependency.
- `server/internal/httpapi/device_routes_test.go` - Remove old email route auth assertion or point it at communications route.
- `server/internal/httpapi/user_routes_test.go` - Stop expecting old email route as available.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs:
  - `server/internal/ingestion/types.go` -> `type BatchInput struct`, `type BatchResult struct`, `type ItemResult struct`, `type ItemStatus string`, `type ValidationError struct`, `type Warning struct`.
  - `server/internal/ingestion/service.go` -> `type Service interface { IngestBatch(ctx context.Context, owner domain.ID, input BatchInput) (BatchResult, error) }`.
  - `server/internal/httpapi/communications_routes.go` -> route registration and handler skeleton.
  - `server/internal/httpapi/routes.go` -> `IngestionService ingestion.Service` dependency and canonical route registration.
- Do not add ingestion validation, dedupe, grouping, persistence, timestamp logic, or item processing in bootstrap code.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test ./server/internal/httpapi
```
- Expected red signal: assertion mismatches such as `404 Not Found` for the canonical route, `202 Accepted` from the old route, missing `results`, wrong auth behavior, or wrong limit status.
- If failure is import/module missing, stop and correct scaffold only.

## Required Tests
- `TestCommunicationsBatchReturnsPerItemResults`
  - Valid bearer token and fake service result returns `200 OK`.
  - Response includes `results[0].client_message_id`, `status`, `communication_id`, and `conversation_id`.
  - Fake service receives owner from token-derived device.
- `TestEmailSpecificBatchRouteIsRemoved`
  - `POST /api/email/messages:batch` returns `404` or `405`.
  - Fake ingestion service is not called.
- `TestCommunicationsBatchRequiresDeviceToken`
  - Missing or invalid bearer token returns `401`.
  - Ingestion service is not called.
- `TestCommunicationsBatchRejectsInvalidJSON`
  - Invalid JSON returns request-level `400`.
- `TestCommunicationsBatchRejectsMalformedEnvelope`
  - Missing `messages` or non-array `messages` returns request-level `400`.
- `TestCommunicationsBatchRejectsTooManyMessages`
  - 101 messages returns request-level `400`.
  - Ingestion service is not called.
- `TestCommunicationsBatchRejectsBodyOverLimit`
  - Body exceeding 10 MB returns `413`.
  - Ingestion service is not called.

## Implementation Notes
- Use existing `DeviceAuthenticator` and `writeDeviceAuthError`.
- Use `http.MaxBytesReader` or equivalent for the 10 MB body cap.
- Decode the top-level envelope in the HTTP layer so batch-size and malformed-envelope errors remain request-level.
- Keep item-level validation out of this phase.
- Valid envelope response should directly serialize the fake service's `BatchResult`.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/httpapi` passes.
- [ ] Canonical communications route is available.
- [ ] Old email route is unavailable.
- [ ] Device auth derives owner and blocks unauthenticated requests.
- [ ] Request-level errors never call the ingestion service.
- [ ] Valid envelopes return `200 OK` with ordered per-item result shape.

## Handoff Notes
Later phases will replace fake-service behavior with validation, grouping, timestamping, dedupe, and repository-backed persistence. Do not add those behaviors here.
