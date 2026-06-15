# Phase 5: Frontend Integration and Build

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Implementation Plan: `docs/user-management/implementation-plan.md`
- Source Feature Overview: `docs/user-management/feature-overview.md`
- This Phase File: `docs/user-management/phases/phase-05.md`

## Objective
Add the user-management and self-profile experience to the React/Vite frontend while keeping authorization server-enforced and verification build-only.

## Scope
- Add typed user-management API helpers.
- Add super-admin management view with table, edit, invite, resend, revoke, disable/promote, and delete controls.
- Add normal-user self-profile panel with only allowed fields.
- Integrate the views into the current `App.tsx` shell.
- Run `npm run build` as frontend verification.

## Files
- `frontend/src/App.tsx`
- `frontend/src/api/users.ts`
- `frontend/src/components/user-management/UserManagementView.tsx`
- `frontend/src/components/user-management/InviteUserDialog.tsx`
- `frontend/src/components/user-management/UserEditor.tsx`
- `frontend/src/components/user-management/SelfProfilePanel.tsx`
- `frontend/src/components/ui/button.tsx`
- `frontend/src/components/ui/card.tsx`
- `frontend/src/index.css`

## Bootstrap Step (Allowed Scaffolding)
Create only these minimal stubs:
- `frontend/src/api/users.ts` -> exported DTO types and async helper signatures for all Phase 4 endpoints.
- `frontend/src/components/user-management/*.tsx` -> components that render minimal static structure and accept typed props.
- `frontend/src/App.tsx` -> import and place the new view shell.

Do not add frontend-only permission enforcement beyond conditional rendering. Do not introduce Vitest, React Testing Library, or Playwright in this phase.

## Red-Test Validation
- Run phase build immediately after bootstrap.
- Command: `npm run build` from `frontend/`.
- Expected red signal: TypeScript errors or explicit not-implemented call paths from incomplete component/API wiring.
- If failure is missing file/import, stop and correct scaffold only.

## Implementation Tasks
- Define frontend DTOs matching HTTP JSON:
  - `UserDTO`
  - `InvitationDTO`
  - `CreateUserRequest`
  - `UpdateUserRequest`
  - `UpdateOwnProfileRequest`
  - `InviteUserRequest`
  - `AcceptInviteRequest`
- Implement API helpers using `fetch` and clear error extraction from backend JSON.
- Build a dense super-admin management view with:
  - user table columns for email, name, company, phone, role, active status, and actions
  - create/edit user form
  - invite form
  - resend/revoke controls for pending invitations if pending invitations are surfaced
  - disable/enable, promote/demote, and delete controls
- Build self-profile panel exposing only `name`, `company`, `phone`, and `notes`.
- Ensure normal-user UI does not show management controls, while still relying on backend denial for security.
- Use lucide icons where practical for actions.
- Follow existing Tailwind/shadcn-style components. Avoid nested cards and oversized marketing-style layout.
- Keep text within controls at mobile and desktop widths.
- Add loading, empty, error, and disabled states needed for natural use.

## Phase Tests and Exit Criteria
- [ ] `npm run build` passes from `frontend/`.
- [ ] Super-admin view displays all required user fields from the API shape.
- [ ] User create/update/delete controls are present and wired to API helpers.
- [ ] Invite, resend, and revoke controls are present and wired to API helpers.
- [ ] Active status and role editing are available for super-admin target-user updates.
- [ ] Normal-user self-profile view exposes only allowed editable fields.
- [ ] Error and loading states do not overlap or resize fixed controls unexpectedly.
- [ ] No frontend test tooling is introduced.

## Out of Scope
- Adding Vitest, React Testing Library, or Playwright.
- Implementing product login.
- Replacing backend authorization with frontend-only checks.
- Live SMTP2GO verification.

## Handoff Notes
After this phase, a later auth/product-integration phase should connect real current-user discovery and session behavior. The UI should already be shaped around the API and backend authorization rules created in earlier phases.
