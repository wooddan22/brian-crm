# QA Codebase Analysis: Ingestion API Contract

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Requirements: `docs/ingestion-api-contract/requirements.md`
- Output File: `docs/ingestion-api-contract/qa-codebase-analysis.md`
- Requirements Status Observed: Draft

## Testing Stack Summary

### Frameworks
- Unit/Integration: Go standard `testing` package for the `server/` and `client/` modules.
- Backend HTTP tests: Go `net/http/httptest` through `httpapi.NewRouter(Dependencies{...})`, package-local fake services, fake authenticators, and JSON response helpers.
- Backend service tests: Go standard tests with package-local in-memory fake repositories, deterministic token generators, hashers, clocks, mailers, and session managers.
- Backend database integration: Go standard tests under `server/tests/integration` with an `integration` build tag, `github.com/testcontainers/testcontainers-go`, `pgxpool`, migrations from `server/internal/storage/postgres/schema.go`, and the `pgvector/pgvector:pg16` Postgres image.
- Client tests: Go standard tests using `httptest.NewServer`, fake device token stores, temp directories, and direct request/body assertions.
- Frontend unit tests: Vitest 2 + React Testing Library + jsdom, configured through `frontend/vite.config.ts`.
- End-to-End: No browser E2E framework is configured.
- Static/build checks: `frontend` uses `npm run build` for `tsc -b && vite build`.

### External Dependency Strategy
- [x] Mocking
- [x] In-memory fakes
- [x] Testcontainers
- [ ] External test environment

Existing tests prefer hand-written fakes and local deterministic fixtures over mocking libraries. Real Postgres behavior is covered with Testcontainers in integration-tagged tests. No live Cognito, AWS, SMTP, Apple Mail, iMessage, Wails, browser E2E, or external test environment is currently part of the default verification path.

### Test Location Convention
- Backend unit tests live next to implementation packages with `_test.go` suffix, for example `server/internal/httpapi/device_routes_test.go`, `server/internal/devices/service_test.go`, and `server/internal/auth/service_test.go`.
- Backend integration tests live under `server/tests/integration` and are guarded by `//go:build integration`.
- Client unit tests live next to implementation packages, for example `client/internal/api/client_test.go` and `client/internal/sync/checkpoint_test.go`.
- Frontend tests live next to feature/auth files with `.test.tsx` suffix, for example `frontend/src/auth/AuthProvider.test.tsx` and `frontend/src/components/sync-devices/SyncDevicesView.test.tsx`.

### Shared Utilities
- HTTP tests use package-local helpers from `server/internal/httpapi/user_routes_test.go` and related files: `perform`, `performWithHeader`, `assertStatus`, `assertJSONPath`, `bodyHasKey`, `fakeAuth`, `fakeUserService`, and fake invite/device services.
- Device service tests use package-local fake repositories plus deterministic `sequenceGenerator`, `prefixHasher`, and clock implementations.
- Auth tests use deterministic Cognito claim payloads and fake token verifier functions.
- Integration tests use `newPostgresRepository`, `applyMigrations`, `fixedIntegrationTime`, integration user/invite builders, and Testcontainers Postgres setup under `server/tests/integration`.
- Client tests use package-local fake token stores and `httptest.NewServer`.
- Frontend tests use local `fakeAuth`, `renderWithAuth` or `renderApp`, global `fetch` stubs, and Testing Library queries.

### Notable Patterns
- The repo is a Go workspace with separate `server` and `client` modules in `go.work`.
- Backend HTTP construction is dependency-injected through `httpapi.Dependencies`, currently including human auth, invite auth, sync-device service/auth, and user service dependencies.
- Backend route tests generally pin status codes, response JSON shape, bad JSON handling, auth behavior, and service delegation without starting the production server.
- Backend service tests keep time, tokens, hashing, persistence, and external actions behind small interfaces so expiry, idempotency, and authorization behavior can be deterministic.
- Database tests apply migrations exactly from `storage/postgres.MigrationFiles`, which is the right pattern for ingestion schema changes.
- Integration tests already verify user, auth, and sync-device repository behavior against real Postgres constraints and transactions.
- Client upload tests currently assert bearer device-token use, omission of `user_id`, clear non-2xx errors, and missing-token short-circuit behavior.
- Frontend tests are present for auth and sync-device management, but ingestion is primarily backend/client/API contract surface in this phase.

## Current Verification Baseline
- `go test ./server/...` passes when allowed to use the normal Go build cache.
- `go test ./client/...` passes when allowed to bind local `httptest` ports.
- `npm run test -- --run` passes in `frontend` with 14 tests.
- `npm run build` passes in `frontend`.
- `go test -tags=integration ./server/tests/integration` passes with Testcontainers Postgres.
- Sandboxed Go runs may fail before code execution because the sandbox blocks writes to `~/Library/Caches/go-build` and local test server ports.

## Ingestion-Relevant Existing Surface
- `server/internal/httpapi/routes.go` currently registers `POST /api/email/messages:batch` and returns `202 Accepted` with a queued count. The new requirements require canonical `POST /api/communications:batch`, `200 OK` for processable envelopes, per-item results, and removal of the email-specific endpoint.
- `server/internal/httpapi/device_routes_test.go` currently proves the old email batch route requires device-token auth when `DeviceAuth` is configured and derives `owner_user_id` from the token device.
- `server/internal/httpapi/user_routes_test.go` still includes the old email batch route as an existing functional route. This baseline must be updated for the removal requirement.
- `client/internal/api/client.go` currently uploads to `/api/email/messages:batch` and treats any 2xx response as success without parsing item-level results. The new contract requires client changes to the endpoint and probably response handling for `created`, `duplicate`, `invalid`, and `error`.
- `client/internal/api/client_test.go` currently asserts bearer device-token upload, no `user_id` in payload, and non-2xx error reporting. Those tests are good starting points but should be adapted to the canonical communications route and result schema.
- `server/migrations/0001_initial.sql` already has a `communications` table with dedupe uniqueness on `(user_id, source_system, source_account, source_message_id)` and `processing_status = pending`, but it does not have conversations, `conversation_id`, canonical `occurred_at`, source timestamp audit metadata, timestamp confidence, iMessage fields, or user default timezone.
- `server/internal/domain/models.go` has `Communication`, `MessageAddress`, and processing status domain types, but no conversation model, ingestion request/result DTOs, timestamp confidence enum, source kind/direction fields, warning/error DTOs, or grouping metadata.
- There is no `server/internal/storage/postgres` communication repository yet. Current Postgres storage is limited to auth, devices, and users.
- Device-token auth and repository support exist and are tested, so ownership tests should use the current sync-device auth boundary instead of inventing a parallel auth path.

## Gaps and Inconsistencies
- No ingestion service layer exists yet for validation, dedupe, partial success, conversation grouping, timestamp inference, item transaction boundaries, or item-level persistence error handling.
- No repository integration tests exist for communications. The requirements explicitly need real Postgres coverage for dedupe constraints, conversation assignment, timestamp metadata, scoped persistence, idempotency, and atomic conversation aggregate updates.
- The current route returns `202 Accepted` and a queue-style response. The contract requires `200 OK` with ordered per-item results for valid envelopes and request-level errors only for failures that block the whole request.
- The old `/api/email/messages:batch` route is still present in server and client code and in existing tests. The new strategy must include a negative route test proving it is unavailable.
- Current communications schema has `sent_at` and `received_at`, but no canonical ordering timestamp or confidence/audit fields. Timestamp behavior will need unit tests and migration integration tests.
- Current communications schema stores email-centric fields and does not model iMessage source chat IDs, source kind, direction, or participant handle-set fallback data.
- There is no body-size or per-item-size test helper today. Request-level 10 MB and item-level 1 MB/2 MB/64 KB limits will need targeted HTTP tests without huge checked-in fixtures.
- There is no established OpenAPI/schema contract testing pattern. If the optional schema endpoint question is resolved in scope, the strategy should add contract fixture or golden response tests.
- Current client tests do not parse batch response results or update checkpoints based on created/duplicate/invalid/error statuses.
- No tests currently simulate item-specific persistence failures while allowing other batch items to commit. This likely requires service-level fake repository failures and at least one integration-level transaction-boundary test.

## Recommended QA Implications for Test Strategy
- Add backend HTTP route tests first for the canonical path, missing/invalid device token, invalid JSON, malformed top-level body, batch-size limit, request body-size limit, removed old endpoint, `200 OK` valid envelope behavior, and ordered per-item response schema.
- Add ingestion service unit tests with hand-written fakes for required-field validation, forbidden client-controlled fields, accepted source systems, source identity echoing, duplicate-in-batch behavior, partial success, item-level persistence errors, and deterministic validation errors.
- Add timestamp unit tests around exact RFC 3339 timestamps, per-message timezone inference, batch timezone inference, user default timezone inference, server fallback, invalid IANA zones, missing timestamps, and warning generation.
- Add conversation grouping unit tests for email subject normalization, source thread ID matching, RFC header fallback, material subject changes, low-confidence new conversation behavior, iMessage source chat grouping, 48-hour gap splits, and participant-handle fallback.
- Add Postgres integration tests for the new migrations and repository: unique dedupe key, idempotent duplicate lookup, `organization_id IS NULL`, non-null `conversation_id`, `processing_status = pending`, timestamp metadata persistence, user-scope isolation, conversation aggregate updates, and per-item atomicity.
- Reuse existing sync-device auth fakes and integration setup to prove token-derived `user_id` is the only ownership source.
- Update client tests to post to `/api/communications:batch`, include `client_message_id`, send the device bearer token, omit forbidden ownership/grouping/AI fields, parse per-item results, and handle duplicate/invalid/error statuses deterministically for retry/checkpoint behavior.
- Keep frontend coverage minimal unless a sync UI change enters scope; the ingestion API contract can be covered primarily through backend and client tests.

## Suggested Commands
```sh
go test ./server/...
go test ./client/...
cd frontend && npm run test -- --run
cd frontend && npm run build
go test -tags=integration ./server/tests/integration
```

## Review Checkpoint
This analysis is ready for review before creating the formal `qa-testing-strategy` artifact.
