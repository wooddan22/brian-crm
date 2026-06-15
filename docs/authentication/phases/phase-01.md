# Phase 1: Auth Foundation, Config, And Persistence

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-01.md`

## Goal
Create the backend foundation for Cognito human authentication without implementing invite acceptance or device-token flows. This phase must establish fail-closed config, Cognito claim validation, local linked-user lookup, inactive/unprovisioned denial, one-time bootstrap super-admin creation, and persistence support for `users.cognito_sub`.

## In Scope
- Server config fields and validation for Cognito, explicit dev auth, and bootstrap email.
- `server/internal/auth` package with claims, validator, service, errors, repository interface, and bootstrap logic.
- `users.cognito_sub` domain and database support.
- Auth repository methods for linked-user lookup and bootstrap transaction.
- HTTP authenticator implementation that extracts human bearer tokens and returns local `domain.User`.
- `/api/me` behavior for valid linked users and structured account-not-provisioned responses.
- Public `GET /healthz` preservation and protected human route denial when no bearer token is present.

## Out Of Scope
- Invite acceptance linking with Cognito.
- Device pairing, device tokens, sync-device routes, and sync ingest owner stamping.
- Frontend Amplify integration.
- Mac sync client changes.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/config/config.go`
  - Add Cognito/dev-auth/bootstrap fields to `Config`.
  - Add `func (c Config) ValidateAuth() error` returning a sentinel not-implemented/config error until behavior is implemented.
- `server/internal/domain/models.go`
  - Add `CognitoSub string` to `domain.User`.
- `server/internal/auth/claims.go`
  - `type Claims struct { Subject string; Email string; EmailVerified bool; TokenUse string; Issuer string; Audience string; ExpiresAt time.Time }`.
- `server/internal/auth/cognito.go`
  - `type Validator interface { ValidateIDToken(ctx context.Context, raw string) (Claims, error) }`.
  - Placeholder concrete validator constructor may return not implemented.
- `server/internal/auth/repository.go`
  - Repository interface with `FindUserByCognitoSub`, `FindUserByEmail`, `CountActiveSuperAdmins`, and `BootstrapSuperAdminIfNone`.
- `server/internal/auth/service.go`
  - `type Service struct { ... }`.
  - `func (s *Service) AuthenticateHuman(ctx context.Context, rawToken string) (domain.User, error)` returning not implemented.
- `server/internal/auth/bootstrap.go`
  - `func (s *Service) BootstrapIfAllowed(ctx context.Context, claims Claims) (domain.User, error)` returning not implemented.
- `server/internal/auth/errors.go`
  - Sentinel errors for unauthorized, invalid token, account not provisioned, invalid config, and not implemented.
- `server/internal/storage/postgres/auth_repository.go`
  - Methods on the existing Postgres repository type with signatures needed by `auth.Repository`, returning not implemented if necessary.
- `server/migrations/0003_authentication.sql`
  - Additive DDL for `users.cognito_sub` and partial unique index.
- `server/internal/storage/postgres/schema.go`
  - Include `server/migrations/0003_authentication.sql` in `MigrationFiles`.
- `server/internal/httpapi/auth_routes_test.go`
  - Tests may reference the new authenticator behavior.

Do not add business logic in bootstrap code. No claim validation, user lookup, bootstrap creation, or repository transaction behavior should be implemented before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./server/internal/config ./server/internal/auth ./server/internal/users ./server/internal/httpapi
go test -tags=integration ./server/tests/integration -run 'Auth|UserRepository'
```

Expected red signal:
- Assertion failures for invalid config being accepted, invalid claims authenticating, unprovisioned users not producing the structured response, bootstrap not creating/linking an admin, or repository stubs returning not implemented.

If failures are missing packages, missing symbols, import errors, or SQL migration registration errors, stop and correct only the scaffold.

## Implementation Notes
- Preserve `httpapi.Authenticator` as the route boundary: `Actor(*http.Request) (domain.User, error)`.
- Add a concrete human bearer authenticator in `server/internal/httpapi/auth.go` or adjacent auth helper that extracts `Authorization: Bearer <token>` and delegates to `auth.Service`.
- The auth service should load users by `cognito_sub`, not by role claim.
- If no linked user exists, bootstrap may run only when no active super admin exists and the normalized verified email matches `BOOTSTRAP_SUPER_ADMIN_EMAIL`.
- After any active super admin exists, bootstrap must return account-not-provisioned for unlinked users.
- Disabled local users must be denied even when Cognito token validation succeeds.
- Config validation must fail closed for production without required Cognito fields. Development auth must require explicit flags.
- Add `cognito_sub` to all user scans and writes in `server/internal/storage/postgres/user_repository.go`.

## Phase Tests And Exit Criteria
- [ ] `server/internal/auth/cognito_test.go` covers invalid issuer, audience/client ID, expiration, signature/verification result, `token_use`, missing `sub`, missing email, and `email_verified=false`.
- [ ] `server/internal/auth/service_test.go` verifies valid token loads active local linked user and uses local role/active values.
- [ ] `server/internal/auth/service_test.go` verifies inactive linked users are denied.
- [ ] `server/internal/auth/service_test.go` verifies valid unlinked users receive account-not-provisioned.
- [ ] `server/internal/auth/service_test.go` verifies bootstrap creates or links the first active `super_admin`.
- [ ] `server/internal/auth/service_test.go` verifies bootstrap closes after any active super admin exists.
- [ ] `server/internal/config/config_test.go` or equivalent verifies production config fails closed and dev auth requires explicit flags.
- [ ] `server/internal/httpapi/auth_routes_test.go` verifies `GET /healthz` is public.
- [ ] `server/internal/httpapi/auth_routes_test.go` verifies protected human routes deny missing auth.
- [ ] `server/internal/httpapi/auth_routes_test.go` verifies `/api/me` returns the linked local user for valid auth.
- [ ] `server/internal/httpapi/auth_routes_test.go` verifies structured account-not-provisioned response mapping.
- [ ] `server/tests/integration/auth_repository_test.go` verifies `cognito_sub` uniqueness and bootstrap race safety.
- [ ] `go test ./server/...` passes for implemented packages.
- [ ] `go test -tags=integration ./server/tests/integration` passes where Docker/Testcontainers is available.

## Handoff Notes
Phase 2 may assume `domain.User.CognitoSub`, server auth config validation, human bearer authentication, auth service, and auth repository methods exist. Phase 2 should not need to redesign the auth service boundary; it should add Cognito-authenticated invite acceptance on top of it.
