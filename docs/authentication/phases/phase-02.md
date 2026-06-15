# Phase 2: Cognito Invite Acceptance And Linked User Rules

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-02.md`

## Goal
Convert invitation acceptance to a Cognito-authenticated linking flow and enforce rules for users that already have a linked `cognito_sub`. Existing invitation lifecycle behavior must continue to pass.

## In Scope
- `POST /api/users/invitations:accept` requires a valid Cognito bearer token.
- Invite acceptance links the local user to Cognito `sub`.
- Invite acceptance requires normalized verified Cognito email to match the invitation email.
- Invite acceptance requires local `name` and `phone`; `company` and `notes` remain optional.
- Backend no longer accepts or forwards a password field for invite acceptance.
- User update rejects email changes for users with non-empty `cognito_sub`.
- Repository transaction accepts invitation, links `cognito_sub`, activates user, and marks invite accepted atomically.

## Out Of Scope
- Device pairing and sync-device auth.
- Frontend invite page and session-storage flow.
- Cognito Hosted UI integration in the browser.
- Bootstrap behavior beyond preserving Phase 1 behavior.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/auth/service.go`
  - `func (s *Service) AcceptInviteWithCognito(ctx context.Context, rawToken string, inviteToken string, input AcceptInviteInput) (domain.User, error)` returning not implemented.
  - `type AcceptInviteInput struct { Name string; Company string; Phone string; Notes string }`.
- `server/internal/auth/errors.go`
  - Add `ErrInviteEmailMismatch` and a validation error for missing profile fields if not already present.
- `server/internal/auth/repository.go`
  - Add `FindInvitationByTokenHash` and `AcceptInvitationWithCognito` signatures if the Phase 1 repository interface did not include them.
- `server/internal/httpapi/user_routes.go`
  - Add request DTO without `Password`.
  - Route may call a not-implemented service method after extracting bearer auth.
- `server/internal/users/service.go`
  - Add placeholder guard for linked-user email changes, returning not implemented or validation.
- `server/internal/storage/postgres/auth_repository.go`
  - Add transactional method signature for Cognito invite acceptance.

Do not add email comparison, profile validation, Cognito claim use, repository mutation, or password-removal behavior before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./server/internal/auth ./server/internal/users ./server/internal/httpapi
go test -tags=integration ./server/tests/integration -run 'Invite|AuthRepository'
```

Expected red signal:
- Not-implemented or assertion failures for missing Cognito invite linking, email mismatch handling, required name/phone validation, linked-email-change rejection, or password still being accepted.

If failures are missing methods, interface mismatch, or compile errors in existing user tests, stop and correct scaffold only.

## Implementation Notes
- Keep existing route `POST /api/users/invitations:accept` to avoid new endpoint sprawl. It shares the same identity, validation, and persistence lifecycle as the existing invite acceptance command.
- The route should extract the human bearer token and pass it with the invite token and local profile input.
- `AcceptInviteWithCognito` should validate the Cognito token with the same validator used by human auth, then compare `domain.NormalizeEmail(claims.Email)` with `domain.NormalizeEmail(invite.Email)`.
- `email_verified=false` should fail in token validation before invite acceptance logic runs.
- Missing or blank `name` and `phone` should return a validation error and must not link or activate the user.
- Existing `AcceptInvite` may be removed, kept only for non-login local flows if needed, or refactored behind the new Cognito path. The public HTTP route must use the Cognito path.
- The repository transaction must lock the invitation row, enforce pending status, enforce expiry, lock normalized email, link or create the user, set `cognito_sub`, set active true, set role from invitation, and mark the invite accepted.
- Reusing the same invite token after success must fail.
- `UpdateUser` should reject any email change when the loaded target user has non-empty `CognitoSub`.

## Phase Tests And Exit Criteria
- [ ] `server/internal/auth/service_test.go` verifies valid invite acceptance links `cognito_sub`, activates the user, saves name/phone/company/notes, and marks invite accepted.
- [ ] `server/internal/auth/service_test.go` verifies missing name or phone is rejected without persistence.
- [ ] `server/internal/auth/service_test.go` verifies invite email mismatch is rejected and invite remains pending.
- [ ] `server/internal/auth/service_test.go` verifies invite acceptance cannot reuse a token.
- [ ] `server/internal/httpapi/auth_routes_test.go` or `user_routes_test.go` verifies invite acceptance requires bearer auth.
- [ ] `server/internal/httpapi/user_routes_test.go` verifies invite acceptance request/response omits password.
- [ ] `server/internal/users/service_test.go` verifies linked-user email changes are rejected.
- [ ] `server/tests/integration/auth_repository_test.go` verifies invite acceptance persists `cognito_sub` and preserves single-use transaction behavior.
- [ ] Existing invitation lifecycle tests for duplicate, resend, revoke, expiry, and acceptance still pass.
- [ ] `go test ./server/...` passes.
- [ ] `go test -tags=integration ./server/tests/integration` passes where Docker/Testcontainers is available.

## Handoff Notes
Phase 3 may assume human auth and invite linking are complete. Phase 3 should not alter human invite acceptance except where route registration needs to distinguish public, human, and device-token routes.
