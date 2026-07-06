# Handoff: Real Apple Mail Adapter

**Branch:** feature/apple-mail-adapter   **Date:** 2026-07-06
**Overall status:** Completed with flags to review

## Read this first
- Phase 4: bounded-memory behavior is verified at the chunk planner and acceptance metric boundary. The fixture extractor still materializes `Store.Messages` for acceptance visibility, so review whether that is acceptable for the first production adapter pass.
- The suite uses synthetic Sonoma/Sequoia-compatible SQLite fixtures, sidecars, and `.emlx` files. No real user Mail data was read during verification.
- Future/unknown Apple Mail schemas intentionally fail recoverably as `unsupported_store`; adding a future schema should be a new detector/extractor pass.
- Historical Phase 1 and Phase 2 soft flags are resolved by later phases: root-selection shim was replaced by schema/message extraction, and AC-22 is now covered by non-empty chunk assertions.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Supported layout discovery | Verified | `TestRealAppleMailAC1SupportedLayoutDiscovery` green |
| AC-2 | Unsupported layout recovery | Verified | `TestRealAppleMailAC2UnsupportedLayoutRecovery` green |
| AC-3 | Runtime schema selection | Verified | `TestRealAppleMailAC3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames` green |
| AC-4 | Read-only source access | Verified | `TestRealAppleMailAC4ReadOnlySourceAccess` green |
| AC-5 | Real adapter fixture scan | Verified | `TestRealAppleMailAC5RealAdapterFixtureScan` green |
| AC-6 | Message identity preservation | Verified | `TestRealAppleMailAC6MessageIdentityPreservation` green |
| AC-7 | Stable source account fallback | Verified | `TestRealAppleMailAC7StableSourceAccountFallback` green |
| AC-8 | Source message ID selection | Verified | `TestRealAppleMailAC8SourceMessageIDSelection` green |
| AC-9 | Threading header preservation | Verified | `TestRealAppleMailAC9ThreadingHeaderPreservation` green |
| AC-10 | Body extraction priority | Verified | `TestRealAppleMailAC10BodyExtractionPriority` green |
| AC-11 | HTML body fallback | Verified | `TestRealAppleMailAC11HTMLBodyFallback` green |
| AC-12 | Mailbox appearance preservation | Verified | `TestRealAppleMailAC12MailboxAppearancePreservation` green |
| AC-13 | Default mailbox scope | Verified | `TestRealAppleMailAC13DefaultMailboxScope` green |
| AC-14 | Message-local failure handling | Verified | `TestRealAppleMailAC14MessageLocalFailureHandling` green |
| AC-15 | Systemic failure handling | Verified | `TestRealAppleMailAC15SystemicFailureHandling` green plus sync no-advance tests |
| AC-16 | Strict local operation | Verified | `TestRealAppleMailAC16StrictLocalOperation` green |
| AC-17 | Root override for fixtures | Verified | `TestRealAppleMailAC17RootOverrideForFixtures` green |
| AC-18 | Per-chunk cursor proposals | Verified | `TestRealAppleMailAC18PerChunkCursorProposals` green |
| AC-19 | Safe watermark advancement | Verified | `TestRealAppleMailAC19SafeWatermarkAdvancement` green |
| AC-20 | Unsafe outcome does not advance | Verified | `TestRealAppleMailAC20UnsafeOutcomeDoesNotAdvance` green |
| AC-21 | Privacy-safe diagnostics | Verified | `TestRealAppleMailAC21PrivacySafeDiagnostics` green plus `privacy_phase6_test.go` |
| AC-22 | Bounded memory and pagination | Verified | `TestRealAppleMailAC22BoundedMemoryAndPagination` green; see review flag |
| AC-23 | No source file modification | Verified | `TestRealAppleMailAC23NoSourceFileModification` green plus hash/mtime tests |

## Per-phase log
### Phase 1: Discovery, Root Selection, And Schema Probe - Complete
- Built: root override/default selection, schema probe, read-only SQLite open intent, recoverable probe classifications, sanitized probe diagnostics.
- Tests added: `client/internal/applemail/adapter_phase1_test.go`
- Suite after phase: targeted AC-1/AC-3/AC-17 green; later ACs still red as planned.
- ACs closed: AC-1, AC-3, AC-17
- Deviations from plan: temporary filename-only root-selection observability; resolved by later phases.
- Commit: `fc3a6ad`

### Phase 2: Schema-Backed Store Extraction - Complete
- Built: Sonoma/Sequoia metadata extractors, fixture SQLite schemas, mailbox filtering, stable account fallback, local source ID selection, systemic scan failures.
- Tests added: `client/internal/applemail/schema_phase2_test.go`
- Suite after phase: 15/23 gated Real Apple Mail AC tests green.
- ACs closed: AC-2, AC-5, AC-6, AC-7, AC-8, AC-12, AC-13, adapter-level AC-15
- Deviations from plan: AC-22 top-level pass was not claimed until Phase 4.
- Commit: `1da9c58`

### Phase 3: Message File And Body Extraction - Complete
- Built: read-only `.emlx` parsing, plaintext-first and HTML fallback bodies, threading header preservation, item-level skip diagnostics, strict local operation.
- Tests added: `client/internal/applemail/message_files_phase3_test.go`
- Suite after phase: 20/23 gated Real Apple Mail AC tests green.
- ACs closed: AC-4, AC-10, AC-11, AC-14, AC-16; reinforced AC-5, AC-6, AC-8, AC-9
- Deviations from plan: none.
- Commit: `f7439f5`

### Phase 4: Streaming Pagination And Per-Chunk Cursor Proposals - Complete
- Built: chunk planner, batch cap of 100, cursor proposal per chunk, peak-buffer metrics, deterministic record ordering.
- Tests added: `client/internal/applemail/chunks_phase4_test.go`
- Suite after phase: 21/23 gated Real Apple Mail AC tests green.
- ACs closed: AC-18, AC-22
- Deviations from plan: bounded no-full-load proof is at planner/metric boundary while fixtures remain in-memory.
- Commit: `991e278`

### Phase 5: Sync Chunk Integration And Watermark Safety - Complete
- Built: adapter `RunSyncChunk`, safe outcome advancement, unsafe/request failure no-advance, quarantine-safe handling, cursor preservation.
- Tests added: `client/internal/applemail/sync_phase5_test.go`
- Suite after phase: 23/23 gated Real Apple Mail AC tests green.
- ACs closed: AC-15, AC-19, AC-20
- Deviations from plan: none.
- Commit: `d0258e6`

### Phase 6: Privacy, Immutability, And Full Acceptance Wiring - Complete
- Built: shared sanitizer hardening, diagnostics leak coverage, hash/mtime source immutability tests, metadata/access-trace completeness.
- Tests added: `client/internal/applemail/privacy_phase6_test.go`
- Suite after phase: 23/23 gated Real Apple Mail AC tests green; `go test ./client/...` green.
- ACs closed: AC-21, AC-23; final confirmation for AC-1 through AC-20 and AC-22
- Deviations from plan: none.
- Commit: `fb88cf3`

## Hard ejects
- None.

## Soft flags
- **unverified - Phase 4:** Large-mailbox no-full-load behavior is verified at the chunk planner buffer boundary, while the current fixture extraction still materializes `Store.Messages` for acceptance visibility. Check whether this fixture-level proof is enough before expanding to a production streaming database iterator.

## Not verified
- Real user Apple Mail stores were not scanned; all evidence uses synthetic fixtures.
- Support for future unknown Apple Mail schemas is intentionally not implemented and recoverably fails.
- Attachment binary ingestion remains out of scope.

## Full suite result
- `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` passed: 23/23 Real Apple Mail AC tests green.
- `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...` passed.
- Determinism note: no flaky tests observed during orchestration.

## Open questions / follow-ups
- Decide whether to replace the in-memory fixture extraction path with a production streaming database iterator metric in a later pass.
- Add future Apple Mail schema extractors only through explicit detector/extractor coverage.

## Sign-off
[ ] All ACs verified  [ ] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
