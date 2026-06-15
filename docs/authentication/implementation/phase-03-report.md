## Phase 3 Complete: Device Pairing, Device Tokens, And Sync Ingest Backend

### Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Phase File: `docs/authentication/phases/phase-03.md`
- Output Report: `docs/authentication/implementation/phase-03-report.md`

### What Was Built
Implemented backend sync-device pairing and authentication. Active linked users can create short-lived pairing codes, sync clients can exchange valid single-use codes for raw device tokens, only token hashes are stored, revoked device tokens are denied, normal users can manage only their own devices, super admins can manage all devices, and sync ingest derives ownership from the authenticated device token when device auth is configured.

### Files Created
- `server/internal/devices/clock.go`
- `server/internal/devices/errors.go`
- `server/internal/devices/repository.go`
- `server/internal/devices/service.go`
- `server/internal/devices/service_test.go`
- `server/internal/devices/tokens.go`
- `server/internal/httpapi/device_auth.go`
- `server/internal/httpapi/device_routes.go`
- `server/internal/httpapi/device_routes_test.go`
- `server/internal/storage/postgres/device_repository.go`
- `server/migrations/0004_sync_devices.sql`
- `server/tests/integration/device_repository_test.go`

### Files Modified
- `server/internal/domain/models.go` - added sync-device and device-pairing-code domain models.
- `server/internal/httpapi/routes.go` - registered device routes and added device-token owner derivation for sync ingest.
- `server/internal/httpapi/user_routes.go` - mapped device service errors to HTTP responses.
- `server/internal/storage/postgres/schema.go` - registered `server/migrations/0004_sync_devices.sql`.

### Test Results
- [x] `go test ./server/internal/devices ./server/internal/httpapi` - passing
- [x] `go test -tags=integration ./server/tests/integration -run 'Device|Sync'` - passing
- [x] `go test ./server/...` - passing
- [x] `go test -tags=integration ./server/tests/integration` - passing

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
- `POST /api/email/messages:batch` enforces device-token auth when `Dependencies.DeviceAuth` is configured. The legacy no-dependency router path remains accepted to preserve existing tests and local stub behavior until production wiring is updated in a later integration pass.
- Device token hashing uses the provided `HMACTokenHasher`; production wiring must supply a stable non-empty server secret.

### Ready for Phase 4?
Awaiting user approval.
