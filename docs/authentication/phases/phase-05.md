# Phase 5: Frontend Auth Adapter, Auth Gate, And Invite Flow

## Artifact Metadata
- Feature Directory: `docs/authentication/`
- Source Implementation Plan: `docs/authentication/implementation-plan.md`
- Source Feature Overview: `docs/authentication/feature-overview.md`
- Source Requirements: `docs/authentication/requirements.md`
- Source Testing Strategy: `docs/authentication/testing-strategy.md`
- This Phase File: `docs/authentication/phases/phase-05.md`

## Goal
Replace preview auth UI with real Cognito Hosted UI integration, frontend auth state, bearer-token API requests, and Cognito-backed invite acceptance.

## In Scope
- AWS Amplify Auth browser adapter for Hosted UI sign-in/sign-out and ID-token retrieval.
- Frontend auth config reader.
- Auth provider and hook for signed-out, loading, active user, active super-admin, and unprovisioned/access-denied states.
- API request helper that injects Cognito ID token as bearer auth for human API calls.
- Removal of preview role toggle.
- User-management visibility based on local authenticated role.
- Invite route `/accept-invite?token=...` session-storage flow and local profile completion form.
- Frontend Vitest + React Testing Library setup for auth state coverage.

## Out Of Scope
- Backend auth behavior. Phases 1 and 2 own that.
- Frontend sync-device UI. That is Phase 6.
- Live Cognito E2E tests.
- Cognito password, MFA, account recovery, and social provider configuration.

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `frontend/package.json`
  - Add scripts/dependencies for `aws-amplify`, Vitest, React Testing Library, user-event, and jsdom.
- `frontend/vite.config.ts`
  - Add test configuration if needed.
- `frontend/src/auth/config.ts`
  - Config type and loader signature.
- `frontend/src/auth/cognito.ts`
  - `export interface BrowserAuth { signIn(): Promise<void>; signOut(): Promise<void>; getIdToken(): Promise<string | null> }`.
  - Amplify adapter shell returning not implemented if necessary.
- `frontend/src/auth/AuthProvider.tsx`
  - Provider shell with typed auth states.
- `frontend/src/auth/useAuth.ts`
  - Hook shell.
- `frontend/src/api/http.ts`
  - Shared `requestJSON` signature that accepts or imports an ID-token provider but does not yet inject tokens.
- `frontend/src/components/auth/AuthGate.tsx`
  - Shell rendering placeholder states.
- `frontend/src/components/auth/AcceptInviteView.tsx`
  - Shell for session-storage token and profile form.
- `frontend/src/auth/AuthProvider.test.tsx`
  - Tests may render provider with fake auth adapter.

Do not add real sign-in wiring, token injection, invite session-storage behavior, state transitions, or preview toggle removal before the first red test run.

## Red-Test Validation
Run immediately after scaffolding:
```sh
npm test -- --run
npm run build
```

Run from `frontend/`. If `npm test` is not available until the bootstrap package changes are applied, first add the test script and minimal test config, then run it.

Expected red signal:
- Tests fail because sign-in is not wired, ID token is not injected, preview role controls still render, auth states do not render, or invite token is not stored/used correctly.

If failures are missing modules, TypeScript config errors, or missing test environment setup, correct only scaffold.

## Implementation Notes
- Use Amplify Auth only for browser Hosted UI integration. Do not require Amplify Hosting or backend provisioning.
- Keep all Amplify calls behind `BrowserAuth` so tests can use fakes.
- `signIn()` should start Cognito Hosted UI using Authorization Code + PKCE according to frontend config.
- `getIdToken()` should return the Cognito ID token for API calls or `null` when signed out.
- `requestJSON` should set `Authorization: Bearer <token>` for protected human API calls and parse structured error responses.
- Remove `previewAdmin`, `previewUser`, `previewUsers`, `previewRole`, and the header role toggle from `App.tsx`.
- `AuthGate` should show signed-out controls, loading state, unprovisioned/access-denied state, and authenticated app state.
- After `/api/me`, use returned local `role` and `active` for UI visibility.
- Invite token handling:
  - On `/accept-invite?token=...`, store token in `sessionStorage`.
  - Do not send token through Cognito callback URL.
  - After Cognito returns and the user is authenticated, submit token plus `name`, `phone`, optional `company`, optional `notes`.
  - Do not include password in frontend backend request types.

## Phase Tests And Exit Criteria
- [ ] Frontend test verifies sign-in invokes the auth adapter Hosted UI method.
- [ ] Frontend test verifies API helper sends bearer ID token.
- [ ] Frontend test verifies signed-out state renders without preview role toggle.
- [ ] Frontend test verifies active local `user` sees no user-management entry point.
- [ ] Frontend test verifies active local `super_admin` sees user management.
- [ ] Frontend test verifies structured account-not-provisioned response renders access-denied/unprovisioned state.
- [ ] Frontend test verifies invite token is stored in `sessionStorage`.
- [ ] Frontend test verifies invite acceptance submits name and phone, optional company/notes, and no password.
- [ ] `npm test -- --run` passes from `frontend/`.
- [ ] `npm run build` passes from `frontend/`.

## Handoff Notes
Phase 6 may assume `AuthProvider`, `useAuth`, and bearer-token API helpers are available. Device-management UI should use the same authenticated API layer rather than creating a separate fetch pattern.
