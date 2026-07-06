# Local Sync Client Finish Plan

## End Goal

Build a macOS Wails desktop app that can be opened locally, paired through the UI with a cloud-generated pairing code, and used to sync Apple Mail emails and iMessage messages to the cloud server through `POST /api/communications:batch`.

The finished path should be:

1. Run the cloud API and web frontend.
2. Sign in to the web app.
3. Generate a sync-device pairing code in the web app.
4. Open the local Wails sync client.
5. Save the cloud API URL.
6. Enter the pairing code in the local client.
7. Confirm the device is paired and connected.
8. Grant Full Disk Access when prompted.
9. Start background sync or run a manual sync.
10. Verify Apple Mail and iMessage communications arrive in the cloud database.

## Current Baseline

- The repository is clean on `main`.
- Wails is installed locally: `wails v2.7.1`.
- The current Go CLI executable builds from `client/cmd/sync-client`.
- Full client tests pass when loopback port binding is allowed: `go test ./client/...`.
- Server tests pass: `go test ./server/...`.
- Web frontend build passes: `cd frontend && npm run build`.
- The web app already has sync-device pairing code UI.
- The server already exposes the canonical ingestion route: `POST /api/communications:batch`.
- The local client already has tested Go foundations for pairing, Keychain token storage, app state, Full Disk Access UX modeling, sync orchestration, watermarking, cloud upload, and presenter contracts.

## Main Missing Pieces

1. A real Wails project and desktop frontend.
2. Wails bindings over the existing app presenter and sync/access commands.
3. Production dependency assembly for the local app.
4. Real macOS filesystem/SQLite adapters for Apple Mail and iMessage.
5. Real source runners wired into the sync engine.
6. End-to-end smoke tests against a local cloud server and real or controlled local source data.
7. Wails packaging, app metadata, and release build checks.

## Recommended Project Layout

Keep the Wails app inside the existing `client` module so it can import `client/internal/...` packages.

```text
client/
  desktop/
    wails.json
    main.go
    app.go
    bindings.go
    frontend/
      package.json
      src/
        App.tsx
        main.tsx
        ...
```

This keeps the cloud web frontend in `frontend/` separate from the native sync-client frontend in `client/desktop/frontend/`.

## Phase 1: Wails Shell Scaffold

**Goal:** Create a Wails app that builds and opens, even before real syncing is wired.

Tasks:

- Create `client/desktop` as the Wails project root.
- Add a Wails `main.go` that starts a compact desktop app.
- Add a minimal React/TypeScript frontend under `client/desktop/frontend`.
- Add a small Wails-bound Go app object that delegates to the existing `appui.Presenter`.
- Keep the UI focused on local sync utility functions only:
  - Cloud API URL.
  - Pairing code.
  - Connection status.
  - Full Disk Access status.
  - Manual sync.
  - Start/stop background sync.
  - Diagnostics.
  - Disconnect.

Exit criteria:

- `cd client/desktop && wails dev` opens the app.
- `cd client/desktop && wails build` produces a macOS app bundle.
- The UI can render a startup state without a configured API URL.
- No CRM dashboard, deals, customers, or Cognito login UI appears in the desktop app.

Verification:

```sh
go test ./client/internal/appui ./client/internal/appshell
cd client/desktop && wails build
```

## Phase 2: Production App Assembly

**Goal:** Replace test/fake construction with production local dependencies.

Tasks:

- Define a production app-data root, recommended:
  - `~/Library/Application Support/Brian CRM Sync/`
- Store non-secret config in JSON:
  - `config.json`
- Store app state and diagnostics in SQLite:
  - `app_state.sqlite`
- Store sync watermarks/quarantines in SQLite:
  - `watermarks.sqlite` or a documented directory used by `watermark.SQLiteStore`.
- Store device tokens only in macOS Keychain using `auth.KeychainTokenStore`.
- Construct:
  - `appsettings.FileStore`
  - `appstate.SQLiteStore`
  - `auth.KeychainTokenStore`
  - `api.Client`
  - `watermark.SQLiteStore`
  - `syncengine.Coordinator`
  - `sourceaccess.Service`
  - `appui.Presenter`
- Add a production bootstrap function that Wails uses at startup.

Exit criteria:

- The local app persists the API URL across restarts.
- Pairing stores the returned device token in Keychain.
- Disconnect deletes the Keychain token.
- Diagnostics remain sanitized.

Verification:

```sh
go test ./client/internal/appsettings ./client/internal/appstate ./client/internal/auth ./client/internal/appshell
cd client/desktop && wails build
```

Manual check:

- Launch the app.
- Save an API URL.
- Quit and relaunch.
- Confirm the API URL remains visible.

## Phase 3: Desktop Authentication Flow

**Goal:** Pair the local desktop app with the cloud server through the UI.

Tasks:

- Use the existing web app flow to create a pairing code.
- Bind desktop UI actions to:
  - `SaveAPIURL`
  - `PairDevice`
  - `CheckConnection`
  - `Disconnect`
- Ensure the desktop app never asks for human username/password credentials.
- Show clear states:
  - Not configured.
  - Not paired.
  - Checking.
  - Connected.
  - Unauthorized / revoked.
  - Cloud unreachable.
  - Sync paused.
  - Recoverable error.
- Add frontend tests for the pairing UI behavior.

Exit criteria:

- User can generate a pairing code in the web app.
- User can paste it into the desktop app.
- Desktop app exchanges it for a device token.
- `Check Connection` succeeds against the local cloud server.
- The web app shows the paired device in the sync devices list.

Verification:

```sh
go test ./server/internal/devices ./server/internal/httpapi
go test ./client/internal/api ./client/internal/appshell ./client/internal/appui
cd frontend && npm run build
cd client/desktop && wails build
```

Manual check:

1. Run migrations and start the cloud API.
2. Start the web frontend.
3. Sign in.
4. Create a pairing code.
5. Open the desktop app.
6. Save the local API URL, for example `http://127.0.0.1:8080`.
7. Pair with the code.
8. Click Check Connection.
9. Confirm connected state and paired device visibility in the web app.

## Phase 4: Full Disk Access UI Integration

**Goal:** Make local source access state visible and actionable before syncing.

Tasks:

- Bind desktop UI actions to:
  - `CheckAccess`
  - `HandleAccessStartup`
  - `RefreshAccessOnForeground`
  - `RetryAccessCheck`
  - `OpenFullDiskAccessSettings`
  - `AccessDiagnostics`
- Render per-source status for:
  - Apple Mail.
  - iMessage.
- Render source states:
  - Not checked.
  - Checking.
  - Ready.
  - Needs Full Disk Access.
  - Source data unavailable.
  - Unsupported source layout.
  - Temporarily unavailable.
  - Error.
- Make Full Disk Access guidance visible when needed.
- Include an action to open macOS System Settings.
- Keep diagnostics privacy-safe: no message text, local paths, bearer tokens, or pairing codes.

Exit criteria:

- Desktop startup checks source access without scanning or uploading content.
- User can open Full Disk Access settings from the app.
- Retry refresh updates visible state.
- Manual sync is blocked or partially gated based on source readiness.

Verification:

```sh
go test ./client/internal/sourceaccess ./client/internal/appshell ./client/internal/appui
FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestFullDiskAccess
cd client/desktop && wails build
```

Manual check:

- Launch without Full Disk Access and confirm the app reports blocked sources.
- Grant Full Disk Access.
- Retry access check.
- Confirm ready sources update without requiring cloud pairing.

## Phase 5: Real Apple Mail Adapter

**Goal:** Read real Apple Mail data read-only and convert it into the existing normalized reader boundary.

Tasks:

- Add a production Apple Mail store adapter that discovers supported Mail layouts under `~/Library/Mail`.
- Open Mail SQLite databases read-only.
- Read mailbox streams and message metadata.
- Read message bodies from local message files where required.
- Populate `localmail.AppleMailStore` / `AppleMailRecord` for the existing `AppleMailReader`.
- Preserve:
  - Source account.
  - Mailbox identity.
  - Source message ID.
  - Threading headers.
  - Subject.
  - Participants.
  - Occurred-at timestamp.
  - Plaintext body first, HTML fallback.
- Never write to Mail databases or message files.
- Handle unsupported layouts, permission denial, and locked/busy databases as recoverable source failures.
- Add fixture tests using copied/synthetic Mail SQLite layouts.

Exit criteria:

- A local scan can emit bounded Apple Mail messages from a controlled Mail fixture.
- Watermarks advance only after safe cloud outcomes.
- Large scans are chunked safely.
- The known cloud-sync limitation for Apple Mail scans over 100 messages is resolved with per-message or per-chunk cursor proposals.

Verification:

```sh
go test ./client/internal/localmail ./client/internal/sync ./client/internal/watermark
APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC'
```

Manual check:

- Run a read-only Apple Mail scan against a test fixture.
- Confirm no source files are modified.
- Confirm diagnostics do not include body text or local paths.

## Phase 6: Real iMessage Adapter

**Goal:** Read real `~/Library/Messages/chat.db` read-only and convert it into the existing normalized reader boundary.

Tasks:

- Add a production Messages adapter for `~/Library/Messages/chat.db`.
- Open SQLite read-only.
- Verify required schema.
- Query messages, chats, handles, and attachment metadata.
- Populate `localmail.IMessageStore` / `IMessageRecord` for the existing `IMessageReader`.
- Preserve:
  - GUID-based source identity.
  - Edit revision identity where reliable.
  - Direction.
  - Timestamp.
  - Chat ID.
  - Participant handles.
  - Body text.
  - Attachment metadata only.
- Do not emit attachment binary contents or local attachment paths.
- Handle missing Full Disk Access and unsupported schema as recoverable source states.

Exit criteria:

- A local scan can emit bounded iMessage communications from a controlled `chat.db` fixture.
- Global iMessage watermark advances only after safe cloud outcomes.
- Attachment-only messages emit metadata but no binary content or paths.

Verification:

```sh
go test ./client/internal/localmail ./client/internal/sync ./client/internal/watermark
IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC'
```

Manual check:

- Run a read-only iMessage scan against a fixture.
- Confirm no source files are modified.
- Confirm diagnostics do not include message text or local attachment paths.

## Phase 7: Source Runners And Sync Engine Wiring

**Goal:** Wire real Apple Mail and iMessage source runners into the orchestrated sync engine.

Tasks:

- Implement production `syncengine.SourceRunFunc` for Apple Mail.
- Implement production `syncengine.SourceRunFunc` for iMessage.
- Inject both into:
  - `syncengine.NewAppleMailSourceAdapter`
  - `syncengine.NewIMessageSourceAdapter`
- Use the existing coordinator for:
  - Manual sync.
  - Startup catch-up.
  - Wake/resume catch-up.
  - Start/stop background sync.
  - Single-run locking.
  - Sequential source execution.
  - Unauthorized pause.
  - Source failure isolation.
- Map source runner outcomes into visible app status and diagnostics.
- Ensure manual sync can run while recurring background sync is paused.

Exit criteria:

- Clicking Manual Sync in the desktop UI runs Apple Mail and iMessage in deterministic order.
- Sources that are blocked by access checks are skipped without blocking ready sources.
- Cloud unauthorized pauses future sync and shows user action required.
- Cancel/stop preserves safe progress.
- Status history and diagnostics show attempted/created/duplicate/invalid/error counts.

Verification:

```sh
go test ./client/internal/syncengine ./client/internal/appshell ./client/internal/sync
SYNC_ENGINE_ORCHESTRATION_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestSyncEngine
go test ./client/...
```

Manual check:

- Pair the app.
- Check access.
- Run Manual Sync.
- Confirm source order is Apple Mail, then iMessage.
- Confirm status updates during and after the run.

## Phase 8: End-To-End Local Cloud Sync

**Goal:** Prove synced communications reach the local cloud server and database.

Tasks:

- Run local PostgreSQL with migrations.
- Run the cloud API with `DATABASE_URL` and device-token hash secret configured.
- Run the web frontend.
- Pair the desktop app.
- Run manual sync from desktop.
- Verify communications in the database.
- Verify conversations are created/grouped.
- Verify duplicate sync does not create duplicate communications.
- Verify invalid items are reported and do not advance unsafe watermarks.

Exit criteria:

- At least one Apple Mail email reaches the cloud database.
- At least one iMessage communication reaches the cloud database.
- Re-running sync does not duplicate either communication.
- Revoking the device in the web app causes the desktop app to show unauthorized and stop future sync.

Suggested verification queries:

```sql
SELECT source_system, source_account, source_message_id, source_kind, direction, occurred_at
FROM communications
ORDER BY created_at DESC
LIMIT 20;

SELECT id, source_kind, first_message_at, last_message_at
FROM conversations
ORDER BY updated_at DESC
LIMIT 20;
```

Command verification:

```sh
go test ./server/... ./client/...
go test -tags=integration ./server/tests/integration
cd frontend && npm run build
cd client/desktop && wails build
```

## Phase 9: Packaging And Release Build

**Goal:** Produce a repeatable local app build that can be installed and run on the target Mac.

Tasks:

- Finalize Wails app metadata:
  - App name.
  - Bundle identifier.
  - Version.
  - Icon.
  - macOS permissions notes.
- Add Makefile targets:
  - `make sync-client-dev`
  - `make sync-client-build`
  - `make sync-client-test`
- Document local install/open steps.
- Validate app behavior after moving the built app bundle to `/Applications`.
- Decide whether signing/notarization is needed for the intended distribution path.

Exit criteria:

- A clean checkout can build the cloud app and desktop sync client.
- The app bundle opens from Finder.
- Pairing, Check Connection, Check Access, Manual Sync, Start/Stop, Diagnostics, and Disconnect all work from the packaged app.

Verification:

```sh
make test
make sync-client-test
make sync-client-build
```

Manual release checklist:

- [ ] Fresh app install.
- [ ] API URL persists after restart.
- [ ] Pairing succeeds.
- [ ] Device appears in web app.
- [ ] Full Disk Access guidance works.
- [ ] Manual sync uploads Apple Mail.
- [ ] Manual sync uploads iMessage.
- [ ] Duplicate sync is safe.
- [ ] Revoked device is rejected.
- [ ] Disconnect deletes local token.
- [ ] Diagnostics are sanitized.

## Cross-Cutting Rules

- Do not store raw device tokens outside Keychain.
- Do not log pairing codes or bearer tokens.
- Do not request human Cognito credentials in the desktop app.
- Do not write to Apple Mail or Messages databases.
- Do not upload attachment binary contents in this version.
- Prefer retry/skip over unsafe watermark advancement.
- Keep desktop UI compact and utility-focused.
- Treat Full Disk Access, unsupported schema, locked database, and cloud unreachable as recoverable states.
- Keep the web CRM frontend and Wails desktop frontend separate.

## Recommended Development Order

1. Phase 1: Wails Shell Scaffold.
2. Phase 2: Production App Assembly.
3. Phase 3: Desktop Authentication Flow.
4. Phase 4: Full Disk Access UI Integration.
5. Phase 5: Real Apple Mail Adapter.
6. Phase 6: Real iMessage Adapter.
7. Phase 7: Source Runners And Sync Engine Wiring.
8. Phase 8: End-To-End Local Cloud Sync.
9. Phase 9: Packaging And Release Build.

This order gives a usable desktop shell early, then proves authentication, then adds local source access, then turns on real syncing.

## Definition Of Done

The local sync client is finished when all of the following are true:

- [ ] `cd client/desktop && wails build` creates a working macOS app.
- [ ] The desktop UI can save the cloud API URL.
- [ ] The desktop UI can pair with a web-generated code.
- [ ] The device token is stored only in Keychain.
- [ ] The desktop UI can check cloud connection.
- [ ] The desktop UI can show and refresh Apple Mail/iMessage access states.
- [ ] The desktop UI can open Full Disk Access settings or show fallback instructions.
- [ ] Manual sync uploads Apple Mail messages to the cloud.
- [ ] Manual sync uploads iMessage messages to the cloud.
- [ ] Background sync can be enabled and stopped.
- [ ] Startup/wake catch-up works without overlapping runs.
- [ ] Watermarks prevent duplicate uploads.
- [ ] Invalid or unsafe outcomes do not advance progress incorrectly.
- [ ] Revoked devices stop syncing and require user action.
- [ ] Diagnostics are useful and privacy-safe.
- [ ] The packaged app can be opened and used outside the dev server.

## Living Status

- [x] Baseline repo status checked.
- [x] Existing server/client/frontend verification checked.
- [x] Wails local install checked.
- [ ] Phase 1 started.
- [ ] Phase 2 started.
- [ ] Phase 3 started.
- [ ] Phase 4 started.
- [ ] Phase 5 started.
- [ ] Phase 6 started.
- [ ] Phase 7 started.
- [ ] Phase 8 started.
- [ ] Phase 9 started.
