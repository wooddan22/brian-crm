# Phase 6: Frontend Sync Devices UI And Final Integration

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-06.md`

## Goal
Expose sync-device management in the authenticated frontend and complete final regression checks across server, client, frontend, and integration tests.

## In Scope
- Frontend sync-device API client.
- Active user UI for listing own devices, creating pairing codes, and revoking own devices.
- Super-admin UI for listing and revoking all devices.
- Auth-state integration so device UI appears only for active authenticated users.
- Final full-suite regression checks.

## Out Of Scope
- Backend device-token logic. Phase 3 owns it.
- Mac client token storage. Phase 4 owns it.
- Live Cognito Hosted UI E2E.
- In-app notifications or emails on device revocation.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `frontend/src/api/devices.ts`
  - DTOs and function signatures:
    - `listOwnDevices(): Promise<SyncDeviceDTO[]>`
    - `createPairingCode(input?: CreatePairingCodeRequest): Promise<DevicePairingCodeDTO>`
    - `revokeOwnDevice(id: string): Promise<void>`
    - `listAllDevices(): Promise<SyncDeviceDTO[]>`
    - `revokeAnyDevice(id: string): Promise<void>`
- `frontend/src/components/sync-devices/SyncDevicesView.tsx`
  - Component shell accepting current user or using authenticated API helpers.
- `frontend/src/components/sync-devices/AdminSyncDevicesView.tsx`
  - Component shell for super-admin device management.
- `frontend/src/App.tsx`
  - Placeholder integration points behind authenticated state.

Do not add list loading, pairing-code creation, revocation behavior, cross-role visibility behavior, or API calls before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
npm test -- --run
npm run build
go test ./server/internal/httpapi ./server/internal/devices
```

Expected red signal:
- Frontend tests fail because device lists do not load, pairing codes are not created, revocation is not wired, or admin/own visibility is not enforced.

If failures are missing components, TypeScript imports, or test setup issues, correct only scaffold.

## Implementation Notes
- Reuse `frontend/src/api/http.ts` from Phase 5 so all device-management requests include human bearer auth.
- Own-device UI should call:
  - `GET /api/sync-devices`
  - `POST /api/sync-devices/pairing-codes`
  - `DELETE /api/sync-devices/{id}`
- Super-admin UI should call:
  - `GET /api/admin/sync-devices`
  - `DELETE /api/admin/sync-devices/{id}`
- Show raw pairing code only at creation time. After refresh, users should see device records, not reusable codes.
- Device rows should expose useful metadata if present: device name, hostname, OS version, app version, created time, last used time, revoked status.
- Normal users must not see admin all-device UI. Backend authorization remains authoritative.
- Keep layout consistent with current dashboard and user-management components.

## Phase Tests And Exit Criteria
- [ ] Frontend test verifies active users can load own devices.
- [ ] Frontend test verifies active users can create a pairing code and see it once.
- [ ] Frontend test verifies active users can revoke own devices.
- [ ] Frontend test verifies normal users do not see all-device admin controls.
- [ ] Frontend test verifies super admins can load all devices.
- [ ] Frontend test verifies super admins can revoke any listed device.
- [ ] `npm test -- --run` passes from `frontend/`.
- [ ] `npm run build` passes from `frontend/`.
- [ ] `go test ./server/...` passes.
- [ ] `go test ./client/...` passes.
- [ ] `go test -tags=integration ./server/tests/integration` passes where Docker/Testcontainers is available.

## Final Acceptance Checklist
- [ ] Cognito Hosted UI sign-in path replaces preview auth.
- [ ] Human API calls send Cognito ID tokens as bearer auth.
- [ ] Backend validates Cognito ID-token claims and fails closed.
- [ ] Local role and active status drive authorization.
- [ ] Unprovisioned users receive structured denial.
- [ ] Bootstrap super admin is one-time and race-safe.
- [ ] Invite acceptance links Cognito identity and requires matching verified email.
- [ ] Linked-user email changes are blocked.
- [ ] `GET /healthz` remains public.
- [ ] Non-health human routes require auth unless explicitly device-token routes.
- [ ] Device pairing codes expire quickly and exchange once.
- [ ] Device tokens are high entropy, stored hashed server-side, revocable, and non-expiring in v1.
- [ ] Sync ingest derives owner from device token.
- [ ] Users manage only own devices; super admins manage all devices.
- [ ] Mac client stores device token through Keychain boundary and sends bearer token on upload.

## Handoff Notes
After this phase, the feature should be ready for human review, environment-specific Cognito configuration, and any optional live Cognito smoke test outside the default test suite.
