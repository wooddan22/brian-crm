# Feature Overview: User Management

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Requirements: `docs/user-management/requirements.md`
- Source Testing Strategy: `docs/user-management/testing-strategy.md`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Output File: `docs/user-management/feature-overview.md`

## Purpose
User management adds two-role access control for the CRM: `super_admin` users can manage all users and invitations, while `user` accounts can maintain only their own profile. The backend is the source of truth for authorization, lifecycle rules, duplicate protection, invite validity, and disabled-user access revocation.

## Current System Context
- Backend is Go using `net/http` and the standard `testing` package.
- Existing router lives in `server/internal/httpapi/routes.go` and currently has no injected dependencies.
- Existing domain user shape is minimal and must be expanded.
- Existing Postgres schema already cascades user-owned CRM data on hard user deletion.
- No auth/session, SMTP, repository, or user-management layers exist yet.
- Frontend is a React/Vite shell with build-only verification.

## Required API Surface
- `GET /api/users` - list all users for super admins.
- `POST /api/users` - create a user directly.
- `PATCH /api/users/{id}` - update profile fields, role, and active status through one shared target-user update path.
- `DELETE /api/users/{id}` - hard delete a user.
- `POST /api/users/invitations` - create and email an invitation.
- `POST /api/users/invitations/{id}:resend` - resend a pending invitation.
- `POST /api/users/invitations/{id}:revoke` - revoke a pending invitation.
- `POST /api/users/invitations:accept` - accept an invite token and activate/create the invited user.
- `GET /api/me` - read current actor profile.
- `PATCH /api/me` - update current actor profile fields allowed for normal users.

## Core Domain Rules
- Only `super_admin` and `user` roles are supported.
- Super-admin-only actions must be denied server-side for normal users.
- Normal users may update only their own `name`, `company`, `phone`, and `notes`.
- Super admins may promote another active user to `super_admin`.
- Delete, disable, and demote must not remove the last active super admin.
- Disabled users must have sessions revoked immediately and must be blocked from protected access.
- User and pending-invitation emails must be normalized consistently and duplicate-protected.
- Invitations are single-use.
- Invitations are valid before `created_at + 7 days` and invalid at or after that exact timestamp.
- Revoked, expired, or accepted invitations cannot activate accounts.
- Hard deletion cascades user-owned CRM records through existing foreign-key ownership.

## Implementation Layers
- Domain: user roles, expanded user fields, invitations, email normalization, invite status.
- Service: authorization, invite lifecycle, last-super-admin protection, session revocation, duplicate handling, self-profile rules.
- Persistence: user/invitation schema, normalized uniqueness, hard delete, single-use acceptance, transactional last-super-admin guards.
- HTTP: dependency-injected handlers, authenticated actor resolution, JSON DTOs, typed error mapping.
- Frontend: management table/actions for super admins and self-profile editing for normal users.

## Verification Commands
- `go test ./server/internal/domain ./server/internal/users`
- `go test ./server/internal/httpapi`
- `go test ./server/...`
- `go test -tags=integration ./server/tests/integration`
- `npm run build` from `frontend/`

## Phase Map
- Phase 1: Domain and service contracts.
- Phase 2: Service behavior with fakes.
- Phase 3: PostgreSQL persistence.
- Phase 4: HTTP API.
- Phase 5: Frontend integration and build.

## Approved Assumptions
- Auth/session is introduced as an injectable boundary, not a full product login system.
- SMTP2GO is wrapped behind a mailer interface and mocked in tests.
- Hard delete cascades existing user-owned CRM data.
- Invite boundary is invalid at or after `created_at + 7 days`.
- Frontend unit tests are not introduced in this feature phase; verification remains build-only.

## Status
[ ] Draft  [x] Reviewed  [x] Approved
