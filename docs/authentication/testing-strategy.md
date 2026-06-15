# Testing Strategy: Authentication

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Requirements: `docs/authentication/requirements.md`
- Source Codebase Analysis: Not present for this feature; codebase observations are included below.
- Output File: `docs/authentication/testing-strategy.md`

## Source
- Requirements Document: `docs/authentication/requirements.md`
- Codebase Analysis Summary: The repository is a Go workspace with `server` and `client` modules plus a React/Vite frontend. Backend tests use the Go standard `testing` package, HTTP tests use `net/http/httptest`, and user-management service tests already use fakes. Frontend currently has build verification only through `npm run build`; there is no Vitest, React Testing Library, Jest, or Playwright configuration. Existing user-management code provides local roles, active status, invitations, `GET /api/me`, and a fail-closed HTTP auth boundary, but there is no Cognito validator, Cognito-linked user lookup, device-token model, device repository, pairing flow, Keychain abstraction, or auth-aware frontend state yet.

## Testing Stack
- Backend unit/integration framework: Go standard `testing` package.
- Backend HTTP tests: `net/http/httptest` with fake authenticators, fake Cognito validators, fake repositories, fake clocks, fake token generators, and fake hashers.
- Backend database tests: PostgreSQL via Testcontainers for migrations, `cognito_sub` uniqueness, device-token hash lookup, pairing-code single-use behavior, bootstrap concurrency, and token-derived ownership.
- Frontend verification: `npm run build` as the current baseline. If frontend test tooling is added in this feature, use Vitest + React Testing Library for auth state rendering and Amplify integration wrappers.
- Client verification: Go standard `testing` package for sync-client API and token storage behavior.
- External dependencies: Cognito/JWKS mocked for deterministic JWT validation tests; AWS Amplify mocked behind a frontend auth adapter; macOS Keychain isolated behind a client token-store interface; PostgreSQL exercised through Testcontainers where real uniqueness and transaction behavior matter.

## Testing Strategy Summary
Authentication should be tested primarily at backend auth boundary, service, HTTP, repository, and sync-client layers because the requirements are security-sensitive and must fail closed. Cognito and Amplify behavior should be wrapped behind small interfaces and mocked in tests; tests should verify our validation inputs, claim handling, route protection, and state transitions rather than calling AWS. PostgreSQL integration tests are required for persistence invariants that cannot be trusted to fakes, especially `cognito_sub` uniqueness, one-time pairing exchange, token hash lookup, bootstrap admin race protection, and token-derived ownership.

---

## Test Cases

### Test: Sign In Redirect Uses Hosted UI PKCE
- **Maps to AC:** AC-1
- **Type:** Frontend Integration
- **Description:** Verifies the sign-in command invokes Cognito Hosted UI through the Amplify Auth browser wrapper using Authorization Code + PKCE configuration.
- **Given:** The app is in signed-out state with Cognito frontend configuration present.
- **When:** The user clicks sign in.
- **Then:** The frontend calls the auth adapter's Hosted UI sign-in method and does not use the preview role toggle.
- **External Dependencies:** Mocked Amplify Auth.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `frontend/src/auth/cognito.ts` -> `export interface BrowserAuth { signIn(): Promise<void>; signOut(): Promise<void>; getIdToken(): Promise<string | null> }`; `frontend/src/auth/AuthProvider.tsx` -> auth state provider shell.
- **Meaningful Red Signal:** Test fails because sign-in is not wired, preview role controls remain the primary auth mechanism, or Hosted UI sign-in is never called.

### Test: Valid Cognito Token Loads Active Local User
- **Maps to AC:** AC-2
- **Type:** Integration
- **Description:** Verifies protected human API access validates the Cognito ID token and resolves the linked active local user.
- **Given:** A Bearer ID token with valid issuer, audience/client ID, expiration, signature, `token_use=id`, stable `sub`, normalized verified email, and a local active user linked by `cognito_sub`.
- **When:** The request calls a protected human route such as `GET /api/me`.
- **Then:** The backend returns the local user and uses local `role` and `active` values as the authorization source.
- **External Dependencies:** Mocked Cognito/JWKS and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/cognito.go` -> `type Validator interface { ValidateIDToken(ctx context.Context, raw string) (Claims, error) }`; `server/internal/auth/service.go` -> `func (s *Service) AuthenticateHuman(ctx context.Context, rawToken string) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails with unauthorized/not implemented or because the actor is not loaded from local storage.

### Test: Cognito Claim Validation Fails Closed
- **Maps to AC:** AC-2, AC-11
- **Type:** Unit
- **Description:** Verifies invalid issuer, audience, expiry, signature, token use, missing `sub`, missing email, and `email_verified=false` are rejected.
- **Given:** Token validation inputs with one invalid claim or verification result per table row.
- **When:** The Cognito validator or auth service validates each token.
- **Then:** Each invalid token is rejected before any protected handler executes.
- **External Dependencies:** Mocked JWKS/token parser.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/cognito.go` -> `type Claims struct { Subject string; Email string; EmailVerified bool; TokenUse string; Issuer string; Audience string; ExpiresAt time.Time }`.
- **Meaningful Red Signal:** Test fails because malformed or unverified tokens produce an authenticated actor.

### Test: Unprovisioned Cognito User Is Blocked
- **Maps to AC:** AC-3
- **Type:** HTTP Integration
- **Description:** Verifies a valid Cognito user without a linked local user receives a structured account-not-provisioned response.
- **Given:** A valid verified Cognito token and no local user for the token `sub` or normalized email.
- **When:** The request calls `GET /api/me`.
- **Then:** The backend returns a denied response with a stable account-not-provisioned error code.
- **External Dependencies:** Mocked Cognito and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/errors.go` -> `var ErrAccountNotProvisioned error`; HTTP error mapping for that error.
- **Meaningful Red Signal:** Test fails because the response is generic, successful, or creates a user outside invite/bootstrap rules.

### Test: Invite Acceptance Links Cognito Identity
- **Maps to AC:** AC-4
- **Type:** Integration
- **Description:** Verifies valid invite acceptance after Cognito login links `cognito_sub`, activates the local user, stores required profile fields, and marks the invite accepted.
- **Given:** A pending unexpired invite, a valid Cognito ID token with matching verified email, and `name` plus `phone` input.
- **When:** The invite acceptance endpoint is called with the stored invite token and Bearer token.
- **Then:** The local user is active, linked to the Cognito `sub`, has name and phone saved, and the invite cannot be reused.
- **External Dependencies:** Fake Cognito validator and fake repository for service tests; Testcontainers for repository acceptance.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/invite_acceptance.go` -> `func (s *Service) AcceptInviteWithCognito(ctx context.Context, rawToken string, inviteToken string, input AcceptInviteInput) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because acceptance does not require Cognito claims, does not link `cognito_sub`, or leaves the invite reusable.

### Test: Invite Acceptance Requires Local Name And Phone
- **Maps to AC:** AC-4
- **Type:** Unit
- **Description:** Verifies invite acceptance rejects missing local `name` or `phone` while allowing optional `company` and `notes`.
- **Given:** A valid invite and matching Cognito token.
- **When:** Acceptance is submitted with blank name or blank phone.
- **Then:** The backend returns a validation error and does not activate or link the user.
- **External Dependencies:** Fake Cognito validator and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same invite-acceptance service stub as the Cognito linking test.
- **Meaningful Red Signal:** Test fails because blank required fields are accepted.

### Test: Invite Email Mismatch Is Rejected
- **Maps to AC:** AC-5
- **Type:** Integration
- **Description:** Verifies invite acceptance compares normalized invite email to the verified Cognito email.
- **Given:** A pending invite for `one@example.com` and a valid Cognito token for `two@example.com`.
- **When:** The user submits invite acceptance.
- **Then:** The backend rejects the request with a clear email-mismatch error and leaves the invite pending.
- **External Dependencies:** Fake Cognito validator and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/errors.go` -> `var ErrInviteEmailMismatch error`.
- **Meaningful Red Signal:** Test fails because the invite is accepted for the wrong Cognito email.

### Test: Role Enforcement Denies Normal User Management
- **Maps to AC:** AC-6
- **Type:** HTTP Integration
- **Description:** Verifies a linked active `user` is denied user-management APIs and does not see user-management UI entry points.
- **Given:** A valid authenticated local `user`.
- **When:** The user calls user-management routes and opens the frontend shell.
- **Then:** Backend responses are forbidden, and the frontend renders no user-management entry point.
- **External Dependencies:** Fake authenticator/repository; frontend auth adapter mock if frontend tests are added.
- **Bootstrapping Required:** Partially.
- **Minimal Stub(s):** Backend routes already exist; frontend needs `frontend/src/auth/AuthProvider.tsx` and removal of preview-role state.
- **Meaningful Red Signal:** Test fails because a normal user receives management data or the UI still exposes management controls.

### Test: Bootstrap Creates First Super Admin
- **Maps to AC:** AC-7
- **Type:** Integration
- **Description:** Verifies the configured bootstrap email can create or link the first active local `super_admin` when none exists.
- **Given:** No active super admin exists, `BOOTSTRAP_SUPER_ADMIN_EMAIL` matches the verified Cognito email after normalization, and the token has a stable `sub`.
- **When:** the bootstrap email signs in.
- **Then:** The backend creates or links one active local user with role `super_admin` and `cognito_sub`.
- **External Dependencies:** Fake Cognito validator and fake repository; Testcontainers for concurrency coverage.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/auth/bootstrap.go` -> `func (s *Service) BootstrapIfAllowed(ctx context.Context, claims Claims) (domain.User, error)`.
- **Meaningful Red Signal:** Test fails because the sign-in is denied or creates a non-admin/unlinked user.

### Test: Bootstrap Closes After First Active Super Admin
- **Maps to AC:** AC-8
- **Type:** Integration
- **Description:** Verifies bootstrap does not create or promote users after any active super admin exists.
- **Given:** At least one active super admin exists.
- **When:** The configured bootstrap email or another verified Cognito user signs in without a linked local user.
- **Then:** No bootstrap admin is created and access is denied unless the user is already provisioned.
- **External Dependencies:** Fake Cognito validator and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same bootstrap service stub as the first-admin test.
- **Meaningful Red Signal:** Test fails because bootstrap remains open after first admin creation.

### Test: Bootstrap Race Creates Only One Admin
- **Maps to AC:** AC-7, AC-8
- **Type:** Integration
- **Description:** Verifies concurrent first-login attempts cannot create multiple bootstrap super admins.
- **Given:** PostgreSQL has no active super admin and two concurrent requests use the configured bootstrap email or competing bootstrap candidates.
- **When:** Both requests attempt bootstrap sign-in.
- **Then:** Exactly one active super admin exists, and all other unprovisioned requests are denied or linked to the same user according to the selected implementation.
- **External Dependencies:** Testcontainers (PostgreSQL).
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/storage/postgres/auth_repository.go` -> transactional bootstrap method such as `BootstrapSuperAdminIfNone(ctx context.Context, user domain.User) (domain.User, bool, error)`.
- **Meaningful Red Signal:** Test fails because two active super admins are created through bootstrap.

### Test: Linked User Email Change Is Blocked
- **Maps to AC:** AC-9
- **Type:** Unit
- **Description:** Verifies a super admin cannot change the email for a user that already has `cognito_sub`.
- **Given:** A linked local user and a super admin actor.
- **When:** The super admin attempts to update the user's email.
- **Then:** The service returns a validation error and keeps the original email.
- **External Dependencies:** Fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/domain/models.go` -> add `CognitoSub string` to `User`; user update logic must reject email changes when this field is non-empty.
- **Meaningful Red Signal:** Test fails because the update succeeds.

### Test: Health Check Remains Public
- **Maps to AC:** AC-10
- **Type:** HTTP Integration
- **Description:** Verifies `GET /healthz` does not require a Cognito token or device token.
- **Given:** No Authorization header and fail-closed auth configuration.
- **When:** The request calls `GET /healthz`.
- **Then:** The backend returns the normal health response.
- **External Dependencies:** None.
- **Bootstrapping Required:** No.
- **Minimal Stub(s):** None; route already exists.
- **Meaningful Red Signal:** Test fails if health returns unauthorized.

### Test: Protected Human Route Requires Auth
- **Maps to AC:** AC-11
- **Type:** HTTP Integration
- **Description:** Verifies every non-health human app/API route denies requests without a valid Cognito Bearer token.
- **Given:** No Authorization header.
- **When:** Requests call `GET /api/me`, user-management routes, and other human API routes.
- **Then:** Each protected route returns unauthorized and does not call application services.
- **External Dependencies:** Fake fail-closed authenticator.
- **Bootstrapping Required:** Partially.
- **Minimal Stub(s):** Auth middleware/route wrapper in `server/internal/httpapi/auth.go` or equivalent; route inventory must distinguish public, human, and device-token routes.
- **Meaningful Red Signal:** Test fails because any protected route succeeds without auth.

### Test: Production Cognito Config Fails Closed
- **Maps to AC:** AC-11
- **Type:** Unit
- **Description:** Verifies production startup/configuration rejects missing Cognito settings while explicit development auth mode is allowed only behind environment flags.
- **Given:** Production configuration without required Cognito user pool, client ID, issuer/domain, region, and callback settings.
- **When:** Config validation runs.
- **Then:** The backend reports invalid configuration and does not install permissive auth.
- **External Dependencies:** None.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/config/config.go` -> Cognito and dev-auth fields plus `func (c Config) ValidateAuth() error`.
- **Meaningful Red Signal:** Test fails because production config silently starts without Cognito validation.

### Test: Device Pairing Exchanges Code Once
- **Maps to AC:** AC-12
- **Type:** Integration
- **Description:** Verifies an active linked user can generate a short-lived pairing code and the Mac sync client can exchange it once for a high-entropy device token.
- **Given:** An active linked user creates a pairing code and the sync client submits the code before expiry with device metadata.
- **When:** The exchange endpoint is called.
- **Then:** The backend returns the raw device token once, stores only its hash, associates the device with the local user, and marks the pairing code consumed.
- **External Dependencies:** Fake token generator for service tests; Testcontainers for repository tests.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/devices/service.go` -> `CreatePairingCode` and `ExchangePairingCode`; `server/internal/domain/models.go` -> `SyncDevice` and `DevicePairingCode`.
- **Meaningful Red Signal:** Test fails because no token is returned, raw token is stored, or the same pairing code can be exchanged twice.

### Test: Expired Pairing Code Is Rejected
- **Maps to AC:** AC-13
- **Type:** Unit
- **Description:** Verifies a pairing code older than 10 minutes cannot be exchanged.
- **Given:** A pairing code created more than 10 minutes before the fake clock time.
- **When:** The sync client attempts exchange.
- **Then:** The backend rejects the exchange and does not create a device token.
- **External Dependencies:** Fake clock and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same device service and domain stubs as pairing exchange.
- **Meaningful Red Signal:** Test fails because expired codes produce device tokens.

### Test: Pairing Boundary Expires At Ten Minutes
- **Maps to AC:** AC-13
- **Type:** Unit
- **Description:** Verifies pairing code boundary behavior just before, exactly at, and after `created_at + 10 minutes`.
- **Given:** Pairing codes created at controlled offsets.
- **When:** Exchange is attempted at each boundary point.
- **Then:** Only the code before the boundary succeeds.
- **External Dependencies:** Fake clock and fake repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same device service and clock stubs as expired pairing-code test.
- **Meaningful Red Signal:** Test fails because exactly-10-minute codes are accepted or boundary behavior is inconsistent.

### Test: Device Sync Ingest Derives Owner From Token
- **Maps to AC:** AC-14, AC-15
- **Type:** HTTP Integration
- **Description:** Verifies sync ingestion authenticates with a device token and stamps records with the token-derived local user, not request-provided ownership.
- **Given:** A valid active device token associated with user A.
- **When:** The sync client posts a message batch containing no `user_id` or a malicious `user_id` for user B.
- **Then:** The backend uses user A as owner and ignores or rejects the submitted `user_id`.
- **External Dependencies:** Fake device authenticator/repository.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/httpapi/device_auth.go` -> device authenticator; update `POST /api/email/messages:batch` to require device auth and attach owner context.
- **Meaningful Red Signal:** Test fails because ingestion remains public or trusts submitted `user_id`.

### Test: Revoked Device Token Is Denied
- **Maps to AC:** AC-16
- **Type:** Integration
- **Description:** Verifies a revoked device token cannot authenticate sync requests.
- **Given:** A device token hash exists but the device is revoked.
- **When:** The sync client uses the raw token.
- **Then:** The backend denies the request and does not ingest data.
- **External Dependencies:** Fake repository for service tests; Testcontainers for hash lookup.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/devices/service.go` -> `AuthenticateDeviceToken(ctx context.Context, rawToken string) (domain.SyncDevice, error)`.
- **Meaningful Red Signal:** Test fails because revoked tokens authenticate.

### Test: User Manages Only Own Devices
- **Maps to AC:** AC-17
- **Type:** HTTP Integration
- **Description:** Verifies an active linked user can list, add, and revoke only devices owned by that user.
- **Given:** User A and user B each have devices.
- **When:** User A lists devices, creates a pairing code, revokes own device, and attempts to revoke user B's device.
- **Then:** User A sees only own devices, can manage own records, and is forbidden from managing user B's devices.
- **External Dependencies:** Fake authenticator and fake device service.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `server/internal/httpapi/device_routes.go` -> routes for list, create pairing code, and revoke own device.
- **Meaningful Red Signal:** Test fails because cross-user device data is visible or mutable.

### Test: Super Admin Manages All Devices
- **Maps to AC:** AC-18
- **Type:** HTTP Integration
- **Description:** Verifies an active super admin can view and revoke sync devices for all users.
- **Given:** A linked active `super_admin` and devices across multiple users.
- **When:** The super admin calls global device-management list and revoke endpoints.
- **Then:** The backend returns all devices and revokes the selected device regardless of owner.
- **External Dependencies:** Fake authenticator and fake device service.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Same device route and service stubs as own-device management, with admin-capable list/revoke methods.
- **Meaningful Red Signal:** Test fails because super admins are restricted to own devices or revocation is not applied.

### Test: Device Token Stored In Keychain
- **Maps to AC:** AC-12, AC-14
- **Type:** Client Unit
- **Description:** Verifies the Mac sync client stores and reads the device token through a Keychain-backed token store abstraction instead of plaintext config or logs.
- **Given:** A fake token store and a successful pairing exchange.
- **When:** The client saves the returned device token and later uploads a batch.
- **Then:** The raw token is stored through the token store and sent only as an Authorization bearer secret for sync requests.
- **External Dependencies:** Mocked Keychain/token store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `client/internal/auth/token_store.go` -> `type TokenStore interface { SaveDeviceToken(token string) error; DeviceToken() (string, error); DeleteDeviceToken() error }`.
- **Meaningful Red Signal:** Test fails because the client has no token store or uploads without a device token.

---

## Concrete Test Placement
- `server/internal/auth/cognito_test.go`: Cognito claim validation, fail-closed token handling, dev-auth gating.
- `server/internal/auth/service_test.go`: human authentication, unprovisioned access, invite acceptance with Cognito, bootstrap admin behavior, linked-email protection.
- `server/internal/httpapi/auth_routes_test.go`: public health, protected route auth requirement, `/api/me`, account-not-provisioned response mapping.
- `server/internal/devices/service_test.go`: pairing code creation/exchange, 10-minute expiry, token hashing, revocation, own/admin device authorization.
- `server/internal/httpapi/device_routes_test.go`: sync-device UI APIs and device-token sync ingest authorization.
- `server/tests/integration/auth_repository_test.go`: `cognito_sub` uniqueness, bootstrap race protection, invite acceptance persistence.
- `server/tests/integration/device_repository_test.go`: pairing-code single-use exchange, hashed token lookup, revoked-token denial, owner stamping.
- `client/internal/api/client_test.go`: device-token Authorization header and upload error handling.
- `client/internal/auth/token_store_test.go`: Keychain token-store abstraction behavior with a fake implementation.
- `frontend/src/auth/*.test.tsx` only if Vitest + React Testing Library are added: signed-out redirect, active user state, active super-admin state, unprovisioned state, no preview role toggle.

---

## Bootstrap Contract Summary
- [ ] Cognito config stubs: `server/internal/config/config.go` -> Cognito user pool ID, client ID/audience, issuer/domain, region, callback/sign-out URLs, explicit dev-auth mode, `BOOTSTRAP_SUPER_ADMIN_EMAIL`, and auth validation function.
- [ ] Domain stubs: `server/internal/domain/models.go` -> `User.CognitoSub string`, `SyncDevice`, `DevicePairingCode`, device status/revocation fields, token hash fields.
- [ ] Auth service stubs: `server/internal/auth/cognito.go`, `server/internal/auth/service.go`, `server/internal/auth/bootstrap.go`, and typed auth errors.
- [ ] Repository stubs: linked-user lookup by `cognito_sub`, bootstrap transaction, invite acceptance with Cognito link, device CRUD, pairing-code exchange, token hash lookup.
- [ ] HTTP stubs: human auth middleware/authenticator, device-token authenticator, auth-aware `/api/me`, invite acceptance requiring Cognito token, sync-device routes, protected route classification.
- [ ] Frontend stubs: Amplify auth adapter, auth provider/state model, sign-in/sign-out controls, unprovisioned/access-denied state, removal of preview role toggle.
- [ ] Client stubs: device pairing API methods, token-store interface, Keychain-backed implementation shell, authenticated upload request path.
- Rule: After bootstrap, tests must fail because behavior is not implemented or assertions are wrong, not because packages, routes, or symbols are missing.

---

## Edge Case Tests
- [ ] Invalid Cognito issuer, audience/client ID, expiration, signature, `token_use`, missing `sub`, missing email, or `email_verified=false` is denied.
- [ ] Disabled local users are denied even with otherwise valid unexpired Cognito tokens.
- [ ] Unprovisioned Cognito users cannot access the app except during valid invite acceptance.
- [ ] Invite token is stored only in browser session storage and is not passed through Cognito callback URLs.
- [ ] Invite acceptance rejects email mismatch after case/whitespace normalization.
- [ ] Invite acceptance never sends or stores a password in the backend.
- [ ] Production fails closed without required Cognito configuration.
- [ ] Explicit development auth mode cannot be enabled accidentally in production.
- [ ] Bootstrap admin creation is concurrency-safe.
- [ ] Linked users cannot have their email changed.
- [ ] Pairing codes are single-use and invalid at or after 10 minutes.
- [ ] Device tokens are high entropy, returned only once, stored hashed server-side, and accepted without automatic expiry until revoked.
- [ ] Revoked device tokens cannot upload or rotate.
- [ ] Sync payload `user_id` is ignored or rejected; owner always comes from the device token.
- [ ] Normal users cannot list or revoke another user's devices.
- [ ] Super admins can list/revoke all devices without using Cognito groups as role source.

---

## Open Questions
- What exact Cognito hosted domain, user pool ID, app client ID, region, callback URL, and sign-out URL will be configured per environment?
- What production `BOOTSTRAP_SUPER_ADMIN_EMAIL` should be used for first setup?
- Which exact device metadata fields should be required during pairing?
- Should pairing-code and device-token route names follow `/api/sync-devices/...` or another route convention?
- Should frontend Vitest + React Testing Library be added in this authentication phase, or should frontend verification remain build-only?

## Status
[x] Draft  [x] Reviewed  [x] Approved
