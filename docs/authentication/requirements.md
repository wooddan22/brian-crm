# Feature: Authentication

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Research Brief: Not provided
- Output File: `docs/authentication/requirements.md`

## Summary
Add Cognito-backed authentication for human users while keeping local database roles, active status, invitations, and sync-device authorization under application control. The feature replaces preview authentication with real auth-aware UI states and adds unattended local Mac sync authorization through backend-issued device tokens.

## Users
- Unauthenticated visitors sign in through Cognito Hosted UI.
- Invited users complete Cognito signup/login, then finish local invite acceptance.
- Active `user` accounts access normal CRM functionality, their own profile, and their own sync devices.
- Active `super_admin` accounts manage users, invitations, and user/device access.
- Local Mac sync clients ingest local Apple data through backend-issued device tokens.

## Requirements
- The application must use Cognito Hosted UI with Authorization Code + PKCE for human login.
- The React frontend must use the AWS Amplify Auth browser library for Hosted UI integration only; v1 must not require Amplify Hosting or Amplify backend provisioning.
- The frontend must send a Cognito ID token as `Authorization: Bearer <token>` for human API calls.
- The backend must validate Cognito JWT issuer, audience/client ID, expiration, signature, `token_use`, `sub`, `email`, and `email_verified=true`.
- The local database must remain the source of truth for application `role` and `active` status.
- Local users must include a `cognito_sub` field as the stable link between Cognito identity and local user.
- Authenticated Cognito users who are not provisioned locally and are not accepting a valid invite must be denied application access with a structured account-not-provisioned response.
- The application must continue to support exactly two roles for v1: `super_admin` and `user`.
- The backend must support one-time bootstrap of a super admin through `BOOTSTRAP_SUPER_ADMIN_EMAIL` only when no active super admin exists.
- Login-capable user creation must happen through invitations only.
- Invite emails must link to `/accept-invite?token=...`.
- The invite acceptance route must store the invite token temporarily in browser session storage, redirect through Cognito Hosted UI, then complete invite acceptance after Cognito returns to the app.
- Invite acceptance must require the verified Cognito email to match the invitation email after normalization.
- Invite acceptance must require local `name` and `phone`.
- `company` and `notes` must remain optional local user profile fields.
- The backend must reject email changes for users that already have a linked `cognito_sub`.
- The frontend must replace the preview role toggle with real auth-aware UI states: signed out, active provisioned user, active super admin, and unprovisioned/access denied.
- `GET /healthz` must remain public.
- Human app/API routes must require valid Cognito authentication plus an active linked local user unless explicitly covered by sync-device auth.
- The application must include explicit development auth mode behind environment flags only; production must fail closed without Cognito configuration.
- Local Mac sync must use backend-issued per-device sync tokens, not Cognito client credentials.
- Device pairing must use short-lived pairing codes generated from an authenticated web session.
- Device pairing codes must expire quickly, with 10 minutes as the v1 target.
- Device tokens must be high-entropy random values.
- Device tokens must not expire automatically in v1.
- Device tokens must be revocable and rotatable.
- Device tokens must be stored only as hashes on the server.
- Device tokens must be stored in macOS Keychain by the local sync client.
- Sync ownership must be derived only from the validated device token; sync clients must not submit or control `user_id`.
- The minimal Sync Devices UI must let users add, list, and revoke their own devices.
- Super admins must be able to view and revoke all sync devices.

## Acceptance Criteria

### AC-1: Sign In Redirect
- Given I am signed out
- When I click sign in
- Then I am redirected to Cognito Hosted UI using Authorization Code + PKCE

### AC-2: Authenticated API Access
- Given I have a valid Cognito ID token with verified email
- When I call a protected human API route
- Then the backend validates the token and loads my linked active local user

### AC-3: Unprovisioned User Blocked
- Given I am authenticated in Cognito but have no linked local user and no valid invite acceptance in progress
- When I open the app or call `/api/me`
- Then access is denied with a structured account-not-provisioned response

### AC-4: Invite Acceptance
- Given I have a valid invite link
- When I complete Cognito signup/login and submit `name` and `phone`
- Then the backend verifies the invite token, email match, and Cognito token claims, links `cognito_sub`, activates the local user, and marks the invite accepted

### AC-5: Invite Email Mismatch
- Given I have a valid invite link for one email address
- When I complete Cognito signup/login with a different verified email address
- Then the backend rejects invite acceptance with a clear error

### AC-6: Role Enforcement
- Given I am an active `user`
- When I try to access user management
- Then the backend denies the action and the frontend shows no user-management entry point

### AC-7: Bootstrap Admin
- Given no active super admin exists
- When the configured bootstrap email signs in with verified Cognito email
- Then the backend creates or links an active `super_admin`

### AC-8: Bootstrap Closes After First Admin
- Given at least one active super admin exists
- When the configured bootstrap email or any other user signs in
- Then the backend does not create a new bootstrap admin through the bootstrap rule

### AC-9: Linked Email Change Blocked
- Given a user has `cognito_sub`
- When a super admin attempts to change that user's email
- Then the backend rejects the change with a clear validation error

### AC-10: Health Check Remains Public
- Given I do not have an authentication token
- When I request `GET /healthz`
- Then the backend returns the health response

### AC-11: Protected Route Requires Auth
- Given I do not have an authentication token
- When I request any non-health human app/API route
- Then the backend denies the request

### AC-12: Device Pairing
- Given I am an active linked user
- When I create a pairing code and enter it in the Mac sync client before expiry
- Then the backend returns a device token once and associates the device with my local user

### AC-13: Expired Pairing Code
- Given a pairing code was created more than 10 minutes ago
- When the Mac sync client attempts to exchange it
- Then the backend rejects the exchange

### AC-14: Device Sync Ingest
- Given a Mac sync client has an active device token
- When it posts a message batch
- Then the backend derives the owner from the token and stamps ingested records with that user

### AC-15: Client Cannot Choose Owner
- Given a Mac sync client has an active device token
- When it submits a payload containing a `user_id` for another user
- Then the backend ignores or rejects the submitted `user_id` and uses the token-derived owner

### AC-16: Device Revocation
- Given a device token has been revoked
- When the sync client uses it
- Then the backend rejects the request

### AC-17: Own Device Management
- Given I am an active linked user
- When I open Sync Devices
- Then I can list, add, and revoke only my own devices

### AC-18: Super Admin Device Management
- Given I am an active super admin
- When I open device management
- Then I can view and revoke sync devices for all users

## Edge Cases & Constraints
- Cognito signup may remain enabled, but backend access remains invite-gated.
- Cognito MFA, password policy, account recovery, and social provider behavior are Cognito configuration and not custom app logic for v1.
- Backend authorization must not rely on frontend role visibility.
- Disabled users must be denied protected app/API access even if their Cognito token has not expired.
- Cognito global sign-out on user disable is not required for v1.
- Invite acceptance must not collect or submit a password to the backend.
- Invite tokens must not be passed through Cognito callback URLs.
- Device tokens are bearer secrets and must be displayed or returned only at creation/exchange time.
- Device token hashing must allow lookup without storing raw tokens server-side.
- Local sync must tolerate laptop sleep, restart, and expired network sessions without requiring human web login.
- Production configuration must fail closed if required Cognito settings are missing.

## Out of Scope
- Cognito groups or custom claims as the application role source.
- Cognito global sign-out when disabling users.
- Public direct user creation outside invitations.
- Cognito client credentials for the local Mac sync client.
- Full audit logging.
- Fine-grained permissions beyond current user-management boundaries.
- Requiring Cognito admin-created users only.
- Machine-to-machine OAuth for local desktop sync.
- Automatic device token rotation schedules.
- Full sync-client implementation details beyond authentication, pairing, and ownership requirements.

## Open Questions
- What exact Cognito hosted domain, user pool ID, app client ID, region, callback URL, and sign-out URL will be configured per environment?
- What should the production `BOOTSTRAP_SUPER_ADMIN_EMAIL` be for first setup?
- What device metadata fields should the Mac sync client send during pairing, such as device name, hostname, OS version, or app version?
- Should device revocation notify the user in-app or by email?

## Research Attribution
- From research brief: None.
- From stakeholder interview: Hosted UI, local role source of truth, `cognito_sub` linking, invite-gated access, invite acceptance through Cognito, no Cognito global sign-out for v1, Amplify Auth browser library, required Cognito env vars, explicit dev auth mode, invitation-only user creation, invite token route, email-match enforcement, profile fields, route protection, local Mac sync constraints, backend-issued device tokens, pairing code flow, device management roles, non-expiring revocable device tokens, and token-derived sync ownership.
- From external documentation: Cognito Hosted UI/app-client behavior, client credentials tradeoffs, token validation expectations, and token-pricing considerations from AWS Cognito documentation and pricing pages.

## Status
[ ] Draft  [x] Reviewed  [x] Approved
