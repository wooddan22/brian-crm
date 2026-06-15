## Phase 5 Complete: Frontend Auth Adapter, Auth Gate, And Invite Flow

### Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Phase File: `docs/authentication/phases/phase-05.md`
- Output Report: `docs/authentication/implementation/phase-05-report.md`

### What Was Built
Implemented the frontend authentication path around a `BrowserAuth` Cognito adapter, auth provider state model, signed-out/loading/unprovisioned/authenticated gate, bearer-token API helper, and Cognito-backed invite completion UI. Removed the preview users and role toggle from the app shell; user management now renders only for authenticated local `super_admin` users, while active local `user` accounts see their own profile.

### Files Created
- `frontend/src/api/http.ts`
- `frontend/src/auth/AuthProvider.test.tsx`
- `frontend/src/auth/AuthProvider.tsx`
- `frontend/src/auth/cognito.ts`
- `frontend/src/auth/config.ts`
- `frontend/src/auth/useAuth.ts`
- `frontend/src/components/auth/AcceptInviteView.tsx`
- `frontend/src/components/auth/AuthGate.tsx`
- `docs/authentication/implementation/phase-05-report.md`

### Files Modified
- `frontend/package.json` - added `aws-amplify`, Vitest, React Testing Library, user-event, jsdom, jest-dom, and the `npm test` script.
- `frontend/package-lock.json` - refreshed dependency lockfile for the new frontend auth and test packages.
- `frontend/vite.config.ts` - added Vitest jsdom test configuration.
- `frontend/src/api/users.ts` - moved request plumbing to `api/http.ts` and removed password from invite acceptance payloads.
- `frontend/src/App.tsx` - removed preview auth state and role toggle, added auth-gated app rendering, sign-out, local role visibility, and invite route dispatch.
- `frontend/src/main.tsx` - wires `AuthProvider` with environment-loaded Cognito config and fail-visible missing-config state.

### Test Results
- [x] Red run: `npm test -- --run` from `frontend/` - failed on missing sign-in adapter call, bearer token injection, role visibility, unprovisioned rendering, invite token storage, and no-password invite submission.
- [x] `npm test -- --run` from `frontend/` - passing
- [x] `npm run build` from `frontend/` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./server/...` - passing
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test ./client/...` - passing with local listener permissions
- [x] `GOCACHE=/Users/danielwood/Desktop/dev/brian-crm/.cache/go-build go test -tags=integration ./server/tests/integration` - passing with Docker permissions

### Regression Check
All existing tests passing: Yes

### Concerns or Observations
- Frontend Cognito settings are read from `VITE_COGNITO_REGION`, `VITE_COGNITO_USER_POOL_ID`, `VITE_COGNITO_USER_POOL_CLIENT_ID`, `VITE_COGNITO_HOSTED_UI_DOMAIN`, `VITE_COGNITO_REDIRECT_SIGN_IN`, and `VITE_COGNITO_REDIRECT_SIGN_OUT`. Missing required config renders an access/config state instead of falling back to preview users.
- The first sandboxed client and integration regression runs failed because `httptest` listener and Docker socket access were blocked; both passed when rerun with the required permissions.
- `npm install` reported 5 dependency audit findings in the resulting dependency tree. I did not run `npm audit fix --force` because that can introduce unrelated breaking upgrades.

### Ready for Phase 6?
Awaiting user approval.
