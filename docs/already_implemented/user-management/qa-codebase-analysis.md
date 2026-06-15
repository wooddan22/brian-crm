# QA Codebase Analysis: User Management

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Requirements: `docs/user-management/requirements.md`
- Output File: `docs/user-management/qa-codebase-analysis.md`

## Testing Stack Summary

### Frameworks
- Unit/Integration: Go standard `testing` package for `server/` and `client/` modules.
- Backend integration: reserved package at `server/tests/integration` with an `integration` build tag and a skipped Testcontainers placeholder.
- Frontend: React 19 + Vite + TypeScript build verification only. No Vitest, React Testing Library, Jest, or Playwright configuration is currently present.
- Static/build checks: `npm run build` runs `tsc -b && vite build`.

### External Dependency Strategy
- [ ] Mocking
- [ ] In-memory fakes
- [ ] Testcontainers
- [ ] External test environment

The intended backend database strategy is Testcontainers-backed Postgres, but it is not implemented yet. The existing integration test explicitly skips until repository code and container setup are introduced.

### Test Location Convention
- Backend unit tests live next to implementation packages with `_test.go` suffix, for example `server/internal/domain/models_test.go`.
- Client unit tests also live next to implementation packages, for example `client/internal/sync/checkpoint_test.go`.
- Backend integration tests are intended to live under `server/tests/integration` and run with `go test -tags=integration ./server/tests/integration`.
- No frontend test directory or naming convention exists yet.

### Shared Utilities
- No shared backend test fixtures, factories, assertion helpers, fake repositories, fake mailers, fake clocks, or auth/session helpers exist yet.
- Existing tests use direct `testing.T`, `t.Fatalf`, `t.TempDir`, and standard-library assertions.
- No frontend testing utilities are configured.

### Notable Patterns
- The repo is a Go workspace with `server` and `client` modules declared in `go.work`.
- Current backend API uses `net/http` with `http.NewServeMux` in `server/internal/httpapi/routes.go`.
- Current backend config reads environment variables through `server/internal/config`.
- Current domain model already has a `User`, but only with `ID`, `Email`, `DisplayName`, `CreatedAt`, and `UpdatedAt`.
- Current Postgres migration already has a `users` table with `id`, `email`, `display_name`, `created_at`, and `updated_at`.
- There is no implemented auth, session, SMTP2GO/email, invitation, or user repository layer yet.
- The frontend is currently a Vite shell in `frontend/src/App.tsx` with shadcn-style UI components and no routing or data-fetching layer.

## Current Verification Baseline
- `go test ./server/...` passes.
- `go test ./client/...` passes.
- `npm run build` passes.
- Initial unprivileged verification failed because the moved workspace is outside the sandbox writable roots and Go/TypeScript needed to write cache/build files. The commands passed after granting write access.

## User-Management-Relevant Existing Surface
- `server/internal/domain/models.go` is the likely home for role, active status, expanded user profile fields, and invitation domain types.
- `server/migrations/0001_initial.sql` currently defines the initial `users` table and will need migration changes for role, company, phone, notes, active state, invitations, and possibly session invalidation metadata.
- `server/internal/httpapi/routes.go` currently has only health, domain summary, and email batch ingestion routes. User-management API routes and middleware are new surface area.
- `server/internal/config/config.go` currently supports HTTP, database, and Redis URLs only. SMTP2GO settings and invite URL configuration are new configuration surface area.
- `frontend/src/App.tsx` is a static shell. Settings/user-management UI, invite dialogs, user tables, protected views, and self-profile editing are new frontend surface area.

## Gaps and Inconsistencies
- There is no frontend test tooling. User-management UI tests will require adding a frontend test runner, or the test strategy must limit frontend verification to TypeScript/build checks.
- There is no backend HTTP handler test pattern yet. User-management APIs should introduce focused handler tests using `httptest`.
- There is no repository or database access layer yet. CRUD, duplicate email protection, hard delete behavior, invite expiry, and last-super-admin protections will require either repository unit tests with fakes or Postgres integration tests.
- There is no auth/session abstraction. Role enforcement, user self-edit authorization, disabled-user sign-out, and server-side access control need a testable auth/session boundary.
- There is no email abstraction. SMTP2GO integration should be wrapped behind an interface so tests can assert invite email behavior without sending real email.
- There is no fake clock/time abstraction. Seven-day invite expiry and single-use invite behavior will be easier and more reliable to test with injectable time.
- There is no concurrency test convention. Last-super-admin protection may need transactional database tests to avoid race conditions.
- There is no audit log requirement for this feature, so tests should not introduce or require audit logging.

## Recommended QA Implications for Test Strategy
- Add backend domain unit tests for role constants, user field validation, invite expiry, invite single-use behavior, duplicate email normalization, and last-super-admin guard decisions.
- Add HTTP handler tests for super admin authorization, normal user denial, self-profile editing, invite creation/resend/revoke, user update, disabling, and hard delete responses.
- Add repository/database tests for user CRUD, invitation persistence, unique normalized email constraints, hard delete effects, and transactional last-super-admin protection.
- Use a fake mailer for SMTP2GO-facing behavior and reserve one optional integration/config smoke test for SMTP2GO client construction if needed.
- Use fake session/auth services to verify immediate sign-out for disabled users and server-side denial after deactivation.
- Add frontend tests only after selecting tooling; Vitest + React Testing Library would match the Vite/React stack with minimal friction.
- Keep Playwright or browser E2E optional until routing, auth screens, and stable local backend startup exist.

## Suggested Commands
```sh
go test ./server/...
go test ./client/...
npm run build
go test -tags=integration ./server/tests/integration
```

## Review Checkpoint
This analysis is ready for review before creating the formal `qa-testing-strategy` artifact.
