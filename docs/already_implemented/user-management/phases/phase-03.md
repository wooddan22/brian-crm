# Phase 3: PostgreSQL Persistence

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Source Feature Overview: `docs/user-management/feature-overview.md`
- This Phase File: `docs/user-management/phases/phase-03.md`

## Objective
Add durable user and invitation persistence with PostgreSQL-backed tests. This phase verifies schema, repository behavior, hard delete, normalized duplicate protection, single-use invitation acceptance, and transactional last-super-admin protection.

## Scope
- Add migration `0002_user_management.sql`.
- Add PostgreSQL repository implementation.
- Add or complete Testcontainers-backed integration harness.
- Add integration tests for user CRUD, hard delete cascade, invitations, duplicate email protection, and last-super-admin transactional guards.
- Add approved database/test dependencies as needed.

## Files
- `server/migrations/0002_user_management.sql`
- `server/internal/storage/postgres/user_repository.go`
- `server/internal/storage/postgres/schema.go`
- `server/tests/integration/postgres_container_test.go`
- `server/tests/integration/user_repository_test.go`
- `server/internal/users/repository.go`
- `server/internal/users/service.go`
- `server/go.mod`
- `server/go.sum`

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/storage/postgres/user_repository.go` -> `type UserRepository struct`, constructor accepting a database handle, and repository method signatures returning `users.ErrNotImplemented`.
- `server/tests/integration/user_repository_test.go` -> Testcontainers setup and tests that compile against the repository signatures.
- `server/migrations/0002_user_management.sql` -> migration file with intended table/column names before repository behavior is implemented.

Do not add service business logic in this phase except small adjustments required by repository contracts. Do not implement HTTP or frontend behavior.

## Red-Test Validation
- Run phase tests immediately after bootstrap.
- Command: `go test -tags=integration ./server/tests/integration`
- Expected red signal: repository methods return not implemented, inserted rows are missing, uniqueness is not enforced, invite remains reusable, or last-super-admin mutation succeeds.
- If failure is missing package, missing migration file, or container harness failure unrelated to assertions, stop and correct scaffold only.

## Implementation Tasks
- Add `pgx` or equivalent PostgreSQL driver dependency.
- Add `testcontainers-go` dependency for integration tests.
- Ensure the integration harness applies `server/migrations/0001_initial.sql` and `0002_user_management.sql` in order.
- Expand `users` with:
  - `name text not null default ''`
  - `company text not null default ''`
  - `phone text not null default ''`
  - `notes text not null default ''`
  - `role text not null default 'user' check (role in ('super_admin', 'user'))`
  - `active boolean not null default true`
  - normalized email support, either generated column or maintained column.
- Backfill `name` from existing `display_name` if preserving legacy data.
- Add unique normalized-email constraint for users.
- Create `user_invitations` with normalized email, role, token hash, status, invited-by user, expiry, accepted/revoked timestamps, and uniqueness constraints.
- Enforce no duplicate pending invitation for an email and no invite for an existing user email.
- Implement repository methods used by the service.
- Implement single-use invite acceptance in one transaction.
- Implement hard delete using real `DELETE FROM users` and rely on existing `ON DELETE CASCADE`.
- Implement last-active-super-admin protection with transaction and row locking or equivalent isolation for delete, disable, and demote paths.

## Phase Tests and Exit Criteria
- [ ] `go test -tags=integration ./server/tests/integration` passes.
- [ ] `go test ./server/internal/users` still passes.
- [ ] Migrations apply cleanly to a fresh PostgreSQL container.
- [ ] User create, read, list, update, and delete repository behavior passes.
- [ ] Hard delete removes the user record and cascades user-owned CRM records according to existing foreign keys.
- [ ] Mixed-case duplicate user emails are rejected.
- [ ] Pending invite duplicates are rejected against both users and pending invitations.
- [ ] Invite acceptance activates/creates the user once and rejects reuse.
- [ ] Expired, revoked, and accepted invites cannot be accepted.
- [ ] Last active super admin cannot be deleted, disabled, or demoted in repository-backed operations.
- [ ] Concurrent last-super-admin attempts are covered where feasible.

## Out of Scope
- HTTP handlers.
- Frontend UI.
- Live SMTP2GO delivery.
- Real auth/session mechanism.

## Handoff Notes
Phase 4 should wire HTTP handlers to the existing service and repository contracts. Avoid changing endpoint shape in Phase 4 unless a repository limitation makes it unavoidable.
