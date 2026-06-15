# Phase 4: HTTP API

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Source Feature Overview: `docs/user-management/feature-overview.md`
- This Phase File: `docs/user-management/phases/phase-04.md`

## Objective
Expose user-management behavior through dependency-injected `net/http` routes with server-side authorization and clear JSON error handling.

## Scope
- Add router dependency injection without breaking existing health/schema/email routes.
- Add auth actor boundary for HTTP tests and future real auth integration.
- Add user-management route registration and handlers.
- Add `httptest` coverage for management, invite, accept, self-profile, and denial paths.
- Wire concrete dependencies in `server/cmd/api/main.go` enough for the application to start.

## Files
- `server/internal/httpapi/routes.go`
- `server/internal/httpapi/auth.go`
- `server/internal/httpapi/user_routes.go`
- `server/internal/httpapi/user_routes_test.go`
- `server/internal/users/service.go`
- `server/internal/users/errors.go`
- `server/cmd/api/main.go`
- `server/internal/config/config.go`

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/httpapi/auth.go` -> `type Authenticator interface { Actor(r *http.Request) (domain.User, error) }` or equivalent current-actor interface.
- `server/internal/httpapi/routes.go` -> `type Dependencies struct { UserService UserService; Auth Authenticator }` and `func NewRouter(deps Dependencies) http.Handler`.
- `server/internal/httpapi/user_routes.go` -> registration function plus handlers that decode/authenticate/delegate but may return not-implemented JSON.
- `server/internal/httpapi/user_routes_test.go` -> fake auth and fake user service tests.

Do not add service business logic in handlers. Handlers should only parse, authenticate, call services, and map responses/errors.

## Red-Test Validation
- Run phase tests immediately after bootstrap.
- Command: `go test ./server/internal/httpapi`
- Expected red signal: not-implemented JSON, wrong HTTP status, missing service call, or response-body assertion mismatch.
- If failure is route registration missing, missing import, or application compile failure, stop and correct scaffold only.

## Implementation Tasks
- Preserve existing endpoints:
  - `GET /healthz`
  - `GET /schema/domain-summary`
  - `POST /api/email/messages:batch`
- Add user-management endpoints:
  - `GET /api/users`
  - `POST /api/users`
  - `PATCH /api/users/{id}`
  - `DELETE /api/users/{id}`
  - `POST /api/users/invitations`
  - `POST /api/users/invitations/{id}:resend`
  - `POST /api/users/invitations/{id}:revoke`
  - `POST /api/users/invitations:accept`
  - `GET /api/me`
  - `PATCH /api/me`
- Define HTTP DTOs that expose `email`, `name`, `company`, `phone`, `notes`, `role`, and `active`.
- Decode request JSON with clear bad-request errors.
- Resolve actor through `Authenticator` for protected endpoints.
- Let service enforce authorization; HTTP tests should still prove normal users receive denied responses.
- Map typed errors to statuses:
  - unauthorized auth failure -> `401`
  - forbidden role/action -> `403`
  - validation, duplicate, expired/invalid invite, last-super-admin -> `400` or `409` as appropriate
  - not found -> `404`
  - unexpected errors -> `500`
- Update `server/cmd/api/main.go` to construct dependencies. If real auth/session is not implemented, use explicit placeholder implementations that fail closed for protected routes.
- Add SMTP2GO and invite URL config keys in `server/internal/config/config.go` if not already added by earlier phases.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/httpapi` passes.
- [ ] `go test ./server/...` passes.
- [ ] Super admin list response includes required fields.
- [ ] Direct create user endpoint delegates to service and returns created user JSON.
- [ ] Invite endpoint creates invite and returns useful pending-invite response without exposing token hash.
- [ ] Resend and revoke endpoints delegate correctly.
- [ ] Accept invite endpoint accepts token payload and returns activated user response.
- [ ] Shared update endpoint supports profile fields, role, and active status.
- [ ] Self-profile endpoint allows current actor profile updates.
- [ ] Delete endpoint delegates hard delete.
- [ ] Normal user management attempts receive denial responses.
- [ ] Existing routes remain functional.

## Out of Scope
- React UI.
- Browser E2E.
- Real product login/session storage.
- Live SMTP2GO network tests.

## Handoff Notes
Phase 5 should consume these endpoints through a typed frontend API helper. Do not move authorization decisions into the frontend.
