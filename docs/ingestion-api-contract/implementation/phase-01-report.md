## Phase 1 Complete: HTTP Contract Bootstrap

### Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Phase File: `docs/ingestion-api-contract/phases/phase-01.md`
- Output Report: `docs/ingestion-api-contract/implementation/phase-01-report.md`

### What Was Built
Added the canonical `POST /api/communications:batch` HTTP route, removed registration for the legacy email-specific batch route, required sync-device bearer authentication, enforced request-level JSON envelope validation, capped request bodies at 10 MB, capped batches at 100 messages, and delegated valid envelopes to the configured ingestion service with ordered per-item results serialized as `200 OK`.

### Files Created
- `server/internal/ingestion/types.go`
- `server/internal/ingestion/service.go`
- `server/internal/httpapi/communications_routes.go`
- `server/internal/httpapi/communications_routes_test.go`
- `docs/ingestion-api-contract/implementation/phase-01-report.md`

### Files Modified
- `server/internal/httpapi/routes.go` - Added `IngestionService`, registered the communications route, and removed the legacy email batch route registration/handler.
- `server/internal/httpapi/device_routes_test.go` - Pointed sync ingest auth coverage at the canonical communications route and asserted token-derived ownership through the fake ingestion service.
- `server/internal/httpapi/user_routes_test.go` - Removed the legacy email batch route from the existing-routes expectations.

### Test Results
- [x] Red test validation - `go test ./server/internal/httpapi` failed after scaffold with behavior-focused `501 Not Implemented` mismatches.
- [x] `TestCommunicationsBatchReturnsPerItemResults` - passing
- [x] `TestEmailSpecificBatchRouteIsRemoved` - passing
- [x] `TestCommunicationsBatchRequiresDeviceToken` - passing
- [x] `TestCommunicationsBatchRejectsInvalidJSON` - passing
- [x] `TestCommunicationsBatchRejectsMalformedEnvelope` - passing
- [x] `TestCommunicationsBatchRejectsTooManyMessages` - passing
- [x] `TestCommunicationsBatchRejectsBodyOverLimit` - passing
- [x] `go test ./server/internal/httpapi` - passing

### Regression Check
All existing tests passing: Yes

- [x] `go test ./server/...` - passing
- [x] `go test ./client/...` - passing

### Concerns or Observations
- The user request named `carrier-ingestion-contract`, but the available approved phase artifacts are under `docs/ingestion-api-contract/`. Phase 1 was implemented against that feature directory.
- The repository appears fully untracked in git, so `git diff`/`git diff --stat` do not show a useful changed-file summary.

### Ready for Phase 2?
Awaiting user approval.
