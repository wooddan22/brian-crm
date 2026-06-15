## Phase 6 Complete: Client Contract Update

### Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Phase File: `docs/ingestion-api-contract/phases/phase-06.md`
- Output Report: `docs/ingestion-api-contract/implementation/phase-06-report.md`

### What Was Built
Updated the local sync client to post communication batches to the canonical `/api/communications:batch` route using the stored sync-device bearer token. Upload payload construction now sends a top-level `messages` array, includes deterministic `client_message_id` values, carries client-side source kind, direction, timestamp, email, and iMessage fields, and avoids legacy/server-controlled fields such as ownership, grouping, processing, and AI/classification fields.

`UploadMessages` now returns parsed per-item results for `created`, `duplicate`, `invalid`, and `error` statuses, including communication/conversation IDs, validation errors, and warnings. The sync runner was adapted to the new return shape while continuing to treat request-level upload errors as fatal.

### Files Created
- `docs/ingestion-api-contract/implementation/phase-06-report.md`

### Files Modified
- `client/internal/api/client.go` - Added upload result DTOs, canonical route upload, sanitized payload mapping, deterministic client message IDs, bearer token request behavior, non-2xx context preservation, and per-item result decoding.
- `client/internal/api/client_test.go` - Added phase-six contract tests for route, bearer auth, payload fields, forbidden field omission, provided client IDs, result parsing, missing token behavior, and non-2xx errors.
- `client/internal/localmail/models.go` - Added client-side contract fields for client IDs, source kind/direction, source timezone/timestamp metadata, iMessage chat, and participant handles.
- `client/internal/sync/run.go` - Adapted the sync call site to the new `UploadMessages` result return shape.

### Test Results
- [x] Red test: `go test ./client/...` passed before phase-six tests existed, so phase-scoped contract tests were added.
- [x] Red test after bootstrap: `go test ./client/...` failed with `upload messages: not implemented` behavior assertions.
- [x] `go test ./client/...` - passing
- [x] `go test ./server/... ./client/...` - passing
- [x] `go test -tags=integration ./server/tests/integration` - passing

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
- The repository did not yet contain phase-six client contract tests, so they were added before production implementation to create the required red signal.
- Go tests that use `httptest.NewServer` require local port binding; verification was run with approval outside the default sandbox and with `GOCACHE` pointed at the workspace.

### Ready for Phase 7?
Awaiting user approval.
