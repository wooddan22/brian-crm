# QA Codebase Analysis: Authentication

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Requirements: `docs/authentication/requirements.md`
- Output File: `docs/authentication/qa-codebase-analysis.md`

## Testing Stack Summary

### Frameworks
- Unit/Integration: Go standard `testing` package for the `server/` and `client/` modules.
- Backend HTTP tests: Go `net/http/httptest` through `httpapi.NewRouter(Dependencies{...})` with package-local fake services and authenticators.
- Backend service tests: Go standard tests with package-local fake repositories, mailers, session managers, and clocks.
- Backend database integration: Go standard tests under `server/tests/integration` with an `integration` build tag, `github.com/testcontainers/testcontainers-go`, `pgxpool`, and the `pgvector/pgvector:pg16` Postgres image.
- Frontend: React 19 + Vite + TypeScript build verification only. No Vitest, React Testing Library, Jest, MSW, Cypress, or Playwright configuration is currently present.
- End-to-End: No browser E2E framework is configured.
- Static/build checks: `npm run build` runs `tsc -b && vite build`.

### External Dependency Strategy
- [x] Mocking
- [x] In-memory fakes
- [x] Testcontainers
- [ ] External test environment

Existing backend tests prefer hand-written fakes over mocking libraries. Real Postgres behavior is covered with Testcontainers in integration-tagged tests. There is no Cognito, JWKS, SMTP, browser auth, macOS Keychain, or external AWS test environment configured.

### Test Location Convention
- Backend unit tests live next to implementation packages with `_test.go` suffix, for example `server/internal/users/service_test.go` and `server/internal/httpapi/user_routes_test.go`.
- Backend integration tests live under `server/tests/integration` and are guarded by `//go:build integration`.
- Client unit tests live next to implementation packages, for example `client/internal/sync/checkpoint_test.go`.
- Frontend has no test directory or file naming convention yet.

### Shared Utilities
- Service tests define package-local fakes in `server/internal/users/service_test.go`: `fakeRepository`, `recordingMailer`, `recordingSessionManager`, `fakeClock`, and user builders.
- HTTP tests define package-local helpers in `server/internal/httpapi/user_routes_test.go`: `fakeAuth`, `fakeUserService`, `perform`, `assertStatus`, `assertJSONPath`, and JSON body helpers.
- Integration tests define `newPostgresRepository`, migration application helpers, and integration user/invitation builders under `server/tests/integration`.
- There are no shared reusable auth token builders, JWT signers, JWKS servers, Cognito claim fixtures, frontend render helpers, API request mocks, or Keychain/client auth fakes yet.

### Notable Patterns
- The repo is a Go workspace with separate `server` and `client` modules in `go.work`.
- Backend HTTP construction is dependency-injected through `httpapi.Dependencies`, currently including `UserService` and a small `Authenticator` interface.
- User-management service code already uses interfaces for repository, mailer, session revocation, and clock behavior, which gives authentication tests a pattern for fakes and deterministic time.
- HTTP route tests assert JSON encoding, service delegation, auth failure mapping, forbidden behavior, bad JSON handling, and route status codes without starting a network listener.
- Service tests assert authorization rules, normalized email duplicate handling, invitation lifecycle, expiry boundaries, session revocation on disable, and last-super-admin protection.
- Database integration tests apply migrations listed in `server/internal/storage/postgres/schema.go` and test unique normalized email behavior, invitation constraints, hard delete cascade, single-use acceptance, expiry/revocation rejection, and concurrent last-admin protection.
- Frontend code currently uses a preview role toggle and cookie-style `credentials: "include"` API requests. It does not yet send `Authorization: Bearer <token>`, use Amplify Auth, or model signed-out/unprovisioned auth states.
- The API `main` currently wires a fail-closed authenticator and disabled mailer by default. Real Cognito validation, bootstrap admin, and invite email delivery are not implemented yet.

## Current Verification Baseline
- `go test ./server/...` passes.
- `go test ./client/...` passes.
- `go test -tags=integration ./server/tests/integration` passes from the current cache.
- `npm run build` passes when the frontend directory is writable.
- The first sandboxed frontend build failed with `EPERM` because TypeScript could not write `frontend/tsconfig.tsbuildinfo`; this is an environment permission issue, not a code failure.

## Authentication-Relevant Existing Surface
- `server/internal/httpapi/auth.go` defines the current `Authenticator` boundary used by protected user-management routes.
- `server/internal/httpapi/user_routes.go` already denies missing auth for user-management routes and maps service errors to simple JSON error responses.
- `server/internal/users/service.go` has local role and active-state enforcement, invite acceptance, invite expiry, session revocation, and last-super-admin protections that should be preserved while Cognito is added.
- `server/internal/domain/models.go` includes local `User`, `UserRole`, and `Invitation` models, but does not yet include `cognito_sub`, sync device, pairing code, or device token domain types.
- `server/migrations/0002_user_management.sql` includes local profile fields, role, active state, normalized email, and user invitations, but does not yet include Cognito linkage or sync-device tables.
- `server/internal/config/config.go` currently has HTTP, database, Redis, SMTP, and invite URL settings, but no Cognito user pool, issuer, region, client ID, callback/sign-out URLs, dev auth mode, bootstrap admin email, device-token, or pairing-code settings.
- `server/cmd/api/main.go` currently fails closed for human auth and wires user services only when `DATABASE_URL` is present.
- `frontend/src/App.tsx` still exposes the preview role toggle that the authentication requirements explicitly replace.
- `frontend/src/api/users.ts` centralizes API requests and is the likely place to add bearer-token injection once an Amplify/Auth adapter exists.
- `client/internal/api/client.go` posts sync batches without any device token, and `client/internal/sync/run.go` has no pairing or Keychain-backed token flow yet.

## Gaps and Inconsistencies
- There is no JWT/JWKS validation implementation or test fixture. The authentication strategy will need deterministic signed-token tests, invalid-claim cases, and probably a local `httptest` JWKS/issuer fixture instead of any live Cognito dependency.
- There is no Cognito configuration validation. Tests should cover production fail-closed behavior when required Cognito settings are absent and explicit development auth mode when enabled.
- The local `User` model and migrations do not yet support `cognito_sub`; tests will need uniqueness/linking coverage and linked-user email-change rejection.
- Existing invite acceptance accepts an invite token and local profile data only. Requirements add Cognito verified-email matching, Cognito `sub` linking, no password submission, session-storage frontend handling, and structured unprovisioned-account responses.
- `GET /healthz` is public today, but `/schema/domain-summary` and `/api/email/messages:batch` are also public in current route tests. The authentication requirements say non-health human app/API routes must require human auth unless covered by sync-device auth, so route protection tests need to update this baseline.
- The current sync upload endpoint has no device-token authentication and lets message payloads carry ownership-related data through domain models. Tests must prove sync ownership is derived from the validated device token rather than client-submitted `user_id`.
- There are no sync-device, pairing-code, token hashing, revocation, or rotation repository patterns yet.
- There is no frontend test tooling. Auth UI states, Amplify Hosted UI calls, invite callback behavior, protected navigation, user-management visibility, and Sync Devices UI will require adding a frontend test stack or documenting that coverage remains build/manual only.
- There is no browser E2E setup for Hosted UI redirects or callback flows. Full Cognito Hosted UI E2E should remain optional unless a stable local/test Cognito substitute is introduced.
- There is no macOS Keychain abstraction in the client. Device-token storage tests will need a small interface/fake or a platform-specific integration strategy.
- Current error responses are simple `{"error":"..."}` strings. Requirements call for structured account-not-provisioned and clear invite/device errors, so tests should pin the new response contracts before implementation.

## Recommended QA Implications for Test Strategy
- Keep backend Cognito token validation isolated behind a small interface or middleware boundary and test it with local keys, local JWKS responses, and table-driven claim failures.
- Add HTTP middleware/route tests for public health, protected human routes, unprovisioned users, inactive users, role denial, and sync-device-auth exceptions.
- Extend service/domain tests for bootstrap super admin, Cognito `sub` linking, verified-email invite acceptance, email mismatch, linked-email update denial, and local role/active source-of-truth behavior.
- Add repository integration tests for `cognito_sub`, pairing codes, sync devices, hashed device tokens, token revocation/rotation, expiry boundaries, and ownership-derived ingestion.
- Prefer fake clocks and deterministic token/hash generators for expiry, one-time pairing-code exchange, token creation, and rotation tests.
- Add client tests around device-token header injection, pairing-code exchange, owner omission from sync payloads, non-2xx responses, and Keychain abstraction behavior.
- Add Vitest + React Testing Library, plus fetch/Auth adapter fakes, if frontend auth state coverage is required beyond `npm run build`.
- Keep live AWS/Cognito tests out of the default suite; use local deterministic fixtures by default and reserve any live environment checks for explicit manual or CI-secret-backed smoke tests.

## Suggested Commands
```sh
go test ./server/...
go test ./client/...
npm run build
go test -tags=integration ./server/tests/integration
```

## Review Checkpoint
This analysis is ready for review before creating the formal `qa-testing-strategy` artifact.
