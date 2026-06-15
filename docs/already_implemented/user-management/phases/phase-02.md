# Phase 2: Service Behavior with Fakes

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Source Feature Overview: `docs/user-management/feature-overview.md`
- This Phase File: `docs/user-management/phases/phase-02.md`

## Objective
Implement user-management business rules in `server/internal/users` using fake dependencies. This phase proves authorization, lifecycle, duplicate, invite, session-revocation, and last-super-admin rules before persistence and HTTP are introduced.

## Scope
- Implement service methods created in Phase 1.
- Add fake repository, fake mailer, fake clock, and fake session manager in service tests.
- Enforce super-admin-only management operations.
- Enforce normal-user self-profile limits.
- Enforce invite expiry, boundary, revoke, resend, and single-use service behavior where possible with fakes.
- Enforce last-active-super-admin guards at the service level while leaving transactional protection to Phase 3.

## Files
- `server/internal/users/service.go`
- `server/internal/users/service_test.go`
- `server/internal/users/errors.go`
- `server/internal/users/repository.go`
- `server/internal/users/mailer.go`
- `server/internal/users/session.go`
- `server/internal/users/clock.go`
- `server/internal/domain/models.go`
- `server/internal/domain/models_test.go`

## Bootstrap Step (Allowed Scaffolding)
Use only the Phase 1 contracts:
- `server/internal/users/service.go` -> existing service method signatures.
- `server/internal/users/service_test.go` -> fake implementations for `Repository`, `Mailer`, `Clock`, and `SessionManager`.

Do not create SQL, HTTP handlers, frontend files, or concrete SMTP/session integrations in this phase.

## Red-Test Validation
- Run phase tests immediately after adding or selecting service behavior tests.
- Command: `go test ./server/internal/users`
- Expected red signal: `ErrNotImplemented`, wrong authorization result, missing mailer call, missing session revocation, wrong invite boundary, or wrong mutation result.
- If failure is import/module missing, stop and correct scaffold only.

## Implementation Tasks
- Implement `ListUsers` so only active super admins can list all users.
- Implement `CreateUser` so only super admins can create users and duplicate normalized emails are rejected.
- Implement `InviteUser` so only super admins can create pending invites, duplicate user or pending-invite emails are rejected, invite expiry is set to seven days, and mailer is called once.
- Implement `ResendInvite` so only super admins can resend pending, unexpired invites and mailer is called again.
- Implement `RevokeInvite` so only super admins can revoke pending invites.
- Implement `AcceptInvite` so valid tokens activate/create a user once and expired, revoked, accepted, or unknown tokens are rejected.
- Implement `UpdateUser` as the shared super-admin update path for profile fields, role, and active status.
- Implement `UpdateOwnProfile` so the actor can update only `name`, `company`, `phone`, and `notes`.
- Implement `DeleteUser` as super-admin-only hard-delete intent.
- Call `SessionManager.RevokeUserSessions` whenever a user is transitioned from active to inactive.
- Block deleting, disabling, or demoting the last active super admin.
- Block promotion to `super_admin` when the target user is inactive.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/users` passes.
- [ ] Super admin can list users and receive required fields.
- [ ] Super admin can create users directly and duplicate normalized emails are rejected.
- [ ] Super admin can invite users and fake mailer records one email.
- [ ] Super admin can resend and revoke pending invites.
- [ ] Revoked invites cannot be accepted.
- [ ] Invites are valid before `created_at + 7 days` and invalid at or after that timestamp.
- [ ] Valid invite acceptance activates a user once.
- [ ] Super admin can update profile fields, role, and active status through one service path.
- [ ] Normal user can update only their own profile fields.
- [ ] Normal user is denied list, invite, update-other, disable, promote, and delete actions.
- [ ] Disabling a user records session revocation.
- [ ] Last active super admin cannot be deleted, disabled, or demoted.

## Out of Scope
- Real PostgreSQL persistence and transaction locks.
- HTTP status and JSON mapping.
- SMTP2GO client implementation.
- Real auth/session storage.
- Frontend UI.

## Handoff Notes
Phase 3 must preserve service behavior while replacing fake persistence assumptions with PostgreSQL repository behavior and transactional guards.
