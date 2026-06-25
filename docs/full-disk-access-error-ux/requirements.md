# Feature: Full Disk Access + Error UX

## Summary
The local macOS sync app detects Apple Mail and iMessage access problems before and during sync, then guides users through source-specific recovery steps. The feature prevents confusing permission failures by exposing evidence-based access states, System Settings guidance, sanitized diagnostics, and reader-specific error UX.

## Users
- macOS user running the local sync utility.
- Wails UI showing setup, access, sync, and support status.
- Apple Mail reader checking local Mail store access and compatibility.
- iMessage reader checking local Messages database access and compatibility.
- Support user diagnosing local access failures without private message content.

## Requirements
- The app must track access state independently for Apple Mail and iMessage.
- The app must report evidence-based source states, not claim a global macOS Full Disk Access truth.
- The app must run source access checks on startup, before manual/background sync, on explicit retry/check, and when the app returns to foreground.
- The app must allow local access checks before cloud pairing/configuration.
- Once configured and paired, the app must proactively show a per-source access checklist before first sync.
- Missing access for one source must not block syncing another ready source.
- Access checks must be metadata/probe-only and must not scan, count, extract, or display message content.
- The UI must guide users to Full Disk Access settings when source evidence indicates permission is likely missing.
- The UI must provide source-specific messages and recovery actions for permission, missing data, unsupported layout, transient unavailability, and unexpected errors.
- The app must expose `Copy Diagnostics` with sanitized source/access state and support details.
- The app must persist latest per-source access state and the last 50 sanitized access-check summaries.
- The app must not automatically grant, request, or modify macOS privacy permissions.

## Acceptance Criteria

### AC-1: Per-Source Access States
- Given the app checks Apple Mail and iMessage access
- When the checks complete
- Then each source has its own state: `Not checked`, `Checking`, `Ready`, `Needs Full Disk Access`, `Source data unavailable`, `Unsupported source layout`, `Temporarily unavailable`, or `Error`

### AC-2: Evidence-Based Permission Reporting
- Given macOS does not expose a reliable global Full Disk Access status API
- When the app reports source access
- Then it reports evidence-based states such as whether required Mail or Messages data can be opened read-only, rather than claiming Full Disk Access is globally granted

### AC-3: Startup Access Check
- Given the app starts
- When the Wails UI loads
- Then the app checks or refreshes Apple Mail and iMessage access state without scanning or uploading messages

### AC-4: Pre-Sync Access Check
- Given the user starts background sync or runs manual sync
- When source access has not been checked or may be stale
- Then the app checks source access first and only syncs sources that are `Ready`

### AC-5: Foreground And Retry Refresh
- Given the user grants access in System Settings or returns to the app
- When the app returns to foreground or the user clicks retry/check access
- Then the app refreshes per-source access state and updates visible status without requiring a restart when macOS allows it

### AC-6: Restart Guidance After Failed Retry
- Given a user indicates they granted access and retries
- When the source still cannot be opened because access appears denied
- Then the UI keeps the source in `Needs Full Disk Access` and may show guidance to quit and reopen the app if access still fails

### AC-7: Proactive Access Checklist
- Given the app is configured and paired
- When the user views the utility before first sync
- Then the UI shows a proactive Apple Mail and Messages access checklist with per-source state and actions

### AC-8: Check Access Before Pairing
- Given the app is not yet configured or paired
- When the user runs `Check Access`
- Then the app performs local source access checks without requiring cloud API URL, device token, or network access

### AC-9: Permission Recovery UX
- Given Apple Mail or iMessage is in `Needs Full Disk Access`
- When the UI renders that source
- Then it shows source-specific copy, a primary `Open System Settings` action, and a secondary `I granted access - retry` action

### AC-10: Open System Settings
- Given the user clicks `Open System Settings`
- When macOS supports opening the Full Disk Access pane
- Then the app opens Privacy & Security > Full Disk Access; otherwise it shows fallback instructions for opening System Settings manually

### AC-11: Source-Specific Copy
- Given Apple Mail needs access
- When the source row renders
- Then the copy identifies Apple Mail access and explains that local Mail data can only be read after Full Disk Access is granted
- Given Messages needs access
- When the source row renders
- Then the copy identifies Messages access and explains that local Messages data can only be read after Full Disk Access is granted

### AC-12: Partial Access Sync
- Given one source is `Ready` and another source is blocked by permission, unsupported layout, transient unavailability, or unexpected error
- When sync runs
- Then the ready source may sync and the blocked source is skipped with source-specific status

### AC-13: All Sources Blocked
- Given no source is `Ready`
- When sync would start
- Then the app shows top-level `Access needed` and performs no extraction or upload work

### AC-14: Partial Access Top-Level Status
- Given at least one source is `Ready` and at least one source needs user action
- When the UI summarizes access
- Then it shows top-level `Partial access` while preserving per-source details

### AC-15: Neutral Unavailable Source
- Given a source has no local data because the user does not use that app or the expected database is absent
- When access state is derived
- Then the source is marked `Source data unavailable` with neutral copy and is not treated as an action-required error

### AC-16: Unsupported Layout
- Given a source database exists but the reader reports an unsupported schema/layout
- When the UI renders the source
- Then it shows `Unsupported source layout`, explains that this local app data format is not supported yet, and offers copyable diagnostics

### AC-17: Temporarily Unavailable
- Given a local source database is locked, busy, or otherwise transiently unavailable
- When access is checked
- Then the UI shows `Temporarily unavailable`, explains that the app will retry later, and offers a `Retry` action

### AC-18: Unexpected Source Error
- Given a source access check fails unexpectedly
- When the UI renders the source
- Then it shows `Error`, offers retry, and offers copyable sanitized diagnostics

### AC-19: Metadata-Only Access Checks
- Given an access check runs
- When it probes Apple Mail or iMessage
- Then it only verifies read-only openability and required schema/availability and does not scan, count, extract, display, or upload message rows or content

### AC-20: Persist Access Diagnostics
- Given access checks complete over time
- When support diagnostics are loaded
- Then the latest per-source access state plus the last 50 access-check summaries are available locally

### AC-21: Copy Diagnostics
- Given the user clicks `Copy Diagnostics`
- When diagnostics are generated
- Then they include source name, access state, last checked time, last successful access check time, sanitized failure category, macOS version if available, app name/bundle identifier, and redacted expected path category

## Non-Functional Criteria

### AC-22: Privacy-Safe Diagnostics
- Given UI status, copied diagnostics, logs, or persisted access summaries are inspected
- When they include access or failure details
- Then they exclude message text, raw SQL rows, attachment paths, full private filesystem paths, bearer tokens, pairing codes, raw headers, and unrelated database content

### AC-23: Read-Only Probing
- Given the app checks source access
- When it opens Mail or Messages storage
- Then it uses read-only access and does not modify Apple Mail, Messages, or source databases

### AC-24: Fast UI Feedback
- Given the user runs `Check Access` or retries after granting access
- When local filesystem and SQLite operations respond normally
- Then visible source status updates within 2 seconds, excluding OS or disk delays outside the app's control

### AC-25: Recoverable Failure UX
- Given access checks, diagnostics persistence, System Settings opening, or local app state storage fails
- When the app handles the failure
- Then it shows a recoverable error state and does not crash

### AC-26: Accessibility
- Given the access checklist is shown in the Wails UI
- When navigated by keyboard or assistive technology
- Then each source state, action, and diagnostic control has a clear accessible label

## Edge Cases & Constraints
- Full Disk Access is required for local Apple Mail and Messages database reads.
- macOS permission changes happen outside the app in System Settings.
- The app cannot automatically grant or modify Full Disk Access.
- Apple Mail and iMessage can have different access states at the same time.
- Permission failures are source-specific and must not automatically block another ready source.
- `Source data unavailable` is neutral when the user does not use that source.
- Manual per-source enable/disable settings are out of scope.
- Access checks must not perform message extraction, message counting, attachment sync, upload, AI processing, or cloud dashboard support behavior.
- Deep-linking to System Settings may vary by macOS version and needs fallback instructions.

## Decisions & Assumptions
- Decision: access state is tracked per source, not globally.
- Decision: status is evidence-based from read/probe checks.
- Decision: checks run on startup, before sync, on explicit retry/check, and foreground return.
- Decision: missing access is source-specific; ready sources can still sync.
- Decision: blocked sources get source-specific copy, System Settings action, and retry action.
- Decision: `Open System Settings` deep-links when possible and falls back to manual instructions.
- Decision: diagnostics expose source state and sanitized environment details, not private message content or secrets.
- Decision: retry/foreground checks should normally be enough after granting access; restart guidance appears only after failed retry.
- Decision: access checks are metadata/probe-only.
- Decision: latest access status and last 50 access-check summaries are persisted.
- Decision: top-level status uses `Partial access` and `Access needed`.
- Decision: transient locked/busy sources use `Temporarily unavailable`.
- Decision: proactive checklist appears after pairing/configuration, while local checks can run before pairing.
- Decision: manual per-source enable/disable is excluded from this feature.
- Assumption: Apple Mail and iMessage reader probes can expose permission denied, unsupported layout/schema, transient unavailable, and unavailable-data categories without scanning message content.
- Assumption: Wails can attempt to open the macOS Full Disk Access settings pane or surface fallback instructions.

## Out of Scope
- Automatic macOS permission changes.
- Attachment binary sync.
- Cloud dashboard support tools.
- Manual per-source enable/disable settings.
- Message extraction behavior beyond existing reader probes.
- Message upload or ingestion changes.
- AI processing or CRM dashboard behavior.
- Sync interval or scheduling changes unrelated to pre-sync access checks.

## Open / Deferred Questions
- Exact macOS URL/deep-link used for the Full Disk Access pane.
- Exact app bundle identifier/name shown in fallback instructions.
- Exact persisted schema for access-check summaries.
- Exact internal mapping from reader errors to user-facing source states.

## Status
[x] Draft  [x] Reviewed  [x] Approved
