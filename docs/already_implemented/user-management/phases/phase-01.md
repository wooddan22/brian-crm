# Phase 1: Domain and Service Contracts

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Source Feature Overview: `docs/user-management/feature-overview.md`
- This Phase File: `docs/user-management/phases/phase-01.md`

## Objective
Establish the canonical user-management domain surface and compile-safe service contracts without implementing business behavior. This phase exists so later tests fail on meaningful behavior gaps instead of missing types, methods, or imports.

## Scope
- Expand `domain.User` for v1 user-management fields.
- Add `UserRole` and invitation domain types.
- Add normalized email helper and role/status constants.
- Create the `server/internal/users` package with service dependencies, input structs, typed errors, and method signatures.
- Add focused domain and service bootstrap tests.

## Files
- `server/internal/domain/models.go`
- `server/internal/domain/models_test.go`
- `server/internal/users/errors.go`
- `server/internal/users/clock.go`
- `server/internal/users/mailer.go`
- `server/internal/users/session.go`
- `server/internal/users/repository.go`
- `server/internal/users/service.go`
- `server/internal/users/service_test.go`

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/domain/models.go` -> `type UserRole string`, `const UserRoleSuperAdmin`, `const UserRoleUser`, `var UserRoles`, expanded `type User`, `type InvitationStatus string`, `type Invitation`, `func NormalizeEmail(email string) string`.
- `server/internal/users/errors.go` -> sentinel errors such as `ErrNotImplemented`, `ErrUnauthorized`, `ErrForbidden`, `ErrDuplicateEmail`, `ErrLastSuperAdmin`, `ErrInviteExpired`, `ErrInviteInvalid`, and `ErrValidation`.
- `server/internal/users/clock.go` -> `type Clock interface { Now() time.Time }` plus `type SystemClock struct{}`.
- `server/internal/users/mailer.go` -> `type Mailer interface { SendInvite(ctx context.Context, invite domain.Invitation) error }`.
- `server/internal/users/session.go` -> `type SessionManager interface { RevokeUserSessions(ctx context.Context, userID domain.ID) error }`.
- `server/internal/users/repository.go` -> repository interface method signatures needed by service methods.
- `server/internal/users/service.go` -> `type Service`, constructor, input structs, and public methods returning `ErrNotImplemented`.

Do not add business logic in bootstrap code. Constants, plain data normalization, constructors, interfaces, and not-implemented returns are allowed.

## Red-Test Validation
- Run phase tests immediately after bootstrap.
- Command: `go test ./server/internal/domain ./server/internal/users`
- Expected red signal: assertion failures around required field/constant behavior or `ErrNotImplemented` from service methods.
- If failure is import/module missing, stop and correct scaffold only.

## Implementation Tasks
- Add exact two-role constants: `super_admin` and `user`.
- Expand `domain.User` to include `Email`, `Name`, `Company`, `Phone`, `Notes`, `Role`, `Active`, `CreatedAt`, and `UpdatedAt`.
- Preserve compatibility with existing `DisplayName` only if required by current compile errors; otherwise plan to map legacy DB `display_name` to `Name` in persistence.
- Add `domain.Invitation` with token hash, role, status, invited-by, expiry, accepted/revoked timestamps, and created/updated timestamps.
- Implement `NormalizeEmail` as trim plus lowercase.
- Add service input structs:
  - `CreateUserInput`
  - `InviteUserInput`
  - `AcceptInviteInput`
  - `UpdateUserInput`
  - `UpdateOwnProfileInput`
- Define repository interface around service intent rather than SQL details.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/domain ./server/internal/users` passes.
- [ ] Domain tests prove only `super_admin` and `user` are exposed.
- [ ] Domain tests prove `NormalizeEmail(" ADMIN@Example.COM ") == "admin@example.com"`.
- [ ] Domain tests compile against all required user and invitation fields.
- [ ] Service tests compile with fake repository, fake mailer, fake clock, and fake session manager.
- [ ] Service methods currently return `ErrNotImplemented` where behavior is intentionally deferred.

## Out of Scope
- Authorization behavior.
- Invite expiry behavior.
- Database migration or repository implementation.
- HTTP routes.
- Frontend UI.

## Handoff Notes
Phase 2 should replace `ErrNotImplemented` service behavior with fake-backed business logic. Keep repository interfaces stable unless tests reveal a missing domain operation.
