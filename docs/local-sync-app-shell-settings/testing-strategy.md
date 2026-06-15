# Acceptance Suite: Local Sync App Shell + Settings

## Artifact Metadata
- Feature Directory: `docs/local-sync-app-shell-settings/`
- Source Requirements: `docs/local-sync-app-shell-settings/requirements.md`
- Output File: `docs/local-sync-app-shell-settings/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/local_sync_app_shell_settings_acceptance_test.go`

## Source
- Requirements Document: `docs/local-sync-app-shell-settings/requirements.md`
- Codebase Analysis Summary: The repository currently has a Go `client` module with an API client, Keychain token-store boundary, and early sync code. There is no Wails app shell, local app config store, local SQLite app-state store, or native UI package yet. Existing client tests use Go's standard `testing` package, hand-written fakes, and `httptest`.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Client API tests: `net/http/httptest` for pairing exchange, connection check, device revocation, request shape, and sanitized error handling.
- Local persistence tests: temporary local config files plus a real local SQLite database once the app-state store is introduced.
- Secret boundary tests: fake Keychain token store for deterministic assertions that raw tokens are only saved/read/deleted through the token-store interface.
- UI shell tests: Wails-facing presenter/view-model tests in Go, or Wails frontend component tests if the implementation introduces a web UI package. These should assert observable labels, fields, and actions rather than component internals.
- External dependencies: Cloud API is mocked with `httptest`; macOS Keychain is behind an interface; real Apple Mail, iMessage, Full Disk Access, Cognito, backend ingestion, schedulers, and browser CRM surfaces are not called in this feature.

## Testing Strategy Summary
The acceptance suite pins the app shell as a connection and settings utility only. Tests should exercise behavior through app-level commands/view models and local persistence boundaries: API URL save, pairing-code exchange, token storage, derived connection states, diagnostics, Check Connection behavior, Start/Stop preference persistence, disconnect semantics, restart reload, redaction, responsiveness, failure recovery, and scope guardrails. The suite is intentionally pending today because the Wails shell and local app-state boundaries do not exist yet; code scaffolding should replace the skipped bodies with calls into the real app facade without changing AC names.

---

## Test Cases

### Test: Save API URL Persists Non-Secret Config And Feeds Future Actions
- **Maps to AC:** AC-1
- **Type:** Client Acceptance
- **Description:** Verifies a valid cloud API URL entered in settings is persisted as non-secret local config and becomes the base URL for future pairing and connection checks.
- **Given:** The settings view is open with an empty or previous API URL.
- **When:** The user enters a valid HTTPS cloud API URL and saves.
- **Then:** The local config store contains the URL, no Keychain write occurs, and subsequent pair/check commands use the saved URL.
- **External Dependencies:** Local temp config store and fake API/check command.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `client/internal/appsettings` config store; Wails app facade command such as `SaveAPIURL`.
- **Meaningful Red Signal:** Test fails because URL is not persisted, is treated as a secret, or later actions ignore it.

### Test: Pair With Code Exchanges Code Stores Token In Keychain And Records Success
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + HTTP
- **Description:** Verifies the native app exchanges a web-generated pairing code, stores the returned device token through Keychain only, and records successful pairing status.
- **Given:** A configured API URL and a valid pairing code.
- **When:** The code is submitted.
- **Then:** The app posts to the sync-device exchange endpoint with device metadata, saves the token via Keychain token store, records a successful pairing status in SQLite, and renders paired/connected-ready state according to the latest check state.
- **External Dependencies:** `httptest` cloud API and fake Keychain store.
- **Bootstrapping Required:** Partially; `api.Client.ExchangePairingCode` already exists, but app-level status recording and UI facade are new.
- **Minimal Stub(s):** App facade `PairDevice`, SQLite status repository, device metadata provider.
- **Meaningful Red Signal:** Test fails because the raw token is stored outside Keychain, pairing status is not recorded, or the endpoint is not called.

### Test: Pairing Failure Does Not Store Token And Shows Sanitized Error
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Negative
- **Description:** Verifies expired, invalid, and already-used pairing codes do not create local credentials and surface clear non-secret status.
- **Given:** A configured API URL and an expired, invalid, or already-used code.
- **When:** The code is submitted.
- **Then:** No Keychain token is saved, SQLite status records failure, and the visible error does not include the raw submitted code or bearer token material.
- **External Dependencies:** `httptest` cloud API returning representative 400/401/409 responses.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Error mapping and sanitizer at app facade boundary.
- **Meaningful Red Signal:** Test fails because a token is saved after failure or the pairing code appears in status/logs.

### Test: Native App Never Requests Stores Or Submits Human Credentials
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Security
- **Description:** Verifies pairing and connection checks use only API URL, pairing code, and device token, never username/password or Cognito credentials.
- **Given:** The user is configuring, pairing, or checking connection in the native app.
- **When:** Pair and Check Connection actions are inspected.
- **Then:** No username/password/Cognito fields exist in the native UI state, local config, SQLite rows, Keychain writes, or outbound requests.
- **External Dependencies:** Fake stores and request recorder.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** App facade and request-building tests that expose outbound payloads.
- **Meaningful Red Signal:** Test fails because any human credential field is present or submitted.

### Test: Local Storage Boundaries Separate Secrets Config And SQLite State
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Persistence
- **Description:** Verifies token, non-secret config, and app-state database concerns are stored in the correct places.
- **Given:** The app has an API URL, background preference, status history, future sync bookkeeping, and device token.
- **When:** local storage is inspected through test APIs.
- **Then:** The device token exists only behind the Keychain token-store boundary, API URL/preferences exist in local config, and status/sync bookkeeping exists in SQLite.
- **External Dependencies:** Temp filesystem, fake Keychain, real local SQLite.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Config store, SQLite app-state store, token-store adapter.
- **Meaningful Red Signal:** Test fails because the token appears in config/SQLite or status history is written to config only.

### Test: Connection States Are Derived From Configuration Token Cloud And Preference
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies the seven named states are derived from API URL presence, token presence, check progress/result, and background preference.
- **Given:** Representative combinations of missing API URL, missing token, checking state, successful cloud check, revoked token, unreachable cloud, and paused background preference.
- **When:** The app renders status.
- **Then:** It shows `Not configured`, `Not paired`, `Checking`, `Connected`, `Unauthorized / revoked`, `Cloud unreachable`, or `Sync paused` as appropriate.
- **External Dependencies:** Fake config, fake Keychain, fake cloud check result, fake preference store.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Connection-state derivation function or view model.
- **Meaningful Red Signal:** Test fails because states are ambiguous, stale, or prioritized incorrectly.

### Test: Support Diagnostics Include Useful State And Exclude Token
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + UI
- **Description:** Verifies support diagnostics show compact operational state without leaking secrets.
- **Given:** At least one connection check has run.
- **When:** The user views the status area.
- **Then:** The app displays configured API URL, device name, app version, connection state, last successful connection check, last check result, last sanitized error if any, and background-sync preference without exposing the device token.
- **External Dependencies:** Fake app version/device metadata and local state stores.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Status diagnostics view model.
- **Meaningful Red Signal:** Test fails because diagnostics omit required support fields or expose token material.

### Test: Check Connection Updates Cloud Status History Without Scanning Or Uploading
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + HTTP
- **Description:** Verifies Check Connection performs only reachability/auth verification and status recording.
- **Given:** The app is configured and paired.
- **When:** The user clicks `Check Connection`.
- **Then:** The cloud check uses the saved API URL and Keychain token, connection state and SQLite status history update, and scanner/upload interfaces are not called.
- **External Dependencies:** `httptest`, fake scanner/upload sentinels, real local SQLite.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** `CheckConnection` command, cloud status endpoint client, status history repository.
- **Meaningful Red Signal:** Test fails because Check Connection scans Apple Mail/iMessage, uploads messages, or does not write status history.

### Test: Start Saves Background Preference Without Starting Scheduler Or Extraction
- **Maps to AC:** AC-9
- **Type:** Client Acceptance
- **Description:** Verifies Start is preference-only in this phase.
- **Given:** Background sync is paused.
- **When:** The user clicks Start.
- **Then:** The saved background-sync preference becomes ready/enabled and the label updates, without starting a scheduler or extracting messages.
- **External Dependencies:** Fake scheduler and fake extractor sentinels.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Background preference store and Start command.
- **Meaningful Red Signal:** Test fails because a real scheduler starts or local data extraction runs.

### Test: Stop Saves Paused Preference Without Clearing URL Or Token
- **Maps to AC:** AC-10
- **Type:** Client Acceptance
- **Description:** Verifies Stop pauses future background intent without disconnecting.
- **Given:** Background sync is ready/enabled.
- **When:** The user clicks Stop.
- **Then:** The saved preference becomes paused, the label updates, and the stored API URL plus Keychain token remain unchanged.
- **External Dependencies:** Fake config and Keychain stores.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Background preference store and Stop command.
- **Meaningful Red Signal:** Test fails because Stop deletes credentials, clears API URL, or tries to revoke the device.

### Test: Disconnect Online Revokes Cloud Device Deletes Token And Shows Not Paired
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + HTTP
- **Description:** Verifies online disconnect attempts cloud revocation before clearing local credentials.
- **Given:** The app is paired and the cloud API is reachable.
- **When:** The user disconnects.
- **Then:** A cloud-side device revocation request is made, the local Keychain token is deleted, SQLite records the disconnect, and the app shows `Not paired`.
- **External Dependencies:** `httptest`, fake Keychain, real local SQLite.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Revocation client method and Disconnect command.
- **Meaningful Red Signal:** Test fails because local token remains, revocation is skipped while reachable, or final state is not paired.

### Test: Disconnect Offline Still Deletes Token And Records Revocation Failure
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Failure
- **Description:** Verifies offline disconnect is locally effective even if cloud revocation fails.
- **Given:** The app is paired and the cloud API is unreachable.
- **When:** The user disconnects.
- **Then:** Revocation failure is recorded, the local Keychain token is still deleted, and the app shows `Not paired`.
- **External Dependencies:** Failing HTTP client, fake Keychain, real local SQLite.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Disconnect command with best-effort revocation.
- **Meaningful Red Signal:** Test fails because token deletion depends on successful network revocation.

### Test: App Restart Reloads Local State And Checks Keychain Token Presence
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Persistence
- **Description:** Verifies persisted state is rehydrated after process restart.
- **Given:** Saved config, SQLite status, background preference, and a Keychain token exist.
- **When:** A new app instance starts.
- **Then:** It reloads non-secret config and status from local storage, checks token presence through Keychain, and renders the correct derived connection state.
- **External Dependencies:** Temp filesystem, real local SQLite, fake Keychain.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** App startup/rehydration facade.
- **Meaningful Red Signal:** Test fails because restart loses state or reads token from non-Keychain storage.

### Test: Secret Handling Redacts Token And Pairing Code Everywhere
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Security + Parameterized
- **Description:** Verifies logs, config, SQLite, UI status, and errors never include raw device tokens or submitted pairing codes.
- **Given:** Actions involving connection or auth data have run.
- **When:** logs, local config, SQLite rows, UI status, and error messages are inspected.
- **Then:** Raw device token and pairing code are absent from every surface after submission.
- **External Dependencies:** Captured logger, temp config, real local SQLite, fake UI diagnostics.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Central redaction/sanitization helper used by status and error paths.
- **Meaningful Red Signal:** Test fails because a token or pairing code string is found on any inspected surface.

### Test: Check Connection Updates Visible Status Within Two Seconds After Response
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Non-Functional
- **Description:** Verifies app-side status update latency is bounded for normal cloud responses.
- **Given:** The user clicks `Check Connection` and the cloud API responds normally.
- **When:** The response returns to the app.
- **Then:** The visible status updates within two seconds, excluding network latency outside the app's control.
- **External Dependencies:** Fake clock or controlled response timing.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Check command should expose completion/status update event for deterministic timing tests.
- **Meaningful Red Signal:** Test fails because status update is delayed by app work after the response.

### Test: Storage And Keychain Failures Produce Recoverable Errors Without Crash
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Negative
- **Description:** Verifies local config, SQLite, and Keychain failures are surfaced as recoverable app states.
- **Given:** Config read/write, SQLite open/write, or Keychain read/write fails.
- **When:** The app starts or performs the affected action.
- **Then:** It shows a recoverable error state, does not panic/crash, and avoids partial secret leakage.
- **External Dependencies:** Failing fake stores.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** App error boundary and store interfaces that can return failures.
- **Meaningful Red Signal:** Test fails because the app panics, exits, or loses unrelated persisted state.

### Test: Native UI Remains Compact Background Utility
- **Maps to AC:** AC-17
- **Type:** UI Acceptance
- **Description:** Verifies the native UI scope stays focused on the utility shell rather than duplicating CRM screens.
- **Given:** The app is running.
- **When:** The user opens the native UI.
- **Then:** The first-level UI is limited to connection, pairing, status diagnostics, and controls; it does not include CRM dashboard, deal, customer, pipeline, conversation, search, or classification review views.
- **External Dependencies:** UI render harness.
- **Bootstrapping Required:** Yes.
- **Minimal Stub(s):** Wails UI shell or presenter.
- **Meaningful Red Signal:** Test fails because web CRM experiences appear in the native utility.

---

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Save API URL | `TestAC1SaveAPIURLPersistsNonSecretConfigAndFeedsFutureActions` | behavior |
| AC-2 | Pair With Code | `TestAC2PairWithCodeExchangesCodeStoresTokenInKeychainAndRecordsSuccess` | behavior + integration |
| AC-3 | Pairing Failure | `TestAC3PairingFailureDoesNotStoreTokenAndShowsSanitizedError` | negative |
| AC-4 | No Human Credentials | `TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials` | security |
| AC-5 | Local Storage Boundaries | `TestAC5LocalStorageBoundariesSeparateSecretsConfigAndSQLiteState` | persistence + security |
| AC-6 | Connection States | `TestAC6ConnectionStatesAreDerivedFromConfigurationTokenCloudAndPreference` | behavior + parameterized |
| AC-7 | Support Diagnostics | `TestAC7SupportDiagnosticsIncludeUsefulStateAndExcludeToken` | behavior + UI |
| AC-8 | Check Connection | `TestAC8CheckConnectionUpdatesCloudStatusHistoryWithoutScanningOrUploading` | behavior + integration |
| AC-9 | Background Preference Start | `TestAC9StartSavesBackgroundPreferenceWithoutStartingSchedulerOrExtraction` | behavior |
| AC-10 | Background Preference Stop | `TestAC10StopSavesPausedPreferenceWithoutClearingURLOrToken` | behavior |
| AC-11 | Disconnect Online | `TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired` | behavior + integration |
| AC-12 | Disconnect Offline | `TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure` | behavior + failure |
| AC-13 | App Restart | `TestAC13AppRestartReloadsLocalStateAndChecksKeychainTokenPresence` | persistence |
| AC-14 | Secret Handling | `TestAC14SecretHandlingRedactsTokenAndPairingCodeEverywhere` | non-functional + security |
| AC-15 | Check Responsiveness | `TestAC15CheckConnectionUpdatesVisibleStatusWithinTwoSecondsAfterResponse` | non-functional |
| AC-16 | Failure Recovery | `TestAC16StorageAndKeychainFailuresProduceRecoverableErrorsWithoutCrash` | non-functional + negative |
| AC-17 | Background Utility Scope | `TestAC17NativeUIRemainsCompactBackgroundUtility` | non-functional + UI |

## Coverage Notes
- ACs with parameterized tests: AC-3, AC-4, AC-6, AC-14, AC-16.
- Cross-component ACs: AC-2, AC-5, AC-7, AC-8, AC-11, AC-12, AC-13, AC-14, AC-16.
- Security-sensitive ACs: AC-3, AC-4, AC-5, AC-7, AC-12, AC-14, AC-16.
- The pending Go test file compiles without future interfaces by using `t.Skip`. During code scaffolding, replace skipped bodies with calls into the app facade while preserving AC-tagged test names.
- Check Connection needs a lightweight authenticated cloud endpoint. The requirements leave the exact endpoint open, so the acceptance test should target the app-level cloud-check interface until architecture selects the route.
- UI test technology depends on the Wails implementation shape. If the app shell is Go-presenter-first, keep UI assertions in Go view-model tests; if a Wails frontend is added, mirror the UI-only assertions in Vitest/Testing Library.
- Gaps or risks: exact SQLite schema is deferred, so tests should verify behavioral ownership of status/history/bookkeeping rather than hard-coding table names until architecture approves the schema.

## Status
[x] Draft  [ ] Reviewed  [ ] Approved - all tests pending/red

