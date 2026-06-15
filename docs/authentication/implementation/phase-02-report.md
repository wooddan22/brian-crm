## Phase 2 Complete: Cognito Invite Acceptance And Linked User Rules

### Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Phase File: `docs/authentication/phases/phase-02.md`
- Output Report: `docs/authentication/implementation/phase-02-report.md`

### What Was Built
Converted backend invite acceptance to a Cognito-authenticated linking flow. The invite acceptance route now requires a bearer token, rejects request bodies that include `password`, validates the Cognito token through the auth service, requires matching normalized verified email, requires local name and phone, links `cognito_sub`, activates the user, saves profile fields, and marks the invite accepted in one transaction. Linked users can no longer have their email changed through user updates.

### Files Created
- `docs/authentication/implementation/phase-02-report.md`

### Files Modified
- `server/internal/auth/errors.go` - Added invite email mismatch and validation errors.
- `server/internal/auth/repository.go` - Added invitation lookup and Cognito invite acceptance repository methods.
- `server/internal/auth/service.go` - Added `AcceptInviteWithCognito` and Cognito invite acceptance validation/linking flow.
- `server/internal/auth/service_test.go` - Added Cognito invite acceptance service tests for linking, validation, mismatch, and reuse.
- `server/internal/httpapi/routes.go` - Added an invite acceptance auth service dependency.
- `server/internal/httpapi/user_routes.go` - Routed invite acceptance through Cognito bearer auth and removed password from the accepted DTO.
- `server/internal/httpapi/user_routes_test.go` - Added bearer-required and password-rejected HTTP tests.
- `server/internal/users/service.go` - Rejected email changes for users linked to Cognito.
- `server/internal/users/service_test.go` - Added linked-user email immutability coverage.
- `server/internal/storage/postgres/auth_repository.go` - Added transactional Cognito invite acceptance persistence.
- `server/tests/integration/auth_repository_test.go` - Added Postgres coverage for Cognito invite linking and single-use behavior.

### Test Results
- [x] Red run: `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./server/internal/auth ./server/internal/users ./server/internal/httpapi` - failed on not-implemented Cognito invite acceptance and linked email mutation behavior.
- [x] Red run: `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test -tags=integration ./server/tests/integration -run 'Invite|AuthRepository'` - failed on not-implemented repository Cognito invite acceptance after Docker access was approved.
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./server/internal/auth ./server/internal/users ./server/internal/httpapi` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test -tags=integration ./server/tests/integration -run 'Invite|AuthRepository'` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./server/...` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test -tags=integration ./server/tests/integration` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./client/...` - passing

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
- The repository's root `go test ./...` pattern is not valid because the root is a Go workspace directory rather than one of the listed modules; server and client modules were tested explicitly.
- Production JWKS-backed Cognito verifier wiring remains the Phase 1 observation and was not expanded in this phase.

### Ready for Phase 3?
Awaiting user approval.
