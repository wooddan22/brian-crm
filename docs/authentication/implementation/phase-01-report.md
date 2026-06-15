## Phase 1 Complete: Auth Foundation, Config, And Persistence

### Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Phase File: `docs/authentication/phases/phase-01.md`
- Output Report: `docs/authentication/implementation/phase-01-report.md`

### What Was Built
Implemented the backend authentication foundation for Cognito-linked human users. The server now has fail-closed auth config validation, Cognito claim validation around an injected verification boundary, linked-user authentication by `cognito_sub`, inactive/unprovisioned denial, one-time bootstrap super-admin creation/linking, bearer-token HTTP authentication, `/api/me` account-not-provisioned mapping, and Postgres persistence support for `users.cognito_sub`.

### Files Created
- `server/internal/auth/claims.go`
- `server/internal/auth/cognito.go`
- `server/internal/auth/cognito_test.go`
- `server/internal/auth/errors.go`
- `server/internal/auth/repository.go`
- `server/internal/auth/service.go`
- `server/internal/auth/service_test.go`
- `server/internal/auth/bootstrap.go`
- `server/internal/config/config_test.go`
- `server/internal/httpapi/auth_routes_test.go`
- `server/internal/storage/postgres/auth_repository.go`
- `server/migrations/0003_authentication.sql`
- `server/tests/integration/auth_repository_test.go`
- `docs/authentication/implementation/phase-01-report.md`

### Files Modified
- `server/internal/config/config.go` - Added Cognito, explicit dev-auth, bootstrap email config fields and fail-closed validation.
- `server/internal/domain/models.go` - Added `User.CognitoSub`.
- `server/internal/httpapi/auth.go` - Added bearer authenticator implementation that delegates to the auth service.
- `server/internal/httpapi/user_routes.go` - Added structured auth error mapping for account-not-provisioned responses.
- `server/internal/storage/postgres/schema.go` - Registered authentication migration.
- `server/internal/storage/postgres/user_repository.go` - Added `cognito_sub` scans and writes across user CRUD and invitation acceptance persistence.

### Test Results
- [x] `go test ./server/internal/config ./server/internal/auth ./server/internal/users ./server/internal/httpapi` - passing
- [x] `go test -tags=integration ./server/tests/integration -run 'Auth|UserRepository'` - passing
- [x] `go test ./server/...` - passing
- [x] `go test -tags=integration ./server/tests/integration` - passing

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
- The default Cognito validator validates claims from an injected token verification boundary. A production JWKS-backed verifier/wiring is still needed before using real Cognito tokens outside tests.
- The first integration red run was blocked by sandbox Docker socket permissions; rerunning with approved Docker/Testcontainers access passed.

### Ready for Phase 2?
Awaiting user approval.
