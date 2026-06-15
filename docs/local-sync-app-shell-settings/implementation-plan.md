# Phase Plan: Local Sync App Shell + Settings

## Phase ordering rationale
The plan starts with local persistence because every later command needs the same config, SQLite app-state, redaction, and startup boundaries. Pairing comes next because it builds on saved API URL and existing Keychain token-store/API-client work. A small cloud contract phase follows because the current backend has pairing and user-authenticated device revocation, but the native app needs device-token-authenticated Check Connection and self-disconnect behavior. Once those contracts exist, the app facade can derive connection state, diagnostics, and Check Connection status history. Background Start/Stop is kept separate because it is preference-only and must not accidentally introduce scheduling or extraction. Disconnect is separate because it has distinct online/offline semantics and secret deletion rules. The final phase binds the tested facade into the compact Wails shell.

## Phase 1: Local Persistence And Startup State
- **Seam / boundary:** `client/internal/appsettings`, `client/internal/appstate`, redaction/status model, and app startup facade.
- **Owns (interfaces/components):** Non-secret config store, SQLite app-state store, status history records, background preference storage, startup rehydration, redaction helper, initial `client/internal/appshell` facade types.
- **Phase-scoped tests (written in Stage 5):** Config save/load tests; SQLite status/preference persistence tests; redaction tests for config/SQLite/error strings; startup failure tests for config/SQLite failures; acceptance bodies for AC-1 and storage-boundary slices.
- **Acceptance criteria satisfied:** AC-1 (full), AC-5 (partial - completes in Phase 2 and Phase 4), AC-13 (partial - completes in Phase 4), AC-14 (partial - completes in Phase 7), AC-16 (partial - completes in Phase 7).
- **Context-fit note:** Working set is the requirements, testing strategy, existing client token-store boundary, and new persistence packages. It avoids Wails and server code, so it fits comfortably inside the early context band.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 enabled and other acceptance tests still pending or skipped.

## Phase 2: Pairing Flow And Secret Boundary
- **Seam / boundary:** App facade pairing command, existing `client/internal/api.Client.ExchangePairingCode`, device metadata provider, and Keychain `auth.TokenStore`.
- **Owns (interfaces/components):** `PairDevice` command, pairing success/failure status records, device metadata injection, sanitized pairing errors, human-credential guard assertions.
- **Phase-scoped tests (written in Stage 5):** `httptest` pairing exchange through the app facade; fake Keychain save/no-save assertions; invalid/expired/already-used code cases; request-shape tests proving no username/password/Cognito fields.
- **Acceptance criteria satisfied:** AC-2 (full), AC-3 (full), AC-4 (partial - completes in Phase 7), AC-5 (partial - token boundary complete, SQLite/config boundary completes in Phase 4), AC-14 (partial), AC-16 (partial).
- **Context-fit note:** Working set is the Phase 1 facade, existing API client and token-store code, plus pairing acceptance tests. It does not require Wails or SQLite schema expansion beyond status writes.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 through AC-3 pairing tests enabled and prior tests passing.

## Phase 3: Device-Authenticated Cloud Check And Self-Revoke Contract
- **Seam / boundary:** Backend sync-device HTTP/device service plus client API methods for device-token-authenticated check and self-revoke.
- **Owns (interfaces/components):** A lightweight device-token check endpoint, device-token self-revoke endpoint, `api.Client.CheckDeviceConnection`, `api.Client.RevokeCurrentDevice`, and status/error DTOs. Suggested routes are `GET /api/sync-devices/current` and `DELETE /api/sync-devices/current`, both authenticated by sync-device bearer token.
- **Phase-scoped tests (written in Stage 5):** Server route tests for missing/valid/revoked device token; service/repository tests for self-revoke by authenticated device; client API tests for status parsing, unauthorized mapping, unreachable cloud errors, and no message upload calls.
- **Acceptance criteria satisfied:** AC-8 (partial - app command completes in Phase 4), AC-11 (partial - app command completes in Phase 6), AC-12 (partial - app command completes in Phase 6), AC-14 (partial), AC-16 (partial).
- **Context-fit note:** Working set crosses server and client, but the slice is narrow: device auth route, one service/repository addition, and two client methods. It avoids app UI and local persistence logic.
- **Leaves system green:** Yes - targeted server device-route tests and `go test ./client/...` pass; prior client acceptance tests remain green.

## Phase 4: Connection State, Diagnostics, And Check Connection
- **Seam / boundary:** App facade state derivation and command orchestration over config, Keychain, SQLite app-state, and Phase 3 cloud check client.
- **Owns (interfaces/components):** Connection state derivation, `CheckConnection` command, diagnostics view model, last successful check tracking, sanitized cloud errors, responsiveness event/completion boundary, scanner/uploader sentinels for no-sync assertions.
- **Phase-scoped tests (written in Stage 5):** Parameterized connection-state tests; diagnostics field/redaction tests; Check Connection success/unauthorized/unreachable tests; SQLite status-history assertions; fake scanner/uploader not-called assertions; deterministic two-second status update test.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-8 (full), AC-13 (full), AC-14 (partial), AC-15 (full), AC-16 (partial).
- **Context-fit note:** Working set is the app facade and local stores plus the small client cloud-check interface. It does not require Wails rendering or disconnect paths.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 through AC-8, AC-13, and AC-15 enabled and passing.

## Phase 5: Background Preference Start Stop
- **Seam / boundary:** App facade background preference commands and status label/view model.
- **Owns (interfaces/components):** `StartBackgroundSync` and `StopBackgroundSync` commands, enabled/paused persistence, scheduler/extractor sentinels, label update behavior.
- **Phase-scoped tests (written in Stage 5):** Start from paused persists ready/enabled and does not call scheduler/extractor; Stop from enabled persists paused and does not clear API URL or Keychain token; restart retains the preference.
- **Acceptance criteria satisfied:** AC-9 (full), AC-10 (full), AC-13 (reinforced), AC-16 (partial).
- **Context-fit note:** Working set is intentionally small and limited to the app facade, preference store, and tests with fakes for forbidden side effects.
- **Leaves system green:** Yes - `go test ./client/...` with AC-9 and AC-10 enabled, no scheduler or extraction package introduced.

## Phase 6: Disconnect Flow
- **Seam / boundary:** App facade disconnect orchestration over Phase 3 self-revoke client, Keychain token-store deletion, and SQLite status history.
- **Owns (interfaces/components):** `Disconnect` command, best-effort cloud revoke, guaranteed local token deletion, revocation failure recording, final `Not paired` state.
- **Phase-scoped tests (written in Stage 5):** Online disconnect revokes then deletes token; offline disconnect records revoke failure and still deletes token; token deletion failure surfaces recoverable error without leaking secrets; final state derivation tests.
- **Acceptance criteria satisfied:** AC-11 (full), AC-12 (full), AC-14 (partial), AC-16 (partial).
- **Context-fit note:** Working set is limited to app facade disconnect, client revoke method, Keychain fake, and SQLite status store. It avoids UI code.
- **Leaves system green:** Yes - `go test ./client/...` with AC-11 and AC-12 enabled, prior phases still passing.

## Phase 7: Wails Utility Shell
- **Seam / boundary:** Native app shell binding and UI/presenter surface over the app facade.
- **Owns (interfaces/components):** Wails app entrypoint/bindings if introduced, compact utility view or presenter, visible labels/fields/actions, no-CRM-surface guard, final redaction/failure boundaries.
- **Phase-scoped tests (written in Stage 5):** Presenter or Wails-facing component tests for API URL save, pair, Check Connection, Start/Stop, Disconnect, diagnostics, no human credential fields, no `Sync Now` wording, and no CRM dashboard/deal/customer/conversation views.
- **Acceptance criteria satisfied:** AC-4 (full), AC-14 (full), AC-16 (full), AC-17 (full), plus UI confirmation for AC-6, AC-7, AC-9, AC-10, AC-11, and AC-12.
- **Context-fit note:** Working set is UI/presenter only because all command behavior is already behind the app facade. Wails setup can be added without reopening storage, cloud, or token logic.
- **Leaves system green:** Yes - `go test ./client/...` passes, and if a Wails frontend package is introduced, its build/test command passes.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 2 | Phase 2 |
| AC-3 | Phase 2 | Phase 2 |
| AC-4 | Phase 2 (partial), Phase 7 | Phase 7 |
| AC-5 | Phase 1 (partial), Phase 2 (partial), Phase 4 | Phase 4 |
| AC-6 | Phase 4 | Phase 4 |
| AC-7 | Phase 4 | Phase 4 |
| AC-8 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-9 | Phase 5 | Phase 5 |
| AC-10 | Phase 5 | Phase 5 |
| AC-11 | Phase 3 (partial), Phase 6 | Phase 6 |
| AC-12 | Phase 3 (partial), Phase 6 | Phase 6 |
| AC-13 | Phase 1 (partial), Phase 4, Phase 5 (reinforced) | Phase 4 |
| AC-14 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 6 (partial), Phase 7 | Phase 7 |
| AC-15 | Phase 4 | Phase 4 |
| AC-16 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 5 (partial), Phase 6 (partial), Phase 7 | Phase 7 |
| AC-17 | Phase 7 | Phase 7 |

## Status
[x] Draft  [ ] Reviewed  [ ] Approved
