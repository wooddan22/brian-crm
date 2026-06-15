# Phase 4: Mac Sync Client Pairing And Token Storage

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-04.md`

## Goal
Update the local Mac sync client to pair with the backend, store the returned device token through a Keychain-backed abstraction, and send the token as bearer auth for sync uploads.

## In Scope
- Client token-store interface.
- macOS Keychain-backed token-store implementation boundary.
- Fake token store for tests.
- Pairing-code exchange API method.
- Upload `Authorization: Bearer <device-token>` header.
- Sync runner loads device token before upload.
- Clear non-2xx upload and pairing errors.

## Out Of Scope
- Backend device-token routes. Those are Phase 3.
- Frontend device-management UI. That is Phase 6.
- Full CLI command redesign unless a minimal command/config hook is necessary to exercise pairing.
- Automatic device-token rotation schedules.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `client/internal/auth/token_store.go`
  - `type TokenStore interface { SaveDeviceToken(token string) error; DeviceToken() (string, error); DeleteDeviceToken() error }`.
- `client/internal/auth/keychain_darwin.go`
  - `type KeychainTokenStore struct { Service string; Account string }` with methods returning unsupported/not implemented.
- `client/internal/auth/token_store_other.go`
  - Non-darwin implementation returning a clear unsupported error.
- `client/internal/api/client.go`
  - Add `DeviceTokenProvider func() (string, error)` or equivalent field.
  - Add `ExchangePairingCode(code string, metadata DeviceMetadata) (string, error)` signature returning not implemented.
- `client/internal/sync/run.go`
  - Add config fields for token store only as necessary, with not-implemented behavior.
- `client/internal/api/client_test.go`
  - Tests may reference the new API signatures.
- `client/internal/auth/token_store_test.go`
  - Tests may use fake token store types.

Do not add real Keychain calls, token persistence, pairing exchange logic, or Authorization header injection before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
go test ./client/...
```

Expected red signal:
- Not-implemented or assertion failures for missing token-store save/read behavior, missing Authorization header, missing pairing exchange behavior, or missing upload error handling.

If failures are compile errors, missing build tags, or missing platform files, stop and correct scaffold only.

## Implementation Notes
- Keep token storage behind `TokenStore`; tests should not call macOS Keychain.
- On darwin, use a Keychain-backed implementation. If shelling out to `/usr/bin/security` is chosen, keep command construction narrow and test only the abstraction with fakes by default.
- On non-darwin, return a clear unsupported error for production Keychain storage but allow tests to use fake stores.
- `api.Client.UploadMessages` should no-op for empty message lists as it does today.
- For non-empty uploads, load the device token and send `Authorization: Bearer <token>`.
- Upload payloads should not include user-controlled owner identity. If local message types contain a user field, omit it from sync request DTOs or ignore it before JSON encoding.
- Pairing exchange should call `POST /api/sync-devices/pairing-codes:exchange` with code and device metadata, then save the returned raw token through `TokenStore`.

## Phase Tests And Exit Criteria
- [ ] `client/internal/auth/token_store_test.go` verifies a fake token store can save, read, and delete a token through the interface.
- [ ] `client/internal/api/client_test.go` verifies pairing exchange sends code and metadata to the expected endpoint and returns the raw token.
- [ ] `client/internal/api/client_test.go` verifies upload sends `Authorization: Bearer <token>`.
- [ ] `client/internal/api/client_test.go` verifies upload does not include or trust user-controlled owner `user_id`.
- [ ] `client/internal/api/client_test.go` verifies non-2xx upload responses return clear errors.
- [ ] `client/internal/sync` tests or API tests verify missing token prevents upload with a clear error.
- [ ] `go test ./client/...` passes.

## Handoff Notes
Phase 5 does not depend on this client work. Phase 6 can reference the pairing-code UI contract and assume users can enter generated codes into the Mac client.
