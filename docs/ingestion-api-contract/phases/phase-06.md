# Phase 6: Client Contract Update

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-06.md`

## Goal
Update the local sync client to use the canonical communications ingestion contract and parse per-item results.

## Scope
- Endpoint path change.
- Device bearer token behavior.
- Required `client_message_id` in uploaded messages.
- Forbidden server-controlled field omission.
- Per-item result parsing.
- Call-site updates for the new upload return shape.

## Files

### Modified Files
- `client/internal/api/client.go` - Upload request and response handling.
- `client/internal/api/client_test.go` - Client contract tests.
- `client/internal/localmail/models.go` - Add request fields required by contract.
- `client/internal/sync/run.go` - Adapt to updated `UploadMessages` result type if needed.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs:
  - `client/internal/api/client.go` -> `type UploadResult struct`, item status constants or strings, validation error/warning DTOs.
  - `client/internal/api/client.go` -> change `UploadMessages(messages []localmail.Message)` to return `([]UploadResult, error)` or equivalent test-approved shape.
  - `client/internal/localmail/models.go` -> add `ClientMessageID`, `SourceKind`, `Direction`, source timestamp/timezone, and optional iMessage fields needed by tests.
- Stub behavior may return not-implemented errors only.
- Do not implement endpoint, request body, or parsing behavior during bootstrap.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test ./client/...
```
- Expected red signal: endpoint path mismatch, missing `client_message_id`, missing result parsing, or call-site behavior assertions.
- If failure is import/module missing, stop and correct scaffold only.

## Required Client Tests
- Posts canonical route:
  - Method is `POST`.
  - Path is `/api/communications:batch`.
- Sends device bearer token:
  - `Authorization` header is `Bearer <token>`.
  - Missing token fails before making a request.
- Sends required payload fields:
  - Top-level body contains `messages`.
  - Each message includes `client_message_id`.
  - Server-controlled fields such as `user_id`, `organization_id`, `deal_id`, `conversation_id`, `processing_status`, and AI/classification fields are absent.
- Parses per-item results:
  - `created` includes communication and conversation IDs.
  - `duplicate` includes existing IDs.
  - `invalid` includes field errors.
  - `error` includes item-level error information.
- Request-level non-2xx:
  - Error includes status and response body context.

## Implementation Notes
- Preserve the existing token lookup behavior and error clarity.
- Keep `httptest.NewServer` tests; do not call a real backend.
- Generate or require stable `client_message_id` before upload. The exact source can be local scanner output or API-layer derivation, but tests must pin deterministic behavior.
- Existing sync code can initially log or return item results; checkpoint-specific policy can be refined later.

## Phase Tests and Exit Criteria
- [ ] `go test ./client/...` passes.
- [ ] Client no longer references `/api/email/messages:batch`.
- [ ] Client parses all required item statuses.
- [ ] Client still fails before request when device token is missing.
- [ ] Non-2xx request-level errors remain actionable.

## Handoff Notes
This phase completes the API contract from local sync client to cloud backend. Follow-up work can decide checkpoint policy for `invalid` and `error` item results.
