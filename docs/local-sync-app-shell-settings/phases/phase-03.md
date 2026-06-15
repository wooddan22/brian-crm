# Phase 3: Device-Authenticated Cloud Check And Self-Revoke Contract

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Implementation Plan: `docs/local-sync-app-shell-settings/implementation-plan.md`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Source Testing Strategy: `docs/local-sync-app-shell-settings/testing-strategy.md`
- This Phase File: `docs/local-sync-app-shell-settings/phases/phase-03.md`

## Goal
Add the narrow cloud API contract the native app needs after pairing: device-token-authenticated connection check and device self-revocation.

## Scope
- Add a lightweight device-token-authenticated endpoint that verifies reachability and authentication.
- Add a device-token-authenticated self-revoke endpoint for the current sync device.
- Add client API methods for Check Connection and self-revoke.
- Map revoked/unauthorized and unreachable cloud outcomes into client-visible result types.
- Keep these operations separate from message upload and local extraction.

## Files

### New Files
- `client/internal/api/device_connection_test.go` - Client check/revoke API tests.

### Modified Files
- `server/internal/httpapi/device_routes.go` - Register current-device check and self-revoke routes.
- `server/internal/httpapi/device_routes_test.go` - Add route tests for device bearer auth, current-device status, revoked token, and self-revoke.
- `server/internal/devices/service.go` - Add service method for authenticated-device self-revoke if repository ownership requires it.
- `server/internal/devices/repository.go` - Add repository method only if existing revoke APIs cannot safely support self-revoke.
- `server/internal/devices/service_test.go` - Add service tests for self-revoke by authenticated device.
- `server/internal/storage/postgres/device_repository.go` - Implement repository addition if needed.
- `server/tests/integration/device_repository_test.go` - Add integration coverage for any repository addition.
- `client/internal/api/client.go` - Add `CheckDeviceConnection` and `RevokeCurrentDevice` or equivalent methods.

## Bootstrap Step (Allowed Scaffolding)
Create only:
- Route registrations and handlers that authenticate using existing device bearer auth and return not implemented.
- Client method signatures and DTOs.
- Service/repository signatures if required.

Suggested HTTP surface:
- `GET /api/sync-devices/current` returns current device metadata/status for a valid device bearer token.
- `DELETE /api/sync-devices/current` revokes the authenticated device and returns `204 No Content`.

Do not add app facade Check Connection, local SQLite status history, Wails UI, scheduler, extraction, or upload behavior in this phase.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./server/internal/httpapi ./server/internal/devices
go test ./client/...
```

Run integration tests only if repository signatures change:
```sh
go test -tags=integration ./server/tests/integration
```

Expected red signal:
- Not-implemented errors or assertion failures for current-device response shape, unauthorized mapping, self-revoke behavior, or client request shape.

## Required Tests
- `TestCurrentDeviceRequiresDeviceToken`
  - Missing/invalid token returns `401`.
  - Device service check is not called on missing auth.
- `TestCurrentDeviceReturnsAuthenticatedDevice`
  - Valid bearer token returns current device ID/name/metadata and last-used information.
- `TestCurrentDeviceRevokedTokenIsUnauthorized`
  - Revoked token maps to request-level unauthorized response.
- `TestCurrentDeviceSelfRevoke`
  - Valid bearer token revokes that same device and returns `204`.
- `TestClientCheckDeviceConnectionUsesBearerToken`
  - Client loads token and sends `Authorization: Bearer`.
  - Unauthorized/revoked responses map to a clear client result.
- `TestClientRevokeCurrentDeviceUsesBearerToken`
  - Client calls the selected self-revoke endpoint.
  - Network errors remain distinguishable from unauthorized responses.

## Implementation Notes
- Reuse `NewDeviceBearerAuthenticator` and existing token hashing/authentication paths.
- Do not use user-authenticated revoke routes for the native app. The app does not have a human Cognito bearer token.
- Avoid returning the raw token or token hash from current-device responses.
- If `AuthenticateDeviceToken` updates `last_used_at`, document and test whether Check Connection should update it.
- Keep all message upload routes untouched.

## Phase Tests And Exit Criteria
- [ ] `go test ./server/internal/httpapi ./server/internal/devices` passes.
- [ ] `go test ./client/...` passes.
- [ ] Integration tests pass if repository code changed.
- [ ] Device-token check endpoint distinguishes valid, missing, and revoked tokens.
- [ ] Device self-revoke endpoint revokes only the authenticated device.
- [ ] Client methods do not scan local mail, read iMessage, or upload messages.

## Handoff Notes
Phase 4 should consume the client check method through an interface so acceptance tests can use fakes and `httptest`. Phase 6 should consume the self-revoke method for online/offline disconnect behavior.
