## Phase 4 Complete: HTTP API

### Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Phase File: `docs/user-management/phases/phase-04.md`
- Output Report: `docs/user-management/implementation/phase-04-report.md`

### What Was Built
Added dependency-injected HTTP routing for user management using the existing `net/http` router. The new handlers resolve authenticated actors through an injectable boundary, decode JSON request DTOs, delegate to the user service, return stable user and invitation JSON, and map typed service errors to HTTP status codes. Existing health, schema, and email ingestion routes remain registered. Application startup now wires explicit fail-closed auth and an optional database-backed user service when `DATABASE_URL` is configured.

### Files Created
- `server/internal/httpapi/auth.go`
- `server/internal/httpapi/user_routes.go`
- `server/internal/httpapi/user_routes_test.go`
- `docs/user-management/implementation/phase-04-report.md`

### Files Modified
- `server/internal/httpapi/routes.go` - Added router dependency injection and user route registration while preserving existing routes.
- `server/internal/config/config.go` - Added SMTP2GO sender and invite base URL environment config.
- `server/cmd/api/main.go` - Added user-service dependency wiring, fail-closed auth placeholder, disabled mailer placeholder, and no-op session revocation placeholder.

### Test Results
- [x] Red test validation - `go test ./server/internal/httpapi` failed against not-implemented route responses after bootstrap scaffolding.
- [x] `go test ./server/internal/httpapi` - passing
- [x] Super admin list response includes required fields - passing
- [x] Direct create user endpoint delegates to service and returns created user JSON - passing
- [x] Invite endpoint creates invite and returns useful pending-invite response without exposing token hash - passing
- [x] Resend and revoke endpoints delegate correctly - passing
- [x] Accept invite endpoint accepts token payload and returns activated user response - passing
- [x] Shared update endpoint supports profile fields, role, and active status - passing
- [x] Self-profile endpoint allows current actor profile updates - passing
- [x] Delete endpoint delegates hard delete - passing
- [x] Normal user management attempts receive denial responses - passing
- [x] Existing routes remain functional - passing

### Regression Check
All existing tests passing: Yes

Commands:
- `go test ./server/internal/httpapi`
- `go test ./server/... ./client/...`
- `go test -count=1 -tags=integration ./server/tests/integration`

### Concerns or Observations
- Real product auth/session storage remains out of scope. `server/cmd/api/main.go` intentionally uses a fail-closed authenticator until that integration exists.
- SMTP2GO live delivery remains out of scope. The application wiring uses a disabled mailer placeholder behind the service interface.
- Go `ServeMux` does not allow wildcard suffix patterns such as `{id}:resend`, so resend/revoke route handling uses a single wildcard segment and dispatches on the `:resend`/`:revoke` suffix.

### Ready for Phase 5?
Awaiting user approval.
