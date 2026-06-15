## Phase 4 Complete: PostgreSQL Schema And Repository

### Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Phase File: `docs/ingestion-api-contract/phases/phase-04.md`
- Output Report: `docs/ingestion-api-contract/implementation/phase-04-report.md`

### What Was Built
Added the phase 4 PostgreSQL migration, durable conversation schema, communication ingestion metadata columns, default user timezone persistence, and a Postgres communication repository with user-scoped duplicate lookup and transactional communication creation plus conversation aggregate updates.

### Files Created
- `server/migrations/0005_ingestion_api_contract.sql`
- `server/internal/storage/postgres/communication_repository.go`
- `server/tests/integration/communication_repository_test.go`
- `docs/ingestion-api-contract/implementation/phase-04-report.md`

### Files Modified
- `server/internal/storage/postgres/schema.go` - Registered migration 0005.
- `server/internal/domain/models.go` - Added communication persistence fields required by the ingestion contract.
- `server/internal/storage/postgres/user_repository.go` - Included `default_timezone` in timezone-aware user scans and writes while keeping legacy scanner compatibility.
- `server/internal/users/service.go` - No changes needed; service update flows already preserve loaded user fields.
- `server/internal/users/service_test.go` - No changes needed.

### Test Results
- [x] Red test: `go test -tags=integration ./server/tests/integration` failed before implementation with repository not-implemented errors and missing default timezone persistence.
- [x] `go test -tags=integration ./server/tests/integration` - passing
- [x] `go test ./server/... ./client/...` - passing

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
Integration tests require Docker/Testcontainers and normal Go build cache access, so they were run with escalated sandbox permissions after the sandbox blocked the build cache.

### Ready for Phase 5?
Awaiting user approval.
