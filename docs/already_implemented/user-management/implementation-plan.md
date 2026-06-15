# Implementation Plan: User Management

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Requirements: `docs/user-management/requirements.md`
- Source Testing Strategy: `docs/user-management/testing-strategy.md`
- Output File: `docs/user-management/implementation-plan.md`

## Inputs
- Requirements Document: `docs/user-management/requirements.md`
- Testing Strategy: `docs/user-management/testing-strategy.md`
- Codebase Analysis: `docs/user-management/qa-codebase-analysis.md`

## Architecture Notes
The repository is a Go workspace with separate `server` and `client` modules plus a React/Vite `frontend`. The backend currently exposes a small standard-library `net/http` router from `server/internal/httpapi/routes.go`, with no dependency injection, auth/session boundary, email abstraction, repository layer, or user-management APIs. The canonical domain model lives in `server/internal/domain/models.go`; the current `User` only has `ID`, `Email`, `DisplayName`, `CreatedAt`, and `UpdatedAt`.

User management should introduce a narrow `server/internal/users` application-service package and keep server-enforced authorization there and in HTTP handlers. Persistence-specific behavior belongs in `server/internal/storage/postgres`. External SMTP2GO and session behavior must be behind interfaces so tests can use fakes. Frontend verification remains `npm run build` until frontend test tooling is intentionally introduced.

---

## File Manifest

### New Files
- `server/internal/users/errors.go` - Typed user-management errors and HTTP mapping support.
- `server/internal/users/clock.go` - Clock interface plus system-clock implementation.
- `server/internal/users/mailer.go` - Invite mailer interface and SMTP2GO-oriented send request contract.
- `server/internal/users/session.go` - Session manager interface for user session revocation and active-access checks.
- `server/internal/users/repository.go` - Repository interface for service-level user and invitation persistence.
- `server/internal/users/service.go` - User-management business logic for list, create, invite, resend, revoke, accept, update, self-update, and delete.
- `server/internal/users/service_test.go` - Service tests using fake repository, mailer, clock, and session manager.
- `server/internal/httpapi/auth.go` - HTTP auth context interface and helpers for resolving the current actor.
- `server/internal/httpapi/user_routes.go` - User-management HTTP route registration and handlers.
- `server/internal/httpapi/user_routes_test.go` - `httptest` coverage for API behavior and authorization.
- `server/internal/storage/postgres/user_repository.go` - PostgreSQL repository implementation for users and invitations.
- `server/internal/storage/postgres/user_repository_test.go` - Repository unit tests that do not require containers, if useful for mapping helpers.
- `server/tests/integration/user_repository_test.go` - Testcontainers-backed PostgreSQL tests for schema, uniqueness, hard delete, single-use invite acceptance, and transactional guards.
- `server/migrations/0002_user_management.sql` - User table expansion, invitation table, normalized-email constraints, role/active checks, and indexes.
- `frontend/src/api/users.ts` - User-management API client helpers and TypeScript DTOs.
- `frontend/src/components/user-management/UserManagementView.tsx` - Super-admin user table and management surface.
- `frontend/src/components/user-management/InviteUserDialog.tsx` - Invite user form and resend/revoke controls.
- `frontend/src/components/user-management/UserEditor.tsx` - User create/update form shared by management flows.
- `frontend/src/components/user-management/SelfProfilePanel.tsx` - Normal-user self-profile editor.

### Modified Files
- `docs/user-management/testing-strategy.md` - Mark reviewed/approved and capture approved invite boundary, resend/revoke, and direct user-create test coverage.
- `server/internal/domain/models.go` - Add `UserRole`, `UserRoles`, expanded `User` fields, `Invitation`, invitation status, and normalized-email helper.
- `server/internal/domain/models_test.go` - Add domain tests for roles, user fields, invite status, and email normalization.
- `server/internal/httpapi/routes.go` - Add router dependency struct and call user route registration.
- `server/internal/config/config.go` - Add SMTP2GO API key/sender and invite base URL config.
- `server/internal/storage/postgres/schema.go` - Reference migration files or schema metadata as needed by integration harness.
- `server/cmd/api/main.go` - Construct router dependencies with concrete repository, mailer, clock, and session manager placeholders/implementations.
- `server/go.mod` - Add approved database/test dependencies, expected `pgx` and `testcontainers-go`.
- `frontend/src/App.tsx` - Add user-management and self-profile surfaces into the current shell.
- `frontend/src/components/ui/button.tsx` - Extend variants only if required by user-management UI states.
- `frontend/src/components/ui/card.tsx` - Keep existing card usage consistent; no nested cards.

---

## Technical Approach

### Domain Layer
Add `UserRole` with exactly `super_admin` and `user`, and maintain `UserRoles` for schema-summary style exposure if needed. Expand `domain.User` to include `Name`, `Company`, `Phone`, `Notes`, `Role`, `Active`, `CreatedAt`, and `UpdatedAt`. Keep `DisplayName` compatibility only if existing call sites still need it during migration; otherwise map `display_name` to `name` at the database boundary.

Add `Invitation` with `ID`, normalized `Email`, `Role`, `TokenHash`, `InvitedByUserID`, `Status`, `CreatedAt`, `ExpiresAt`, `AcceptedAt`, `RevokedAt`, and timestamps. Tokens must be single-use. Store token hashes, not raw invite tokens.

Email normalization should trim whitespace and lowercase the full address. Validation should reject empty or syntactically invalid email addresses before persistence or mail sending.

### Service Layer
Create `users.Service` with constructor-injected `Repository`, `Mailer`, `SessionManager`, and `Clock`.

Public methods:
- `ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error)`
- `CreateUser(ctx context.Context, actor domain.User, input CreateUserInput) (domain.User, error)`
- `InviteUser(ctx context.Context, actor domain.User, input InviteUserInput) (domain.Invitation, error)`
- `ResendInvite(ctx context.Context, actor domain.User, inviteID domain.ID) (domain.Invitation, error)`
- `RevokeInvite(ctx context.Context, actor domain.User, inviteID domain.ID) error`
- `AcceptInvite(ctx context.Context, token string, input AcceptInviteInput) (domain.User, error)`
- `UpdateUser(ctx context.Context, actor domain.User, id domain.ID, input UpdateUserInput) (domain.User, error)`
- `UpdateOwnProfile(ctx context.Context, actor domain.User, input UpdateOwnProfileInput) (domain.User, error)`
- `DeleteUser(ctx context.Context, actor domain.User, id domain.ID) error`

Super-admin-only methods must return authorization errors for normal users. `UpdateOwnProfile` must only permit `name`, `company`, `phone`, and `notes`. Role changes to `super_admin` require the target user to be active. Delete, disable, and demote must protect the last active super admin. Disabling a user must call `SessionManager.RevokeUserSessions`.

Invite expiry rule: an invite is valid before `created_at + 7 days`; it is invalid at or after that exact timestamp.

### HTTP Layer
Introduce router dependencies without disrupting existing routes:

```go
type Dependencies struct {
	UserService UserService
	Auth        Authenticator
}

func NewRouter(deps Dependencies) http.Handler
```

Keep a compatibility helper if needed for existing tests or `main`, but route registration should use injected dependencies. Handlers must decode JSON, resolve the actor server-side, call service methods, map typed errors to clear HTTP statuses, and return stable JSON DTOs.

Intended API surface:
- `GET /api/users` - list users for super admins.
- `POST /api/users` - direct user creation for super admins.
- `PATCH /api/users/{id}` - shared super-admin update path for profile fields, role, and active status.
- `DELETE /api/users/{id}` - hard delete for super admins.
- `POST /api/users/invitations` - create invite.
- `POST /api/users/invitations/{id}:resend` - resend pending invite.
- `POST /api/users/invitations/{id}:revoke` - revoke pending invite.
- `POST /api/users/invitations:accept` - accept invite using token.
- `GET /api/me` - current actor profile.
- `PATCH /api/me` - normal-user self-profile update.

Related user updates share `PATCH /api/users/{id}` because profile fields, role, and active status share target identity, authorization, validation flow, and persistence behavior.

### Persistence Layer
Add a second migration rather than mutating `0001_initial.sql`. Expand `users` with `name`, `company`, `phone`, `notes`, `role`, `active`, and normalized email support. Preserve existing `display_name` safely by backfilling `name` from `display_name` if the column remains present.

Create `user_invitations` with normalized email uniqueness for pending invitations, status checks, expiry, accepted/revoked timestamps, and token hash uniqueness. Enforce case-insensitive duplicate protection across users and pending invitations through normalized-email columns and repository checks.

Hard deletion should rely on the existing `ON DELETE CASCADE` ownership model for user-owned CRM data. Last-active-super-admin protection must run in transactions with row locks or equivalent isolation so concurrent delete/disable/demote attempts cannot remove the final active super admin.

### Configuration and External Integrations
Add config keys for `SMTP2GO_API_KEY`, `SMTP_FROM_EMAIL`, `SMTP_FROM_NAME`, and `INVITE_BASE_URL`. Implement the mailer behind `users.Mailer`; tests assert only the interface call. Session revocation remains an interface with an initial in-memory/no-op concrete implementation until the product-level auth/session mechanism is selected.

### Frontend Layer
Build the actual management surface into the current app shell. Super admins should see a dense table with user fields and actions. Normal users should see only their self-profile panel. The frontend must not be the authorization source; all role behavior is enforced server-side. Use existing Tailwind/shadcn-style components and lucide icons. Verification is `npm run build`.

---

## Phases

### Phase 1: Domain and Service Contracts
Scope: Establish canonical domain types, service dependencies, inputs, and typed errors.

Bootstrap Step (Allowed Scaffolding):
- `server/internal/domain/models.go` -> `UserRole`, expanded `User`, `Invitation`, invite status constants, and `NormalizeEmail`.
- `server/internal/users/*.go` -> interfaces, input structs, `Service` constructor, and public methods returning `users.ErrNotImplemented`.
- No business logic permitted beyond constants, data structures, constructors, and sentinel errors.

Red-Test Validation:
- [ ] Run `go test ./server/internal/domain ./server/internal/users`.
- [ ] Confirm failures are meaningful assertion/not-implemented failures, not module/import errors.

Exit Criteria:
- [ ] Domain tests cover role set, expanded user fields, invitation status, and normalized email.
- [ ] Service bootstrap compiles with fake dependencies.

### Phase 2: Service Behavior with Fakes
Scope: Implement user-management business rules against fake dependencies.

Bootstrap Step (Allowed Scaffolding):
- Use Phase 1 service signatures and fake test implementations only.
- Add no persistence or HTTP behavior in this phase.

Red-Test Validation:
- [ ] Run `go test ./server/internal/users`.
- [ ] Confirm tests fail for authorization, invite lifecycle, session revocation, duplicate, or last-admin behavior, not missing symbols.

Exit Criteria:
- [ ] Super-admin list, create, invite, resend, revoke, update, disable, promote, and delete service tests pass.
- [ ] Normal-user self-profile update and denial tests pass.
- [ ] Invite expiry and exact seven-day boundary tests pass.
- [ ] Disabling calls session revocation.
- [ ] Last-active-super-admin service guards are covered with fakes.

### Phase 3: PostgreSQL Persistence
Scope: Add migration, repository implementation, and Testcontainers-backed integration tests.

Bootstrap Step (Allowed Scaffolding):
- `server/internal/storage/postgres/user_repository.go` -> repository struct and method signatures returning `users.ErrNotImplemented`.
- `server/tests/integration/user_repository_test.go` -> container harness and tests may assume methods exist.
- No SQL behavior beyond migration file setup before the red run.

Red-Test Validation:
- [ ] Run `go test -tags=integration ./server/tests/integration`.
- [ ] Confirm failures are repository behavior failures, not missing containers/imports/migrations.

Exit Criteria:
- [ ] Migration applies against PostgreSQL with pgvector extension still intact.
- [ ] User CRUD, hard delete cascade, invite persistence, single-use acceptance, revoke behavior, and normalized duplicate protection pass.
- [ ] Last-active-super-admin transactional protection passes, including concurrent attempts where feasible.

### Phase 4: HTTP API
Scope: Add dependency-injected user routes and handler tests.

Bootstrap Step (Allowed Scaffolding):
- `server/internal/httpapi/auth.go` -> `Authenticator` interface and actor context helper.
- `server/internal/httpapi/user_routes.go` -> route registration and handlers returning not-implemented JSON through existing `writeJSON`.
- `server/internal/httpapi/routes.go` -> dependency struct and user route registration.
- No business logic in handlers beyond decode/auth/service delegation.

Red-Test Validation:
- [ ] Run `go test ./server/internal/httpapi`.
- [ ] Confirm failures are HTTP status/body mismatches or not-implemented responses, not route/import failures.

Exit Criteria:
- [ ] HTTP tests cover list, create, invite, resend, revoke, accept, update, self-update, disable, delete, and normal-user denial.
- [ ] Typed service errors map to clear HTTP statuses and error payloads.
- [ ] Existing health/schema/email routes continue to pass.

### Phase 5: Frontend Integration and Build
Scope: Add user-management UI and self-profile UI against the new API client.

Bootstrap Step (Allowed Scaffolding):
- `frontend/src/api/users.ts` -> DTO types and functions that throw not-implemented or call fetch with placeholder URLs.
- Component files with static shells only.
- No frontend-only authorization assumptions beyond conditional rendering from current actor data.

Red-Test Validation:
- [ ] Run `npm run build`.
- [ ] Confirm failures are missing behavior/type expectations from new code, not missing files/imports.

Exit Criteria:
- [ ] Super-admin management view displays required user fields and actions.
- [ ] Invite, resend, revoke, edit, disable, promote, and delete controls call API helpers.
- [ ] Normal user self-profile editor only exposes allowed fields.
- [ ] Frontend build passes.

---

## Risks and Open Questions
- Auth/session mechanism is not currently implemented. This plan uses an injectable boundary and a no-op/in-memory concrete implementation until a product auth phase selects the real mechanism.
- SMTP2GO credentials and sender identity remain environment-specific. The mailer interface and config should be implemented now; live SMTP delivery should not be used in automated tests.
- Adding `pgx` and `testcontainers-go` introduces new dependencies and may require network access during implementation.
- Existing domain records reference `users(id)` with `ON DELETE CASCADE`; hard deletion will cascade user-owned CRM data. This matches the approved planning assumption but is destructive by design.
- Last-active-super-admin protection is concurrency-sensitive and must be enforced transactionally, not only in service prechecks.
- `DisplayName` to `Name` migration should be handled carefully so existing schema/domain behavior does not silently lose data.

## Status
[ ] Draft  [x] Reviewed  [x] Approved
