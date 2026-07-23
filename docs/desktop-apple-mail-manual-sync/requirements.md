# Feature: Desktop Apple Mail Manual Sync

## Summary
Make Apple Mail email syncing runnable from the desktop app by wiring the real Apple Mail adapter into the production sync engine and cloud upload path. The MVP exposes one real execution path: the desktop Manual Sync button.

## Users
Desktop sync client users on macOS who have configured the cloud API URL, paired the device, granted Apple Mail source access, and want to manually sync Apple Mail email into Brian CRM.

## Requirements
- The desktop Manual Sync button must trigger a real Apple Mail sync run.
- Manual Sync must upload real data to the configured cloud API when readiness gates pass.
- Manual Sync must sync all eligible discovered Apple Mail content under the default Apple Mail store.
- Production desktop bootstrap must wire the real Apple Mail source runner through `syncengine.NewAppleMailSourceAdapter`.
- Manual Sync must require API URL, pairing token, Apple Mail source access, and no active sync run before scanning or uploading.
- Manual Sync must use existing cloud sync batching, retry, result verification, and durable watermark semantics.
- Manual Sync must show compact live progress and persist bounded sanitized run history.
- Existing Start Background Sync behavior must remain preference-only in this MVP.

## Acceptance Criteria

### AC-1: Manual Sync Starts Real Apple Mail Sync
- Given the desktop app is running with a configured API URL, a paired device token, Apple Mail source access ready, and no active sync run
- When the user clicks Manual Sync
- Then the app starts a real Apple Mail sync run that scans eligible Apple Mail content and uploads eligible messages to the configured cloud API

### AC-2: Readiness Gates Block Before Local Work
- Given one or more required readiness gates are missing: API URL, pairing token, Apple Mail source access, or run availability
- When the user clicks Manual Sync
- Then the app does not scan Apple Mail, does not upload messages, reports the blocking condition, and leaves watermarks unchanged

### AC-3: Apple Mail Access Failure Recovery
- Given Apple Mail source access is not ready, including missing Full Disk Access
- When the user clicks Manual Sync
- Then the app blocks before scan/upload, shows source-access recovery state/actions, records sanitized diagnostics, and leaves watermarks unchanged

### AC-4: Production Source Runner Wiring
- Given the desktop app is bootstrapped for production
- When Manual Sync is executed
- Then the sync engine uses a real Apple Mail `SourceRunner` wired through `syncengine.NewAppleMailSourceAdapter` with the production Apple Mail adapter, cloud sync client, API URL config, token store, and durable watermark store

### AC-5: All Eligible Apple Mail Content
- Given the default Apple Mail store contains multiple eligible discovered Apple Mail streams
- When Manual Sync runs
- Then it attempts to sync all eligible discovered Apple Mail content without requiring account, mailbox, or source selection

### AC-6: Isolated Stream Failure Allows Partial Progress
- Given one Apple Mail stream fails in a way that does not invalidate other streams
- When Manual Sync continues
- Then remaining safe streams are attempted, safe progress is preserved, and the overall run finishes as a partial failure

### AC-7: Unauthorized Cloud Response Stops Run
- Given an upload receives `401` or `403`
- When Manual Sync handles the cloud response
- Then it stops the run immediately, marks the device unauthorized, requires user action before future uploads, and does not advance the current batch watermark

### AC-8: Transient Cloud Retry
- Given a retryable cloud or network failure occurs during upload
- When Manual Sync handles the failure
- Then it uses the existing bounded cloud sync retry policy, and if retries are exhausted, fails the affected work without advancing the failed batch watermark

### AC-9: Per-Chunk Watermark Advancement
- Given an uploaded chunk receives fully safe cloud results
- When Manual Sync verifies the chunk outcome
- Then it advances the durable watermark to that chunk's proposed cursor

### AC-10: Unsafe Chunk Preserves Retryable Work
- Given a chunk fails, times out, is malformed, has unsafe item results, or is unauthorized
- When Manual Sync evaluates watermark advancement
- Then it does not advance beyond that chunk and leaves the affected messages retry-eligible

### AC-11: No New Messages Is Success
- Given Apple Mail is accessible but no new eligible messages are found
- When Manual Sync runs
- Then it completes as a successful no-op, shows "No new Apple Mail messages to sync," records a zero-count history entry, and performs no unsafe watermark movement

### AC-12: Live Progress
- Given Manual Sync is running
- When the desktop app displays sync status
- Then it shows compact live status including "Syncing Apple Mail," active stream/mailbox context when available, attempted/created/duplicate/invalid/quarantined/error counts, and latest sanitized error

### AC-13: Prevent Overlapping Manual Runs
- Given a Manual Sync run is already active
- When the user attempts Manual Sync again
- Then the app rejects the second run, keeps the active run intact, and disables or otherwise prevents duplicate Manual Sync execution in the UI

### AC-14: Persisted Run History
- Given a Manual Sync run finishes
- When the user views diagnostics or the app reloads recent status
- Then the latest run summary and bounded recent history include start/end time, outcome, Apple Mail source/stream summaries, counters, durable watermark position when available, retry-eligible work count, and sanitized errors only

## Non-Functional Criteria

### AC-15: Batch Limit
- Given Manual Sync uploads Apple Mail messages
- When it sends messages to the ingestion API
- Then it sends at most 100 messages per upload batch

### AC-16: Streaming and Memory Bound
- Given a large Apple Mail store
- When Manual Sync scans and uploads
- Then it uses existing adapter chunking behavior and does not load an entire mailbox solely to upload it

### AC-17: Progress After Each Batch
- Given Manual Sync uploads one or more batches
- When each batch completes or fails
- Then app-visible progress is updated with current counters and sanitized latest status

### AC-18: Sanitized Diagnostics
- Given Manual Sync records UI status, logs, persisted history, or diagnostics
- When those surfaces are inspected
- Then they do not contain raw device tokens, pairing codes, local filesystem paths, email bodies, raw headers, or message content

### AC-19: Context Cancellation Safety
- Given the app shuts down or the run context is canceled
- When Manual Sync is active
- Then the run respects cancellation, stops further scanning/uploading as soon as practical, and does not leave overlapping watermark-affecting work active

## Edge Cases & Constraints
- Missing API URL blocks Manual Sync before scan/upload.
- Missing pairing token blocks Manual Sync before scan/upload.
- Missing Apple Mail source access blocks Manual Sync before scan/upload.
- Unsupported Apple Mail layout is reported as a recoverable source issue with sanitized diagnostics.
- Empty Apple Mail eligible result set is a successful no-op.
- Duplicate cloud item results are treated as safe according to existing cloud sync semantics.
- Invalid cloud item results are safe only after durable quarantine succeeds.
- Failed quarantine persistence prevents watermark advancement.
- `401`/`403` stops the whole run immediately.
- Retryable failures use existing bounded retry behavior.
- Concurrent Manual Sync attempts are rejected.
- Manual Sync has no dedicated Cancel button in MVP.

## Decisions & Assumptions
- Decision: MVP execution path is desktop UI Manual Sync only.
- Decision: Manual Sync performs real upload, not dry-run.
- Decision: Scheduled/background execution is out of scope; existing background preference behavior remains.
- Decision: CLI sync path is out of scope for this feature.
- Decision: Manual Sync targets all eligible discovered Apple Mail content.
- Decision: Production bootstrap wires the real Apple Mail source runner through the existing sync engine adapter slot.
- Decision: Durable watermarks advance per safe uploaded chunk.
- Decision: Diagnostics must be sanitized and privacy-preserving.
- Assumption: Existing Apple Mail adapter, cloud sync client, sync engine, and watermark store contracts remain the base implementation seams.
- Assumption: The existing ingestion API batch limit remains 100 messages.

## Out of Scope
- Scheduled/background sync execution.
- CLI sync/manual path changes.
- Dry-run mode.
- iMessage syncing.
- Source/account/mailbox selection UI.
- Dedicated Cancel button.
- Detailed sync inspector UI beyond compact status and bounded diagnostics.
- Changing ingestion API semantics.

## Open / Deferred Questions
- Deferred: Whether a future feature should turn Start Background Sync into real scheduling.
- Deferred: Whether future users need mailbox/account/source selection.
- Deferred: Whether future support tooling needs a detailed run inspector or exportable diagnostics bundle.
- Deferred: Whether CLI sync should later be replaced with the same production source-runner path.

## Status
[x] Draft  [x] Reviewed  [x] Approved
