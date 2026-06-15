# Feature Overview: Authentication

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Output File: `docs/authentication/feature-overview.md`

## Purpose
Replace preview authentication with Cognito Hosted UI for human users while keeping local database role, active status, invitation lifecycle, and sync-device authorization under application control. The backend must fail closed without valid Cognito configuration in production. Local Mac sync must authenticate with backend-issued per-device bearer tokens, not Cognito client credentials.

## Core Decisions
- Human login uses Cognito Hosted UI with Authorization Code + PKCE through a small frontend Amplify Auth adapter.
- Frontend human API requests send Cognito ID tokens as `Authorization: Bearer <token>`.
- Backend validates Cognito ID tokens and maps them to local active users by `users.cognito_sub`.
- Local `role` and `active` remain the authorization source of truth.
- Unlinked Cognito users are denied with a structured account-not-provisioned response unless they are completing a valid invite or the one-time bootstrap path applies.
- Login-capable users are provisioned by invitation only, except for the one-time bootstrap super admin.
- Invite acceptance verifies the Cognito email matches the invitation email after normalization and then links `cognito_sub`.
- Device sync uses backend-issued device tokens stored hashed server-side and in macOS Keychain client-side.
- Sync ownership is always derived from the validated device token.

## Primary API Surface
- `GET /healthz` remains public.
- `GET /api/me` returns the authenticated active local user or structured account-not-provisioned denial.
- Existing user-management APIs remain protected by local active `super_admin` role.
- `POST /api/users/invitations:accept` accepts an invite token plus local profile fields and requires Cognito bearer auth.
- `GET /api/sync-devices` lists the active user's own devices.
- `POST /api/sync-devices/pairing-codes` creates a short-lived pairing code for the active user.
- `DELETE /api/sync-devices/{id}` revokes one of the active user's own devices.
- `GET /api/admin/sync-devices` lists all devices for super admins.
- `DELETE /api/admin/sync-devices/{id}` revokes any device for super admins.
- `POST /api/sync-devices/pairing-codes:exchange` exchanges a valid pairing code for a raw device token.
- `POST /api/email/messages:batch` requires device-token auth and stamps ingested records with token-derived owner.

## Phase Map
- Phase 1 builds backend auth foundation, config validation, Cognito claim validation, local user lookup, and bootstrap admin persistence.
- Phase 2 converts invite acceptance and linked-user rules to Cognito-aware behavior.
- Phase 3 implements sync-device backend pairing, token auth, revocation, management routes, and sync owner derivation.
- Phase 4 updates the local Mac sync client for pairing, token storage, and bearer-token uploads.
- Phase 5 adds frontend Amplify auth, auth state, bearer API calls, invite flow, and removes preview auth.
- Phase 6 adds frontend sync-device management UI and runs final regressions.

## Verification Baseline
- Backend unit and HTTP tests: `go test ./server/...`
- Client unit tests: `go test ./client/...`
- Frontend build: `npm run build` from `frontend/`
- Integration tests: `go test -tags=integration ./server/tests/integration`
- Frontend auth tests after tooling is added: `npm test -- --run` from `frontend/`

## Implementation Guardrails
- Do not use Cognito groups or custom claims as app roles.
- Do not make backend access depend on frontend role visibility.
- Do not pass invite tokens through Cognito callback URLs.
- Do not accept passwords in backend invite acceptance.
- Do not store raw device tokens server-side.
- Do not let sync clients submit or choose `user_id`.
- Do not add live AWS dependencies to default test runs.
- Keep migrations additive and preserve existing local user data.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
