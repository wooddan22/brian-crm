# Phase 3: Device Pairing, Device Tokens, And Sync Ingest Backend

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-03.md`

## Goal
Implement backend sync-device authentication and management. Local Mac sync clients must use backend-issued device tokens; sync ownership must be derived from the validated token and never from client-submitted user identity.

## In Scope
- Sync-device and pairing-code domain models.
- Device service with pairing-code create/exchange, token generation/hash lookup, token authentication, revocation, rotation-ready boundaries, and own/admin authorization.
- Postgres tables and repository for sync devices, pairing codes, token hashes, and revocation.
- HTTP routes for own-device management, admin device management, pairing-code exchange, and device-token sync ingest.
- Protection of `POST /api/email/messages:batch` with device-token auth.

## Out Of Scope
- Mac client token storage and pairing command behavior.
- Frontend sync-device management UI.
- Full message persistence or AI processing beyond proving owner derivation at the route/service boundary.
- Automatic token expiry or scheduled rotation.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `server/internal/domain/models.go`
  - `SyncDevice`, `DevicePairingCode`, device status/revocation fields, and optional device metadata fields.
- `server/internal/devices/errors.go`
  - Sentinel errors for invalid pairing code, expired pairing code, revoked token, forbidden, validation, and not implemented.
- `server/internal/devices/clock.go`
  - `Clock` interface and `SystemClock`.
- `server/internal/devices/tokens.go`
  - Token generator and hasher interfaces with not-implemented concrete placeholders.
- `server/internal/devices/repository.go`
  - Repository interface for create/list/revoke devices, create/consume pairing code, find by token hash, and update last used.
- `server/internal/devices/service.go`
  - Method signatures:
    - `CreatePairingCode(ctx context.Context, actor domain.User, input CreatePairingCodeInput) (domain.DevicePairingCode, error)`
    - `ExchangePairingCode(ctx context.Context, code string, metadata DeviceMetadata) (ExchangeResult, error)`
    - `AuthenticateDeviceToken(ctx context.Context, rawToken string) (domain.SyncDevice, error)`
    - `ListOwnDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error)`
    - `ListAllDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error)`
    - `RevokeDevice(ctx context.Context, actor domain.User, deviceID domain.ID) error`
- `server/internal/httpapi/device_auth.go`
  - Device authenticator and owner context stubs.
- `server/internal/httpapi/device_routes.go`
  - Route registration stubs for own/admin devices and pairing-code exchange.
- `server/internal/storage/postgres/device_repository.go`
  - Repository method stubs.
- `server/migrations/0004_sync_devices.sql`
  - Add device and pairing tables.
- `server/internal/storage/postgres/schema.go`
  - Register `server/migrations/0004_sync_devices.sql` after `server/migrations/0003_authentication.sql`.

Do not add pairing expiry, token hashing, revocation, authorization checks, or sync owner-stamping logic before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./server/internal/devices ./server/internal/httpapi
go test -tags=integration ./server/tests/integration -run 'Device|Sync'
```

Expected red signal:
- Not-implemented or assertion failures for missing pairing exchange behavior, expired-code rejection, token hash lookup, revoked token denial, own/admin authorization, or sync owner derivation.

If failures are missing routes, missing methods, or import errors, correct only scaffold.

## Implementation Notes
- Pairing-code lifetime defaults to 10 minutes. A code is valid only before `created_at + 10 minutes`; exactly at the boundary is expired.
- Pairing codes must be single-use. Consume and create device token in one transaction.
- Device token raw values must be high-entropy random values returned only once at exchange or rotation.
- Server stores only a lookup-safe hash of the token. Prefer HMAC-SHA256 with a server secret for lookup; document config expectations if this is selected.
- Device tokens do not expire automatically in v1.
- Revocation sets `revoked_at` or equivalent status and prevents future auth.
- Own-device routes require active linked human user. Normal users may only list/revoke their own devices.
- Admin routes require active local `super_admin`.
- Pairing-code exchange is not human-authenticated; the pairing code itself must be short-lived and single-use.
- `POST /api/email/messages:batch` must use device auth, derive owner `user_id` from the device, and ignore or reject any submitted `user_id`.

## Phase Tests And Exit Criteria
- [ ] `server/internal/devices/service_test.go` verifies an active linked user can create a pairing code.
- [ ] `server/internal/devices/service_test.go` verifies pairing exchange returns raw token once and stores only hash through repository.
- [ ] `server/internal/devices/service_test.go` verifies pairing codes older than 10 minutes are rejected.
- [ ] `server/internal/devices/service_test.go` verifies exactly-at-10-minute boundary is rejected and just-before boundary is accepted.
- [ ] `server/internal/devices/service_test.go` verifies revoked device tokens cannot authenticate.
- [ ] `server/internal/devices/service_test.go` verifies normal users manage only own devices.
- [ ] `server/internal/devices/service_test.go` verifies super admins can list and revoke all devices.
- [ ] `server/internal/httpapi/device_routes_test.go` verifies own-device routes, admin-device routes, and forbidden cross-user revoke behavior.
- [ ] `server/internal/httpapi/device_routes_test.go` verifies sync ingest requires device token and derives owner from device token.
- [ ] `server/tests/integration/device_repository_test.go` verifies pairing-code single-use exchange.
- [ ] `server/tests/integration/device_repository_test.go` verifies token hash lookup and revoked-token denial.
- [ ] `go test ./server/...` passes.
- [ ] `go test -tags=integration ./server/tests/integration` passes where Docker/Testcontainers is available.

## Handoff Notes
Phase 4 may assume backend pairing-code exchange and device-token authenticated upload endpoints exist. Phase 5 and Phase 6 may assume human users can create pairing codes and manage devices through the planned HTTP API.
