# Testing Strategy: User Management

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Requirements: `docs/user-management/requirements.md`
- Source Codebase Analysis: `docs/user-management/qa-codebase-analysis.md`
- Output File: `docs/user-management/testing-strategy.md`

## Source
- Requirements Document: `docs/user-management/requirements.md`
- Codebase Analysis Summary: `docs/user-management/qa-codebase-analysis.md`

## Testing Stack
- Backend framework: Go standard `testing` package.
- Backend HTTP tests: Go `net/http/httptest` with fake auth/session, fake mailer, and fake repositories where persistence is not the behavior under test.
- Backend database tests: PostgreSQL via Testcontainers for schema, repository, uniqueness, hard delete, and transactional guard behavior.
- Frontend verification: `npm run build` until Vitest + React Testing Library are explicitly added.
- External dependencies: SMTP2GO mocked behind a mailer interface; session revocation mocked behind a session manager interface; time controlled through an injectable clock.

## Testing Strategy Summary
User management should be tested primarily through backend domain, service, HTTP, and repository tests because all authorization and lifecycle rules must be server-enforced. External dependencies should be isolated with fakes except PostgreSQL, where real database behavior matters for uniqueness, cascading/hard delete, invite persistence, and last-super-admin transactional protection. Frontend coverage should remain build-level in this phase unless the project adds Vitest and React Testing Library.

---

## Test Cases

### Test: Super Admin Lists Users
- **Maps to AC:** AC-1
- **Type:** Integration
- **Description:** Verifies that a super admin can list users and receive the fields needed by the user management table.
- **Given:** A fake authenticated `super_admin` and repository users with email, name, company, phone, role, and active status.
- **When:** The request calls the user list endpoint.
- **Then:** The response is successful and includes all required fields for each user.
- **External Dependencies:** Mocked auth/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/service.go` -> `func (s *Service) ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error)`; `server/internal/httpapi/user_routes.go` -> route registration for `GET /api/users`.
- **Meaningful Red Signal:** Response assertion fails because the endpoint returns not implemented or missing user fields.

### Test: Invite User Sends Email
- **Maps to AC:** AC-2
- **Type:** Integration
- **Description:** Verifies that inviting a user creates a pending invite and calls the mailer abstraction that will be backed by SMTP2GO.
- **Given:** A fake authenticated `super_admin`, no existing user or invite for the email, a fake repository, and a fake mailer.
- **When:** The request calls the invite endpoint with a valid email and role.
- **Then:** A pending invite is created and the fake mailer records one invite email.
- **External Dependencies:** Mocked SMTP2GO via fake mailer.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/mailer.go` -> `type Mailer interface { SendInvite(ctx context.Context, invite domain.Invitation) error }`; `server/internal/users/service.go` -> `func (s *Service) InviteUser(ctx context.Context, actor domain.User, input InviteUserInput) (domain.Invitation, error)`.
- **Meaningful Red Signal:** Test fails with not implemented or no mailer call.

### Test: Resend and Revoke Pending Invitation
- **Maps to AC:** AC-2
- **Type:** Integration
- **Description:** Verifies that super admins can resend an existing pending invitation and revoke it so the invite link can no longer be accepted.
- **Given:** A fake authenticated `super_admin`, a pending invite, a fake repository, and a fake mailer.
- **When:** The request resends the invite and then revokes it.
- **Then:** Resend records a new invite email and revoke marks the invite unusable.
- **External Dependencies:** Mocked SMTP2GO via fake mailer.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/service.go` -> `func (s *Service) ResendInvite(ctx context.Context, actor domain.User, inviteID domain.ID) (domain.Invitation, error)` and `func (s *Service) RevokeInvite(ctx context.Context, actor domain.User, inviteID domain.ID) error`.
- **Meaningful Red Signal:** Test fails because resend does not call the mailer or revoked invites remain acceptable.

### Test: Expired Invite Is Rejected
- **Maps to AC:** AC-3
- **Type:** Unit
- **Description:** Verifies that an invite older than seven days cannot be accepted.
- **Given:** A pending invite created more than seven days before the fake clock time.
- **When:** The service attempts to accept the invite.
- **Then:** The service returns an expired-invite error and does not activate a user.
- **External Dependencies:** Fake clock and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/clock.go` -> `type Clock interface { Now() time.Time }`; `server/internal/users/service.go` -> `func (s *Service) AcceptInvite(ctx context.Context, token string, input AcceptInviteInput) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because expired invites are accepted or return not implemented.

### Test: Invite Boundary Expires at Seven Days
- **Maps to AC:** AC-3
- **Type:** Unit
- **Description:** Verifies the invite boundary decision: an invite is valid before `created_at + 7 days` and invalid at or after that exact timestamp.
- **Given:** Pending invites created at controlled fake-clock offsets.
- **When:** The service validates invite acceptance just before, exactly at, and after the seven-day boundary.
- **Then:** Only the invite before the boundary is accepted.
- **External Dependencies:** Fake clock and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same clock and accept-invite stubs as the expired-invite test.
- **Meaningful Red Signal:** Test fails because boundary behavior is inconsistent or exactly-seven-day invites are accepted.

### Test: Valid Invite Activates User Once
- **Maps to AC:** AC-4
- **Type:** Integration
- **Description:** Verifies valid invite acceptance activates a user and makes the invite single-use.
- **Given:** A pending unexpired invite in PostgreSQL.
- **When:** The invite is accepted once and then accepted again.
- **Then:** The first acceptance activates the user and the second acceptance is rejected.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/user_repository.go` -> repository methods for invite creation, lookup, acceptance, and user activation.
- **Meaningful Red Signal:** Test fails because the invite remains reusable or repository methods are not implemented.

### Test: Super Admin Updates User
- **Maps to AC:** AC-5, AC-11
- **Type:** Integration
- **Description:** Verifies a shared update path can change profile fields, role, and active status for a target user.
- **Given:** A fake authenticated `super_admin` and an active user.
- **When:** The request updates the user's profile fields and role to `super_admin`.
- **Then:** The saved user reflects the new profile values and role.
- **External Dependencies:** Mocked auth/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/service.go` -> `func (s *Service) UpdateUser(ctx context.Context, actor domain.User, id domain.ID, input UpdateUserInput) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because updates are ignored, split across missing endpoints, or role changes are not supported.

### Test: Super Admin Creates User Directly
- **Maps to AC:** AC-5, AC-12
- **Type:** Integration
- **Description:** Verifies that the CRUD create path creates a user record without invitation email behavior and still enforces role, active status, and duplicate email rules.
- **Given:** A fake authenticated `super_admin`, no existing user for the email, and a fake repository.
- **When:** The request creates a user with profile fields, role, and active status.
- **Then:** The saved user contains normalized email, requested profile fields, role, and active value.
- **External Dependencies:** Mocked auth/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/service.go` -> `func (s *Service) CreateUser(ctx context.Context, actor domain.User, input CreateUserInput) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because direct user creation is unsupported or duplicate handling is absent.

### Test: Normal User Updates Own Profile
- **Maps to AC:** AC-6
- **Type:** Integration
- **Description:** Verifies a normal user can update their own editable profile fields.
- **Given:** A fake authenticated `user`.
- **When:** The request updates that user's own name, company, phone, and notes.
- **Then:** The service saves only those self-editable fields.
- **External Dependencies:** Mocked auth/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/service.go` -> `func (s *Service) UpdateOwnProfile(ctx context.Context, actor domain.User, input UpdateOwnProfileInput) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because normal self-edit is denied or unsupported.

### Test: Normal User Cannot Manage Others
- **Maps to AC:** AC-7
- **Type:** Integration
- **Description:** Verifies normal users are denied list, invite, edit, disable, promote, and delete actions against other users.
- **Given:** A fake authenticated `user`.
- **When:** Requests attempt management actions against another user.
- **Then:** Each request is denied with an authorization error.
- **External Dependencies:** Mocked auth/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same user service and route stubs used by management action tests.
- **Meaningful Red Signal:** Test fails because a normal user receives a successful response.

### Test: Super Admin Hard Deletes User
- **Maps to AC:** AC-8
- **Type:** Integration
- **Description:** Verifies deleting a user removes the database user record rather than soft-deleting it.
- **Given:** A super admin and a target user stored in PostgreSQL.
- **When:** The service deletes the target user.
- **Then:** The target user can no longer be loaded from the database.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/user_repository.go` -> `func (r *UserRepository) DeleteUser(ctx context.Context, id domain.ID) error`.
- **Meaningful Red Signal:** Test fails because the user still exists or deletion is not implemented.

### Test: Disabling User Revokes Sessions
- **Maps to AC:** AC-9
- **Type:** Unit
- **Description:** Verifies setting `active` to false calls the session revocation dependency and prevents future access.
- **Given:** A super admin, an active target user, and a fake session manager.
- **When:** The service updates the target user to inactive.
- **Then:** The session manager revokes sessions for the target user and protected access checks deny the user afterward.
- **External Dependencies:** Fake session manager.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/users/session.go` -> `type SessionManager interface { RevokeUserSessions(ctx context.Context, userID domain.ID) error }`.
- **Meaningful Red Signal:** Test fails because no session revocation is recorded.

### Test: Last Super Admin Is Protected
- **Maps to AC:** AC-10
- **Type:** Integration
- **Description:** Verifies the system blocks delete, disable, and demote actions for the last active super admin.
- **Given:** PostgreSQL contains exactly one active super admin.
- **When:** delete, disable, and role-demotion operations are attempted.
- **Then:** Each operation is rejected and the active super admin remains unchanged.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Repository and service update/delete methods with transactional guard signatures.
- **Meaningful Red Signal:** Test fails because the only active super admin is modified or removed.

### Test: Duplicate Email Is Rejected
- **Maps to AC:** AC-12
- **Type:** Integration
- **Description:** Verifies duplicate user and invite emails are rejected using normalized email comparison.
- **Given:** Existing users or pending invitations with mixed-case email addresses.
- **When:** A super admin attempts to create or invite the same email with different casing.
- **Then:** The operation is rejected with a duplicate email error.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Domain email normalization helper and repository uniqueness constraints.
- **Meaningful Red Signal:** Test fails because case-only duplicate records are inserted.

---

## Bootstrap Contract Summary
- [ ] User domain and invite tests need bootstrap: `server/internal/domain/models.go` -> `UserRole`, expanded `User`, `Invitation`.
- [ ] Service tests need bootstrap: `server/internal/users/service.go` -> `Service`, input structs, and public methods for list, invite, accept, update, self-update, and delete.
- [ ] Mailer tests need bootstrap: `server/internal/users/mailer.go` -> `Mailer` interface.
- [ ] Session tests need bootstrap: `server/internal/users/session.go` -> `SessionManager` interface.
- [ ] Time-sensitive tests need bootstrap: `server/internal/users/clock.go` -> `Clock` interface.
- [ ] HTTP tests need bootstrap: `server/internal/httpapi/user_routes.go` and injectable dependencies in router construction.
- [ ] Repository tests need bootstrap: `server/internal/storage/postgres/user_repository.go` plus Testcontainers harness under `server/tests/integration`.
- Rule: After bootstrap, tests must fail for missing behavior only, not missing imports or modules.

---

## Edge Case Tests
- [ ] Invalid invite email is rejected before persistence or mail sending.
- [ ] Invite exactly at seven days is invalid; invite just before seven days remains valid.
- [ ] Invite older than seven days is invalid.
- [ ] Revoked invite cannot be accepted.
- [ ] Accepted invite cannot be reused.
- [ ] Disabled user is denied on the next protected request.
- [ ] Last-super-admin protection holds under concurrent update/delete attempts.
- [ ] Hard deletion handles owned CRM data according to the selected cascade/block/null policy.
- [ ] Normal user cannot change their own role or active status through self-profile editing.

---

## Open Questions
- Which authentication/session mechanism will be implemented for login and immediate session revocation?
- Should hard deletion cascade all user-owned CRM records or block deletion when owned records exist?
- Invite boundary decision: invites are invalid at or after `created_at + 7 days`.
- Should frontend unit tests be introduced in this feature, or remain build-only until a later testing/tooling phase?

## Status
[ ] Draft  [x] Reviewed  [x] Approved
