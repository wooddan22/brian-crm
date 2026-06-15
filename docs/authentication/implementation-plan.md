# Implementation Plan: Authentication

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- Output File: `docs/authentication/implementation-plan.md`

## Inputs
- Requirements Document: `docs/authentication/requirements.md`
- Testing Strategy: `docs/authentication/testing-strategy.md`
- Codebase Analysis: `docs/authentication/qa-codebase-analysis.md`

## Architecture Notes
The repository is a Go workspace with separate `server`, `client`, and React/Vite frontend areas. Backend HTTP wiring is dependency-injected through `httpapi.NewRouter(Dependencies{...})`; protected user-management routes already use a small `Authenticator` boundary and map package sentinel errors to JSON responses. User-management service and repository tests use package-local fakes, while persistence invariants live in `server/tests/integration` behind the `integration` build tag and Postgres Testcontainers.

Authentication should extend those patterns rather than replace them. Human auth belongs in a new `server/internal/auth` package that validates Cognito ID tokens, resolves local active users, handles one-time bootstrap admin creation, and exposes an `httpapi.Authenticator` implementation. Local user management remains responsible for local roles, active status, profile updates, invitations, and last-super-admin protections. Sync-device auth belongs in a separate `server/internal/devices` package because device tokens, pairing codes, revocation, and token-derived ownership have different lifecycle and authorization rules than human users.

Frontend changes should introduce a small auth adapter around AWS Amplify Auth, an auth provider/state model, and bearer-token injection in the API layer. The current preview role toggle should be removed once real signed-out, active user, active super admin, and unprovisioned states are wired. The local Mac sync client should add a token-store interface and platform implementation boundary so unit tests can use fakes while production macOS stores device tokens in Keychain.

---

## File Manifest

### New Files
- `server/internal/auth/claims.go` - Cognito ID-token claim model and validation helpers.
- `server/internal/auth/cognito.go` - Cognito/JWKS-backed ID-token validator implementing `ValidateIDToken`.
- `server/internal/auth/service.go` - Human authentication service that validates bearer tokens, resolves local users, denies inactive/unprovisioned users, and delegates bootstrap.
- `server/internal/auth/bootstrap.go` - One-time bootstrap super-admin rules and repository call flow.
- `server/internal/auth/errors.go` - Typed auth errors such as unauthorized, account-not-provisioned, invite-email-mismatch, and invalid config.
- `server/internal/auth/repository.go` - Repository interface for linked-user lookup, Cognito linking, and transactional bootstrap.
- `server/internal/auth/cognito_test.go` - Table-driven token and claim validation tests.
- `server/internal/auth/service_test.go` - Human auth, unprovisioned response, invite Cognito linking, bootstrap, linked-email protection, and dev-auth gating tests.
- `server/internal/devices/clock.go` - Device-service clock interface and system clock.
- `server/internal/devices/errors.go` - Typed device errors for invalid code, expired code, revoked token, forbidden access, and validation failures.
- `server/internal/devices/repository.go` - Device repository interface for pairing codes, token hashes, revocation, rotation, and list scopes.
- `server/internal/devices/service.go` - Pairing-code creation/exchange, token hashing, device authentication, list/revoke/rotate authorization.
- `server/internal/devices/tokens.go` - High-entropy random token generation and token-hash abstraction.
- `server/internal/devices/service_test.go` - Pairing, expiry boundary, token hashing, revocation, and own/admin authorization tests.
- `server/internal/httpapi/auth_routes_test.go` - HTTP tests for public health, protected human routes, `/api/me`, and account-not-provisioned responses.
- `server/internal/httpapi/device_auth.go` - Device-token request authentication and owner context attachment for sync routes.
- `server/internal/httpapi/device_routes.go` - Sync-device management routes for users and super admins plus pairing-code exchange.
- `server/internal/httpapi/device_routes_test.go` - HTTP tests for device management and device-token sync ingest authorization.
- `server/internal/storage/postgres/auth_repository.go` - Auth-specific methods on the Postgres repository for `cognito_sub`, Cognito invite acceptance, and bootstrap transactions.
- `server/internal/storage/postgres/device_repository.go` - Postgres persistence for sync devices, pairing codes, token hashes, revocation, rotation, and owner lookups.
- `server/migrations/0003_authentication.sql` - Adds `users.cognito_sub`, linked-user indexes, and auth-related constraints.
- `server/migrations/0004_sync_devices.sql` - Adds sync-device tables, pairing-code tables, token-hash indexes, revocation fields, and device constraints.
- `server/tests/integration/auth_repository_test.go` - Postgres tests for `cognito_sub` uniqueness, invite linking, and bootstrap race protection.
- `server/tests/integration/device_repository_test.go` - Postgres tests for pairing single-use exchange, hashed token lookup, revoked-token denial, and owner stamping.
- `client/internal/auth/token_store.go` - Token-store interface and in-memory test helper boundary.
- `client/internal/auth/keychain_darwin.go` - macOS Keychain-backed device token store.
- `client/internal/auth/token_store_other.go` - Non-darwin placeholder implementation returning a clear unsupported error.
- `client/internal/auth/token_store_test.go` - Token-store behavior tests using fakes.
- `client/internal/api/client_test.go` - Device-token Authorization header and upload error handling tests.
- `frontend/src/auth/config.ts` - Frontend Cognito/Amplify configuration reader and validation.
- `frontend/src/auth/cognito.ts` - Browser Auth adapter around Amplify Hosted UI sign-in/sign-out and ID-token retrieval.
- `frontend/src/auth/AuthProvider.tsx` - Auth state provider for signed-out, loading, provisioned, super-admin, and unprovisioned states.
- `frontend/src/auth/useAuth.ts` - Small hook for accessing auth state and commands.
- `frontend/src/auth/AuthProvider.test.tsx` - Frontend tests for auth state rendering and sign-in redirect behavior.
- `frontend/src/api/http.ts` - Shared API request helper with bearer-token injection and structured error parsing.
- `frontend/src/api/devices.ts` - Sync-device API client and DTO types.
- `frontend/src/components/auth/AcceptInviteView.tsx` - Invite token session-storage flow and post-Cognito invite completion form.
- `frontend/src/components/auth/AuthGate.tsx` - App gate for signed-out, loading, unprovisioned, and authenticated states.
- `frontend/src/components/sync-devices/SyncDevicesView.tsx` - Own-device list, pairing-code creation, and revoke UI.
- `frontend/src/components/sync-devices/AdminSyncDevicesView.tsx` - Super-admin all-device management UI.

### Modified Files
- `server/internal/domain/models.go` - Add `User.CognitoSub`, `SyncDevice`, `DevicePairingCode`, device metadata/status fields, and any ownership context types.
- `server/internal/config/config.go` - Add Cognito, dev-auth, bootstrap admin, pairing expiry, and device-token config plus fail-closed validation.
- `server/internal/users/errors.go` - Add or align validation errors needed by linked-email and invite Cognito flow.
- `server/internal/users/repository.go` - Add linked-email/Cognito-aware repository methods only where user service must enforce local profile rules.
- `server/internal/users/service.go` - Require name and phone on invite acceptance, reject email changes for linked users, and preserve local role/active source of truth.
- `server/internal/httpapi/auth.go` - Keep the existing `Authenticator` interface and add structured error helpers for auth-specific failures.
- `server/internal/httpapi/routes.go` - Register public, human-protected, and device-token routes explicitly.
- `server/internal/httpapi/user_routes.go` - Route invite acceptance through Cognito-authenticated acceptance, remove backend password handling, and return structured account-not-provisioned errors.
- `server/internal/storage/postgres/schema.go` - Add `server/migrations/0003_authentication.sql` and `server/migrations/0004_sync_devices.sql` to `MigrationFiles` in phase order.
- `server/internal/storage/postgres/user_repository.go` - Scan/write `cognito_sub`, prevent linked-user email conflicts, and keep invitation transactions compatible with Cognito linking.
- `server/cmd/api/main.go` - Validate auth config, wire Cognito validator/auth service, dev auth only behind flags, user repository, and device service.
- `client/internal/api/client.go` - Add pairing exchange methods, optional device-token provider, and `Authorization: Bearer <device-token>` on sync uploads.
- `client/internal/sync/run.go` - Load device token from token store before upload and expose pairing flow entry points where CLI config supports it.
- `frontend/package.json` - Add `aws-amplify` runtime dependency and Vitest/React Testing Library dev dependencies.
- `frontend/vite.config.ts` - Add Vitest configuration if frontend tests are introduced in this feature.
- `frontend/src/api/users.ts` - Move request plumbing to `api/http.ts`, remove cookie credentials as auth source, and update invite acceptance payload to omit password.
- `frontend/src/App.tsx` - Remove preview role toggle, wrap main UI in `AuthGate`, render user management only for local `super_admin`, render own profile and sync devices for active users.
- `frontend/src/main.tsx` - Wrap the app in `AuthProvider`.
- `frontend/src/components/user-management/UserManagementView.tsx` - Add admin access only through authenticated local role and link to admin device management if needed.

---

## Technical Approach

### Configuration
Add server config fields for Cognito issuer/user pool ID, app client ID/audience, region, hosted domain, callback URL, sign-out URL, explicit development auth mode, bootstrap super-admin email, pairing-code lifetime, and device-token hash secret if an HMAC lookup hash is selected. `Config.ValidateAuth()` must fail closed for production when required Cognito settings are absent. Development auth must require an explicit environment flag and must not be enabled implicitly by missing Cognito values.

Frontend config should read Vite environment variables for Cognito Hosted UI and Amplify Auth. Missing frontend Cognito config should produce a signed-out/config-error state instead of silently using preview users.

### Human Auth
Use Authorization Code + PKCE through the frontend Amplify Auth adapter. The browser sends the Cognito ID token as `Authorization: Bearer <token>` for human API calls. Backend `server/internal/auth.Validator` validates issuer, audience/client ID, expiry, signature, `token_use=id`, `sub`, `email`, and `email_verified=true`.

`auth.Service.AuthenticateHuman(ctx, rawToken)` should:
- Validate the ID token.
- Normalize verified email.
- Find an active local user by `cognito_sub`.
- Deny inactive users even with valid Cognito tokens.
- Return structured account-not-provisioned when no linked user exists and bootstrap is not allowed.
- Run bootstrap only when normalized email matches `BOOTSTRAP_SUPER_ADMIN_EMAIL` and no active super admin exists.

The existing `httpapi.Authenticator` interface can remain as `Actor(*http.Request) (domain.User, error)`, backed by a new implementation that extracts the bearer token and calls `auth.Service`.

### User And Invitation Flow
Local `role` and `active` remain the only app authorization source. User creation for login-capable users must stay invitation-only; direct backend user creation may remain for admin-managed local records if it does not grant login until linked by invite or bootstrap.

Invite acceptance becomes Cognito-authenticated:
- Route: keep `POST /api/users/invitations:accept` to avoid endpoint churn, but require a valid Cognito bearer token.
- Input: `token`, `name`, `phone`, optional `company`, optional `notes`; no password.
- Behavior: load pending invite by token hash, validate not expired, compare normalized invite email to verified Cognito email, require name and phone, link `cognito_sub`, activate local user, mark invite accepted in one transaction, and reject reuse.

Email updates for a user with non-empty `cognito_sub` must be rejected with a clear validation error. This belongs in the user service before repository writes.

### Persistence
Add `users.cognito_sub text` with a unique partial index for non-empty values. Keep normalized email generated columns and existing invitation constraints. In a separate device migration, add sync-device tables with token hash lookup, revoked timestamp/status, device metadata, owner user ID, created/last-used timestamps, and pairing-code tables with consumed/expired state.

Use repository integration tests for:
- `cognito_sub` uniqueness.
- Bootstrap race safety.
- Invite acceptance linking and single-use behavior.
- Pairing-code exchange single-use behavior.
- Token hash lookup without raw-token storage.
- Revoked-token denial.

### Device Auth And Sync
Device pairing is a two-step backend flow:
- Authenticated human user creates a short-lived pairing code, default 10 minutes.
- Sync client exchanges the code once with device metadata and receives a raw high-entropy device token.

Store only a lookup-safe hash of the device token server-side. Device tokens do not expire automatically in v1, but can be revoked and rotated. Sync ingest route `POST /api/email/messages:batch` must authenticate with the device token, derive owner from the device record, and ignore or reject any request-supplied `user_id`.

Recommended route surface:
- `GET /api/sync-devices` - active user lists own devices.
- `POST /api/sync-devices/pairing-codes` - active user creates own pairing code.
- `DELETE /api/sync-devices/{id}` - active user revokes own device.
- `GET /api/admin/sync-devices` - super admin lists all devices.
- `DELETE /api/admin/sync-devices/{id}` - super admin revokes any device.
- `POST /api/sync-devices/pairing-codes:exchange` - sync client exchanges code without human auth.

### Frontend
Add an auth gate that renders signed-out, loading, unprovisioned/access-denied, active user, and active super-admin states. Remove the preview role toggle. API requests should get ID tokens from the auth adapter and send bearer headers. User-management UI remains hidden for local `user` role but backend authorization remains authoritative.

Invite links route to `/accept-invite?token=...`. The route stores the invite token in `sessionStorage`, removes it from the visible flow before Cognito redirect, starts Hosted UI sign-in/sign-up, and after Cognito returns, submits local `name` and `phone` plus optional `company` and `notes` to the invite acceptance endpoint with the bearer ID token.

Add Vitest + React Testing Library because AC-1, role UI visibility, unprovisioned UI, and preview-toggle removal are user-facing and otherwise only build-verified today.

### Client
Add a device token store interface with macOS Keychain implementation and fake test implementations. The sync client should support pairing-code exchange and save the raw token only via the token store. Upload requests should load the device token, send it as a bearer secret, and never submit owner identity as user-controlled input.

---

## Phases

### Phase 1: Auth Foundation, Config, And Persistence
Build the backend scaffolding and persistence foundation for Cognito-linked users, fail-closed config, and human auth service boundaries. Do not implement invite acceptance or device flows in this phase.

Bootstrap Step (Allowed Scaffolding):
- Add minimal config fields and `ValidateAuth() error`.
- Add `domain.User.CognitoSub`.
- Add `server/internal/auth` package interfaces and sentinel errors with methods returning not-implemented errors.
- Add migration file and repository method stubs for linked user lookup and bootstrap.
- No business logic permitted in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/config ./server/internal/auth ./server/internal/users ./server/internal/httpapi`.
- [ ] Run `go test -tags=integration ./server/tests/integration -run 'Auth|UserRepository'`.
- [ ] Confirm failures are behavior-focused, not missing packages or imports.

Exit Criteria:
- [ ] Cognito claim validation fails closed for invalid claims.
- [ ] Production config rejects missing Cognito config; explicit dev auth is gated.
- [ ] Valid token loads active local user by `cognito_sub`.
- [ ] Unprovisioned Cognito user maps to structured account-not-provisioned.
- [ ] Bootstrap creates only first active super admin and closes after one exists.
- [ ] `cognito_sub` uniqueness and bootstrap race are covered by integration tests.

### Phase 2: Cognito Invite Acceptance And Linked User Rules
Convert invite acceptance to Cognito-authenticated linking and enforce linked-user email immutability while preserving existing invitation lifecycle behavior.

Bootstrap Step (Allowed Scaffolding):
- Add `AcceptInviteWithCognito` signature and HTTP request DTO without password.
- Add invite-email mismatch and linked-email-change errors.
- Add repository method stubs for transactional invite acceptance with `cognito_sub`.
- No acceptance, email comparison, or persistence logic in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/auth ./server/internal/users ./server/internal/httpapi`.
- [ ] Run `go test -tags=integration ./server/tests/integration -run 'Invite|AuthRepository'`.
- [ ] Confirm failures are assertion/not-implemented failures.

Exit Criteria:
- [ ] Invite acceptance validates Cognito claims and links `cognito_sub`.
- [ ] Invite acceptance requires matching normalized verified email.
- [ ] Name and phone are required; company and notes remain optional.
- [ ] Password is not accepted or submitted to backend invite acceptance.
- [ ] Linked users cannot have email changed.
- [ ] Existing invite expiry, revoke, duplicate, and single-use behavior still passes.

### Phase 3: Device Pairing, Device Tokens, And Sync Ingest Backend
Implement backend sync-device domain logic, persistence, HTTP routes, device-token authentication, and token-derived ownership for sync ingest.

Bootstrap Step (Allowed Scaffolding):
- Add `server/internal/devices` package interfaces and types.
- Add device domain models.
- Add device route stubs and device authenticator stubs.
- Add device repository stubs and migration tables.
- No pairing, hashing, revocation, authorization, or owner-stamping logic in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./server/internal/devices ./server/internal/httpapi`.
- [ ] Run `go test -tags=integration ./server/tests/integration -run 'Device|Sync'`.
- [ ] Confirm failures are behavior-focused and not missing route/import errors.

Exit Criteria:
- [ ] Pairing codes expire at 10 minutes and can be exchanged once.
- [ ] Device tokens are high entropy, returned only once, and stored only as hashes.
- [ ] Revoked device tokens cannot authenticate.
- [ ] Users can list/add/revoke only own devices.
- [ ] Super admins can list/revoke all devices.
- [ ] Sync ingest derives owner from the device token and ignores or rejects submitted `user_id`.

### Phase 4: Mac Sync Client Pairing And Token Storage
Add client-side pairing exchange, token-store abstraction, Keychain-backed storage on macOS, and bearer-token upload behavior.

Bootstrap Step (Allowed Scaffolding):
- Add `client/internal/auth.TokenStore` interface.
- Add API method signatures for pairing exchange and token-authenticated upload.
- Add platform files with unsupported placeholder for non-darwin.
- No real token persistence, Authorization header injection, or pairing behavior in bootstrap.

Red-Test Validation:
- [ ] Run `go test ./client/...`.
- [ ] Confirm failures are missing behavior or not-implemented errors.

Exit Criteria:
- [ ] Pairing exchange stores returned token through token store.
- [ ] Upload reads token from token store and sends `Authorization: Bearer <token>`.
- [ ] Upload handles non-2xx responses clearly.
- [ ] Client does not submit or control owner `user_id`.
- [ ] Keychain implementation is isolated behind the interface and fakeable in tests.

### Phase 5: Frontend Auth Adapter, Auth Gate, And Invite Flow
Add Amplify Hosted UI integration, auth provider/state handling, bearer-token API requests, invite acceptance UI, and removal of preview auth.

Bootstrap Step (Allowed Scaffolding):
- Add frontend auth adapter interface, provider shell, and test setup.
- Add shared API request helper accepting an ID-token provider.
- Add `AcceptInviteView` and `AuthGate` shells.
- No sign-in behavior, token injection, state transitions, or invite completion logic in bootstrap.

Red-Test Validation:
- [ ] Run `npm test -- --run` if Vitest is added.
- [ ] Run `npm run build`.
- [ ] Confirm test failures are behavior-focused before implementation.

Exit Criteria:
- [ ] Sign-in command invokes Amplify Hosted UI using the configured adapter.
- [ ] API calls send Cognito ID token as bearer auth.
- [ ] Signed-out, active user, active super-admin, and unprovisioned states render correctly.
- [ ] Preview role toggle is removed.
- [ ] User-management entry point is hidden for normal users.
- [ ] Invite token is stored in `sessionStorage`, not passed through Cognito callback URLs.
- [ ] Invite acceptance submits name and phone with bearer auth and no password.

### Phase 6: Frontend Sync Devices UI And Final Integration
Add user and super-admin sync-device management UI, connect it to backend APIs, and run full regression checks across backend, client, and frontend.

Bootstrap Step (Allowed Scaffolding):
- Add device API client DTOs and component shells.
- Add route/view integration placeholders behind authenticated states.
- No list, revoke, create-pairing-code, or admin-device behavior in bootstrap.

Red-Test Validation:
- [ ] Run frontend auth/device tests after scaffolding.
- [ ] Run backend route/device tests if API contracts are adjusted.
- [ ] Confirm failures are behavior-focused.

Exit Criteria:
- [ ] Active users can list own devices, create pairing codes, and revoke own devices.
- [ ] Users cannot see or revoke other users' devices.
- [ ] Super admins can view and revoke all sync devices.
- [ ] `go test ./server/...` passes.
- [ ] `go test ./client/...` passes.
- [ ] `npm run build` passes.
- [ ] `go test -tags=integration ./server/tests/integration` passes where Docker/Testcontainers is available.

---

## Risks and Open Questions
- New frontend dependencies are required for Amplify and meaningful auth UI tests: `aws-amplify`, `vitest`, React Testing Library, user-event, and jsdom. This is a deliberate pattern change because frontend auth behavior is central to the acceptance criteria.
- Backend Cognito JWT validation may require a JWT/JWK dependency. Prefer a small, well-maintained Go library with deterministic local JWKS tests; do not call live Cognito in default tests.
- Exact Cognito hosted domain, user pool ID, app client ID, region, callback URL, and sign-out URL remain environment-specific open questions.
- Production `BOOTSTRAP_SUPER_ADMIN_EMAIL` remains an operational open question.
- Device metadata fields are not fully specified. Plan for optional `name`, `hostname`, `os_version`, and `app_version` in v1 unless product requirements choose required fields.
- The recommended route names use `/api/sync-devices/...`; confirm before implementation if an existing API naming preference emerges.
- Device token hashing must support lookup without storing raw tokens. An HMAC-SHA256 lookup hash with a server secret is preferable to slow password hashing for direct lookup, but the secret becomes operationally important.
- Migration `0003_authentication.sql` is additive and should not destructively modify existing users. Backfill `cognito_sub` as null/empty and keep existing users inactive/active according to current data.
- Full live Cognito Hosted UI E2E is out of scope for default tests and should remain a manual or CI-secret-backed smoke check.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
