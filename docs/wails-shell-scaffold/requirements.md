# Feature: Wails Shell Scaffold

## Summary
Create a buildable Wails macOS desktop app at `client/desktop` that opens to a compact local sync utility UI before final syncing is fully wired. The scaffold proves the desktop shell, React frontend, Wails bindings, and existing `appui.Presenter` startup path without importing the CRM web app.

## Users
macOS users running the local sync utility, and developers validating that the desktop app builds, opens, and shows the initial sync utility surface.

## Requirements
- Create `client/desktop` as the Wails project root.
- Add a Wails `main.go` that starts a compact desktop app.
- Add a separate React/TypeScript frontend under `client/desktop/frontend`.
- Bind a small Go app object to Wails that delegates supported utility actions to `appui.Presenter`.
- Use real local config, SQLite app-state, and Keychain token boundaries where available.
- Render startup state when no API URL is configured.
- Keep the desktop UI limited to Cloud API URL, pairing code, connection status, Full Disk Access/source access status, manual sync placeholder, background sync start/stop, diagnostics, and disconnect.
- Exclude CRM dashboard, deals, customers, and Cognito login UI.

## Acceptance Criteria

### AC-1: Wails Dev Opens
- Given the repo is checked out on macOS with Wails installed
- When `cd client/desktop && wails dev` runs
- Then the Wails desktop app opens and renders the local sync utility UI

### AC-2: Wails Build Produces macOS App
- Given the same project root
- When `cd client/desktop && wails build` runs
- Then the build completes and produces a macOS app bundle

### AC-3: Startup Without API URL
- Given no Cloud API URL has been configured
- When the desktop app starts
- Then the UI renders a recoverable startup state showing the Cloud API URL field, pairing code field, connection status, access status, diagnostics, and controls without crashing

### AC-4: Presenter Delegation
- Given the frontend invokes a supported utility action
- When it saves API URL, pairs, checks connection, starts/stops background sync, checks access, opens Full Disk Access settings, copies diagnostics, or disconnects
- Then the Wails-bound Go object delegates to `appui.Presenter` or its access presenter methods where those methods already exist

### AC-5: Manual Sync Placeholder
- Given real sync wiring is not part of this scaffold
- When the UI renders Manual Sync
- Then it is visible as a scaffold control but does not scan, extract, upload, or schedule sync work

### AC-6: Separate Desktop Frontend
- Given the desktop frontend source is inspected
- When imports and rendered text are reviewed
- Then it does not import or render CRM dashboard, deals, customers, web auth, or Cognito login UI

## Non-Functional Criteria

### AC-7: Compact Utility Scope
- Given the desktop app is opened
- When the first screen renders
- Then it presents a compact utility layout focused on local sync setup/status rather than a CRM web experience

### AC-8: Recoverable Local Failures
- Given config, SQLite, Keychain, or access checks fail during startup
- When the app renders
- Then it shows a recoverable status/diagnostic instead of exiting or showing a blank window

### AC-9: No Secret Exposure
- Given pairing code or device token data exists
- When UI state, diagnostics, or errors are rendered
- Then raw device tokens and submitted pairing codes are not displayed

## Edge Cases & Constraints
- Manual sync is intentionally non-executing in this scaffold.
- Start/stop background sync may use existing presenter preference actions but must not require a fully wired scheduler to open.
- Full Disk Access is evidence-based per existing source-access behavior, not a claimed global macOS permission truth.
- Desktop frontend is separate from the existing web CRM frontend.
- Wails installation and macOS build tooling are environment prerequisites.

## Decisions & Assumptions
- Decision: manual sync is a visible placeholder until real syncing is wired.
- Decision: use real local config, SQLite app-state, and Keychain boundaries where available.
- Decision: keep `client/desktop/frontend` separate from the CRM web frontend.
- Assumption: existing `client/internal/appui.Presenter` remains the binding contract for desktop utility state.
- Assumption: existing app shell/access services can provide startup, diagnostics, and access status even when no API URL exists.

## Out of Scope
- Real manual sync execution.
- New sync scheduler behavior.
- CRM dashboard functionality.
- Deals, customers, or web CRM navigation.
- Cognito login inside the native app.
- Backend API changes.

## Open / Deferred Questions
- Exact app display name, bundle identifier, and icon can be finalized later unless Wails requires placeholder values now.
- Exact visual styling can remain minimal for this scaffold.

## Status
[x] Draft  [x] Reviewed  [x] Approved
