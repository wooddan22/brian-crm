# Feature: Local Sync App Shell + Settings

## Summary
A minimal Wails macOS utility lets a user configure the cloud API URL, pair the device using a web-generated pairing code, store the device token securely, and view connection/support status. This phase establishes the native app shell and local state boundaries without Mail/iMessage extraction, upload, scheduling, or backend ingestion work.

## Users
- macOS user running the background utility.
- Wails app storing local settings and checking cloud connectivity.
- Cloud API auth/pairing endpoint issuing and validating sync-device tokens.
- Support user diagnosing connection and pairing problems from app-visible status.

## Requirements
- The app must let the user enter and save a cloud API URL.
- The app must let the user paste a pairing code generated from the authenticated web CRM Sync Devices page.
- The app must exchange the pairing code through the existing sync-device pairing endpoint.
- The app must store the returned device token only in macOS Keychain.
- The app must store non-secret settings in local app config.
- The app must use a local SQLite app-state database for connection checks, background-sync preference state, status history, and future sync bookkeeping.
- The app must derive connection state from API URL presence, Keychain token presence, cloud check result, and background-sync preference.
- The app must show compact support diagnostics: configured API URL, device name, app version, connection state, last successful connection check, last check result, last sanitized error, and background-sync preference.
- The manual action in this phase must be named `Check Connection`, not `Sync Now`.
- `Check Connection` must verify API reachability/authentication and update local SQLite status history without scanning or uploading messages.
- Start/Stop controls must only update the saved background-sync preference in this phase.
- Disconnect/logout must attempt cloud-side device revocation when reachable, then delete the local Keychain token regardless of revocation success.
- The app must not collect username/password or Cognito credentials.
- The app must not generate pairing codes itself.
- The app must not include Full Disk Access detection in this phase.

## Acceptance Criteria

### AC-1: Save API URL
- Given the user opens settings
- When they enter a valid cloud API URL and save
- Then the app persists the URL in local non-secret config and uses it for future pairing and connection checks

### AC-2: Pair With Code
- Given an API URL is configured and the user has a valid pairing code from the web CRM
- When they submit the code in the Wails app
- Then the app exchanges it with the cloud API, stores the returned device token in macOS Keychain, and records a successful pairing status

### AC-3: Pairing Failure
- Given the user enters an expired, invalid, or already-used pairing code
- When they submit the code
- Then the app does not store a device token and shows a clear non-secret error status

### AC-4: No Human Credentials
- Given the user is configuring the native app
- When they pair or check connection
- Then the app never asks for, stores, or submits username/password or Cognito credentials

### AC-5: Local Storage Boundaries
- Given the app has API URL, preferences, status history, and a device token
- When local storage is inspected by implementation tests
- Then the device token exists only behind the Keychain token-store boundary, non-secret settings exist in local config, and status/sync bookkeeping exists in local SQLite

### AC-6: Connection States
- Given different combinations of missing API URL, missing token, checking state, successful cloud check, revoked token, unreachable cloud, and paused background preference
- When the app renders status
- Then it shows the matching state: `Not configured`, `Not paired`, `Checking`, `Connected`, `Unauthorized / revoked`, `Cloud unreachable`, or `Sync paused`

### AC-7: Support Diagnostics
- Given the app has run at least one connection check
- When the user views the status area
- Then it displays configured API URL, device name, app version, connection state, last successful connection check, last check result, last sanitized error if any, and background-sync preference without exposing the device token

### AC-8: Check Connection
- Given the app is configured and paired
- When the user clicks `Check Connection`
- Then the app performs a cloud reachability/auth check, updates connection state and SQLite status history, and does not scan or upload local messages

### AC-9: Background Preference Start
- Given background sync is paused
- When the user clicks Start
- Then the app saves the background-sync preference as ready/enabled and updates the visible label without starting a real scheduler or extracting messages

### AC-10: Background Preference Stop
- Given background sync is ready/enabled
- When the user clicks Stop
- Then the app saves the background-sync preference as paused and updates the visible label without affecting the stored API URL or Keychain token

### AC-11: Disconnect Online
- Given the app is paired and the cloud API is reachable
- When the user disconnects
- Then the app requests cloud-side device revocation, deletes the local Keychain token, records the disconnect, and shows `Not paired`

### AC-12: Disconnect Offline
- Given the app is paired and the cloud API is unreachable
- When the user disconnects
- Then the app records the revocation failure, still deletes the local Keychain token, and shows `Not paired`

### AC-13: App Restart
- Given the app has saved config, SQLite status, background preference, and a Keychain token
- When the app restarts
- Then it reloads non-secret config and status from local storage, checks token presence through Keychain, and renders the correct connection state

## Non-Functional Criteria

### AC-14: Secret Handling
- Given any app log, local config file, SQLite row, UI status, or error message
- When it contains connection or auth information
- Then it must not include the raw device token or pairing code after submission

### AC-15: Check Responsiveness
- Given the user clicks `Check Connection`
- When the cloud API responds normally
- Then the app updates visible status within 2 seconds, excluding network latency outside the app's control

### AC-16: Failure Recovery
- Given local config, SQLite state, or Keychain access fails
- When the app starts or performs an action
- Then it shows a recoverable error state and does not crash

### AC-17: Background Utility Scope
- Given the app is running
- When the user opens the native UI
- Then the UI remains a compact utility focused on connection, pairing, status, and controls rather than duplicating the CRM web experience

## Edge Cases & Constraints
- Pairing codes are generated only by the authenticated web CRM.
- Device tokens are bearer secrets and must never be displayed after exchange.
- Local SQLite is required now, but message extraction rows may be stubbed or unused until later phases.
- Start/Stop is a saved preference only in this phase.
- `Sync Now` wording must not appear for the connection-only action.
- Full Disk Access status is deferred until local Mail/iMessage extraction exists.
- The app is macOS-first and may rely on macOS Keychain for v1.

## Decisions & Assumptions
- Pairing-code entry is the only native auth flow because the web CRM already owns human authentication.
- Disconnect means cloud revoke when possible plus local Keychain deletion always.
- Local SQLite is included now to support future watermarking, per-source sync state, partial result handling, retries, and support diagnostics.
- API URL and preferences are non-secret local config; the device token is Keychain-only.
- Manual control is named `Check Connection` because this phase does not send messages.
- Start/Stop sets future background-sync intent but does not start scheduling yet.

## Out of Scope
- Mail extraction.
- iMessage extraction.
- Full Disk Access detection or guidance.
- Real sync scheduling.
- Message upload from the Wails UI.
- Backend ingestion implementation.
- Cognito login inside the native app.
- Pairing-code generation inside the native app.
- CRM dashboard functionality.

## Open / Deferred Questions
- Exact local SQLite schema for future per-message sync attempts and watermarks.
- Exact cloud endpoint used for lightweight authenticated connection checks if a dedicated device-status endpoint is not already available.
- Whether disconnect failure should surface a support action to revoke the device from the web CRM.

## Status
[x] Draft  [x] Reviewed  [x] Approved
