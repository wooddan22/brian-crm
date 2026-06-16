# Handoff: Local Watermark Store

**Branch:** local-watermark-store   **Date:** 2026-06-16
**Overall status:** Completed with flags to review

## Read this first
- Branch naming deviated from the orchestration template: `feature/local-watermark-store` could not be created in this checkout, so the work continued on `local-watermark-store`.
- This branch was already based on prior local sync app-shell work. Review the Local Watermark Store run from `ae3f3be` through `e97f251`; `main..HEAD` includes earlier feature commits too.
- `docs/local-watermark-store/scaffold.md` still has unchecked Reviewed/Approved boxes, even though the user approved proceeding and the scaffold was independently confirmed good red.
- AC-16 passed, and package tests cover injected cursor/quarantine/metadata rollback, but the acceptance fixture itself reaches rollback through incomplete-quarantine validation. Consider strengthening the acceptance fixture later.
- Race verification for `client/internal/watermark` passed only with escalated permissions; the first sandboxed attempt failed at build/runtime setup.

## Acceptance Criteria Status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Empty stream initialization | Verified | `TestAC1EmptyStreamInitializationReturnsReaderInitialCursor` green |
| AC-2 | Per-stream cursor persistence | Verified | `TestAC2PerStreamCursorPersistenceIsKeyedIndependently` green; reset/purge scoping tests green |
| AC-3 | Versioned cursor validation | Verified | `TestAC3VersionedCursorValidationRejectsInvalidCursorsRecoverably` green |
| AC-4 | Apple Mail cursor fields | Verified | `TestAC4AppleMailCursorRequiresStableCompoundFields` green |
| AC-5 | iMessage cursor fields | Verified | `TestAC5IMessageCursorRequiresChatRowTimestampAndGuidFields` green |
| AC-6 | Advance after durable cloud success | Verified | `TestAC6AdvanceAfterCreatedAndDuplicateResults` green |
| AC-7 | Do not advance on unsafe failures | Verified | `TestAC7UnsafeBatchResultsDoNotAdvanceCursor` green |
| AC-8 | Quarantine invalid item | Verified | `TestAC8QuarantineInvalidItemAllowsCursorAdvanceWithSanitizedDiagnostics` green |
| AC-9 | Restart after cloud success before local save | Verified | `TestAC9RestartAfterCloudSuccessBeforeLocalSaveResendsAndAdvancesOnDuplicates` green |
| AC-10 | Sync metadata persistence | Verified | `TestAC10SyncMetadataPersistsSeparatelyFromCursorJSON` green |
| AC-11 | Per-stream lock | Verified | `TestAC11PerStreamLockRejectsOrDelaysOverlappingRuns` green |
| AC-12 | Compare-and-swap advancement | Verified | `TestAC12CompareAndSwapAdvancesOnlyFromExpectedCursor` green |
| AC-13 | Debug reset | Verified | `TestAC13DebugResetClearsCursorAndPreservesQuarantineAndHistory` green |
| AC-14 | Debug full purge | Verified | `TestAC14DebugFullPurgeRemovesStreamCursorQuarantinesAndMetadata` green |
| AC-15 | Durability | Verified | `TestAC15DurabilitySurvivesProcessRestartFromAppDataDirectory` green; reopen package tests green |
| AC-16 | Data integrity | Verified | `TestAC16BatchStateWritesAreAtomicAcrossCursorQuarantineAndMetadata` green; injected rollback package test green |
| AC-17 | Observability | Verified | `TestAC17ObservabilityDiagnosticsSurviveRestartAndRedactSensitiveContent` green |

## Per-Phase Log
### Phase 1: Stream Cursor Domain And Durable Persistence - Complete
- Built: Source stream identity, cursor validation, SQLite cursor persistence, restart cursor load.
- Tests added: `client/internal/watermark/store_test.go`.
- Suite after phase: AC-1 through AC-5 green; `go test ./client/...` green.
- ACs closed: AC-1, AC-2, AC-3, AC-4, AC-5.
- Deviations from plan: none.
- Commit: `6b27696`.

### Phase 2: Batch Advancement And Quarantine Transaction - Complete
- Built: Safe/unsafe batch advancement, invalid-item quarantine persistence, sanitized quarantine diagnostics, cursor/quarantine transaction.
- Tests added: batch safe/unsafe, quarantine requirements, rollback, duplicate replay tests.
- Suite after phase: AC-1 through AC-9 green.
- ACs closed: AC-6, AC-7, AC-8; AC-9 partially advanced.
- Deviations from plan: Minimal cursor/quarantine `LoadStreamStatus` added for AC-8 visibility.
- Commit: `2b7aae8`.

### Phase 3: Sync Run Metadata And Diagnostic Status - Complete
- Built: Metadata persistence separate from cursor JSON, status aggregation, metadata diagnostics, metadata transaction participation.
- Tests added: metadata save/load, counts/timestamps, sanitized errors, injected rollback, restart durability.
- Suite after phase: enabled AC slice green.
- ACs closed: AC-10, AC-16.
- Deviations from plan: none.
- Commit: `86d8b22`.

### Phase 4: Per-Stream Concurrency Controls - Complete
- Built: Compare-and-swap advancement and process-local per-stream lock manager.
- Tests added: CAS success/stale/scoping and lock acquisition/release tests.
- Suite after phase: enabled AC slice green.
- ACs closed: AC-11, AC-12.
- Deviations from plan: none.
- Commit: `6812853`.

### Phase 5: Debug Reset And Full Purge - Complete
- Built: Debug reset preserving quarantine/metadata and purge removing cursor/quarantine/metadata by full stream key.
- Tests added: reset/purge behavior and neighboring stream preservation tests.
- Suite after phase: enabled AC slice green.
- ACs closed: AC-13, AC-14.
- Deviations from plan: none.
- Commit: `a507a5a`.

### Phase 6: Restart Durability And Acceptance Harness Integration - Complete
- Built: Final restart durability and redaction confirmation tests.
- Tests added: full status reopen, duplicate replay after restart, diagnostics redaction after restart.
- Suite after phase: 17/17 Local Watermark Store acceptance tests green.
- ACs closed: AC-9, AC-15, AC-17; AC-1 through AC-16 reconfirmed.
- Deviations from plan: none.
- Commit: `e97f251`.

## Hard Ejects
- None.

## Soft Flags
- **process-deviation - setup:** Proceeded despite stale scaffold approval checkboxes. Check whether `docs/local-watermark-store/scaffold.md` should be marked reviewed/approved.
- **process-deviation - setup:** Continued on `local-watermark-store` instead of `feature/local-watermark-store`. Confirm branch naming before merge.
- **interpretation - Phase 2:** Implemented minimal `LoadStreamStatus` cursor/quarantine loading so AC-8 can inspect quarantines. Phase 3 later extended it with metadata and diagnostics.
- **overfitting - Phase 3:** AC-16 acceptance fixture does not force the injected write-failure path; package tests do. Consider future acceptance-suite strengthening.

## Not Verified
- Cross-process locking is not implemented or claimed; Phase 4 lock semantics are process-local, matching the approved engine-level lock boundary.
- Real Wails app-data directory integration was not exercised with a running Wails app; tests use temporary app-data directories.
- Production filesystem durability under abrupt OS crash or disk-full conditions was not simulated.

## Full Suite Result
- `go test -count=1 ./client/internal/watermark`: passed.
- `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test -count=1 ./client/tests/acceptance -run 'TestAC'`: passed, 17/17 Local Watermark Store ACs.
- `go test -count=1 ./client/...`: passed with escalated local port permissions for existing `httptest` users.
- `go test -count=1 ./server/...`: passed.
- `go test -race -count=1 ./client/internal/watermark`: passed with escalated permissions.
- Determinism note: no flaky Local Watermark Store tests observed.

## Open Questions / Follow-Ups
- Decide whether to strengthen AC-16 acceptance coverage so the injected failure hook must be exercised by the acceptance test itself.
- Decide whether branch review should be based on the Local Watermark Store commit range rather than `main..HEAD`, because this branch includes prior local sync app-shell commits.
- Mark scaffold status checkboxes if the documentation should reflect the approval already used for this run.

## Sign-Off
[x] All ACs verified  [x] Non-functional verified within local-test limits  [x] Flags recorded  [ ] Human review complete  [ ] Merge approved
