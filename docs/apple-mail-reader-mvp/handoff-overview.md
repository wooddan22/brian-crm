# Handoff: Apple Mail Reader MVP

**Branch:** `codex/apple-mail-reader-mvp`   **Date:** 2026-06-16
**Overall status:** Completed with flags to review

## Read this first
- The implementation is fixture-backed. Real Apple Mail filesystem adapters, Full Disk Access prompt behavior, and production Mail database fixtures remain outside this MVP verification.
- `docs/apple-mail-reader-mvp/implementation-plan.md` still has unchecked Reviewed/Approved boxes; this run treated the user's request to proceed as approval.
- The run continued on `codex/apple-mail-reader-mvp` rather than `feature/apple-mail-reader-mvp`.
- Duplicate mailbox preference is an implementation choice: `sent/outbox`, then `inbox`, then `archive/all`, then other non-excluded mailboxes.
- HTML retention currently uses a 1 MiB fixture-side limit until the production ingestion body-size budget is confirmed.
- The approved requirements, scaffold, testing strategy, and implementation plan files are still untracked in the worktree; the runnable acceptance test and implementation commits are tracked.
- Follow-up sync cleanup resolved the old `localmail.Scanner` question by removing that path and routing top-level sync through `AppleMailReader`.

## Acceptance Criteria Status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Supported Mail compatibility | Verified | `TestAC1SupportedMailCompatibility` green |
| AC-2 | Unsupported Mail layout | Verified | `TestAC2UnsupportedMailLayoutDoesNotScanOrAdvanceWatermarks` green |
| AC-3 | Full Disk Access missing | Verified | `TestAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance` green |
| AC-4 | Required normalized identity | Verified | `TestAC4RequiredNormalizedIdentity` green |
| AC-5 | Required message content and metadata | Verified | `TestAC5RequiredMessageContentAndMetadata` green |
| AC-6 | Threading header preservation | Verified | `TestAC6ThreadingHeaderPreservation` green |
| AC-7 | Missing or malformed threading headers | Verified | `TestAC7MissingOrMalformedThreadingHeadersDoNotBlockMessage` green |
| AC-8 | Body extraction priority | Verified | `TestAC8BodyExtractionPriorityUsesPlaintextBeforeHTML` green |
| AC-9 | HTML fallback body text | Verified | `TestAC9HTMLFallbackBodyText` green |
| AC-10 | Attachments out of scope | Verified | `TestAC10AttachmentsOutOfScopeDoNotBlockBodyIngestion` green |
| AC-11 | Per-mailbox watermark filtering | Verified | `TestAC11PerMailboxWatermarkFiltering` green |
| AC-12 | First-run lookback | Verified | `TestAC12FirstRunLookback` green |
| AC-13 | Chunked scanning | Verified | `TestAC13ChunkedScanning` green |
| AC-14 | Stable scan upper bound | Verified | `TestAC14StableScanUpperBound` green |
| AC-15 | Direction inference | Verified | `TestAC15DirectionInference` green |
| AC-16 | Mailbox filtering | Verified | `TestAC16MailboxFiltering` green |
| AC-17 | Duplicate mailbox appearances | Verified | `TestAC17DuplicateMailboxAppearances` green |
| AC-18 | Locked or busy database | Verified | `TestAC18LockedOrBusyDatabaseFailsRecoverablyWithoutWatermarkAdvance` green |
| AC-19 | Read-only local access | Verified | `TestAC19ReadOnlyLocalAccess` green |
| AC-20 | Performance bounds | Verified | `TestAC20PerformanceBoundsUseChunkedPagination` green |
| AC-21 | Data integrity | Verified | `TestAC21DataIntegrityDoesNotAdvancePastUnsafeChunkItem` green plus sync unit tests |
| AC-22 | Observability | Verified | `TestAC22ObservabilityMetadataCounts` green |
| AC-23 | Privacy-safe diagnostics | Verified | `TestAC23PrivacySafeDiagnostics` green plus final privacy unit tests |

## Per-phase Log
### Phase 1: Compatibility And Read-Only Access Gate - Complete
- Built: supported-layout probe, unsupported/permission/busy source failures, read-only trace, sanitizer foundation.
- Tests added: `client/internal/localmail/applemail_test.go`
- Suite after phase: localmail package, AC-1/2/3/18/19 slice, and `go test ./client/...` passed.
- ACs closed: AC-1, AC-2, AC-3, AC-18, AC-19.
- Commit: `41711a6`

### Phase 2: Mailbox Streams, Cursors, And Bounded Scan Planning - Complete
- Built: mailbox filtering, compound cursor filtering, first-run lookback, stable upper bounds, deterministic chunking, bounded buffer metrics.
- Tests added: `client/internal/localmail/applemail_test.go`
- Suite after phase: accumulated AC slice through Phase 2 and `go test ./client/...` passed.
- ACs closed: AC-11, AC-12, AC-13, AC-14, AC-16, AC-20.
- Commit: `b8a55f8`

### Phase 3: Identity, Metadata, Direction, And Mailbox Dedupe - Complete
- Built: source identity, client message IDs, participant/timestamp mapping, direction inference, duplicate source-message dedupe.
- Tests added: `client/internal/localmail/applemail_test.go`
- Suite after phase: accumulated AC slice through Phase 3 and `go test ./client/...` passed.
- ACs closed: AC-4, AC-15, AC-17.
- Commit: `d1b5968`

### Phase 4: Body, Threading Headers, And Attachment Omission - Complete
- Built: plaintext-first body selection, HTML fallback, RFC threading header filtering, attachment omission diagnostics, corrupt-body skips, parse-warning counts.
- Tests added: `client/internal/localmail/applemail_test.go`
- Suite after phase: AC-1 through AC-20 slice and `go test ./client/...` passed.
- ACs closed: AC-5, AC-6, AC-7, AC-8, AC-9, AC-10.
- Commit: `998f079`

### Phase 5: Sync Chunk Outcomes And Watermark-Safe Advancement - Complete
- Built: sync chunk outcome evaluation, cursor envelope handling, source stream mapping, no-advance behavior on request or unsafe item failures.
- Tests added: `client/internal/sync/applemail_test.go`
- Suite after phase: AC-1 through AC-21 slice and `go test ./client/...` passed.
- ACs closed: AC-21.
- Commit: `60e2649`

### Phase 6: Observability, Privacy, And Acceptance Harness Integration - Complete
- Built: final metadata/privacy coverage, fixture-backed acceptance harness wiring, temporary SQLite watermark integration for sync acceptance checks.
- Tests added: `client/internal/localmail/applemail_test.go`, `client/internal/sync/applemail_test.go`, `client/tests/acceptance/apple_mail_reader_mvp_acceptance_test.go`
- Suite after phase: 23/23 AC-tagged acceptance tests passed; full acceptance client suite passed.
- ACs closed: AC-22, AC-23; final confirmation AC-1 through AC-21.
- Commit: `3011ebb`

## Hard Ejects
- None.

## Soft Flags
- **process-deviation - setup:** stale implementation-plan approval checkboxes treated as approved by the user's proceed request.
- **process-deviation - setup:** branch is `codex/apple-mail-reader-mvp`, not `feature/apple-mail-reader-mvp`.
- **interpretation - Phase 1:** anchored AC regexes used for verification to avoid accidental AC-10+ matches.
- **interpretation - Phase 3:** duplicate mailbox preference order chosen as `sent/outbox`, `inbox`, `archive/all`, then other non-excluded mailboxes.
- **interpretation - Phase 4:** HTML body retention capped at 1 MiB pending production ingestion limit confirmation.
- **unverified - Phase 5:** durable watermark advancement is covered by sync unit tests and final temporary SQLite acceptance wiring, not a real production store.
- **unverified - Phase 6:** final integration uses fixture-backed Apple Mail stores, not real macOS Mail filesystem databases.

## Not Verified
- Real Apple Mail database schemas beyond the fixture-backed Sonoma/Sequoia layouts.
- Actual Full Disk Access prompt/user flow on macOS.
- Real Mail filesystem body/MIME extraction and message-file IO.
- Real cloud ingestion API calls; acceptance uses local fixture outcomes.
- Production body-size limits for HTML retention.

## Full Suite Result
- `go test ./client/internal/localmail ./client/internal/sync ./client/internal/watermark` passed.
- `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC'` passed, 23/23 AC-tagged tests.
- `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/...` passed.
- `go test ./client/...` passed.
- Determinism note: no flaky tests observed in the final verification pass.

## Open Questions / Follow-ups
- Track or intentionally discard the uncommitted approved docs: `requirements.md`, `scaffold.md`, `testing-strategy.md`, and `implementation-plan.md`.
- Commit or review the follow-up removal of `client/internal/localmail/scanner.go` and the `sync.Run` wiring to `AppleMailReader`.
- Confirm duplicate-mailbox priority and HTML retention limit before production adapter work.
- Add real Apple Mail filesystem fixtures and adapter tests before shipping extraction against live Mail stores.

## Sign-off
[ ] All ACs verified  [ ] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
