# Handoff: iMessage Reader MVP

**Branch:** codex/imessage-reader-mvp   **Date:** 2026-06-17
**Overall status:** Completed with flags to review

## Read this first
- Phase setup: The run used `codex/imessage-reader-mvp` instead of `feature/imessage-reader-mvp` because this checkout could not create the `feature/*` ref namespace.
- Phase 3: The deterministic `source_account` fallback is `local-device:imessage`; confirm that label is acceptable for downstream grouping and audit displays.
- Verification is fixture-backed. Real `~/Library/Messages/chat.db`, Full Disk Access prompts, and macOS schema adapters were not exercised in this run.
- Phase 1 briefly hard-ejected because the first delegated Go `-run` selector was unanchored and over-selected future AC tests. The user approved resuming with anchored selectors; all later phase and integration commands used anchored selectors.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Compatible Messages database | Verified | `TestIMessageAC1CompatibleMessagesDatabase` green |
| AC-2 | Unsupported schema | Verified | `TestIMessageAC2UnsupportedSchemaDoesNotScanOrAdvanceWatermark` green |
| AC-3 | Full Disk Access missing | Verified | `TestIMessageAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance` green |
| AC-4 | Required dedupe identity | Verified | `TestIMessageAC4RequiredDedupeIdentityUsesGUID` green |
| AC-5 | Missing GUID | Verified | `TestIMessageAC5MissingGUIDIsSkippedAndNeverUsesROWID` green |
| AC-6 | Edited message revisions | Verified | `TestIMessageAC6EditedMessageRevisionGetsDeterministicIdentity` green |
| AC-7 | No invented edit revisions | Verified | `TestIMessageAC7ChangedTextWithoutEditMarkerDoesNotInventRevision` green |
| AC-8 | Required timestamp | Verified | `TestIMessageAC8RequiredTimestampIsUTCAndRFC3339` green |
| AC-9 | Invalid timestamp | Verified | `TestIMessageAC9InvalidTimestampIsSkipped` green |
| AC-10 | Direction inference | Verified | `TestIMessageAC10DirectionInferenceFromIsFromMe` green |
| AC-11 | Missing direction | Verified | `TestIMessageAC11MissingDirectionIsSkipped` green |
| AC-12 | Text message normalization | Verified | `TestIMessageAC12TextMessageNormalization` green |
| AC-13 | Attachment-only messages | Verified | `TestIMessageAC13AttachmentOnlyMessagesEmitMetadataOnlyCommunication` green |
| AC-14 | Empty non-communication rows | Verified | `TestIMessageAC14EmptyNonCommunicationRowsAreSkippedWithSanitizedObservability` green |
| AC-15 | Attachment metadata limits | Verified | `TestIMessageAC15AttachmentMetadataLimits` green |
| AC-16 | No attachment content or paths | Verified | `TestIMessageAC16AttachmentPayloadExcludesBinaryContentAndLocalPaths` green |
| AC-17 | Group chat support | Verified | `TestIMessageAC17GroupChatIncludesSourceChatIDAndCompleteParticipantSet` green |
| AC-18 | One-on-one chat support | Verified | `TestIMessageAC18OneOnOneChatIncludesSameNormalizedFields` green |
| AC-19 | Global watermark filtering | Verified | `TestIMessageAC19GlobalWatermarkFilteringUsesCompoundCursor` green |
| AC-20 | First-run lookback | Verified | `TestIMessageAC20FirstRunLookbackCapsAtThirtyDays` green |
| AC-21 | Read-only access | Verified | `TestIMessageAC21ReadOnlyMessagesDatabaseAccess` green |
| AC-22 | Bounded scanning | Verified | `TestIMessageAC22BoundedScanningUsesDeterministicChunks` green |
| AC-23 | Watermark safety | Verified | `TestIMessageAC23WatermarkDoesNotAdvancePastUnsafeChunkItem` green |
| AC-24 | Privacy-safe diagnostics | Verified | `TestIMessageAC24PrivacySafeDiagnostics` green |
| AC-25 | Observability | Verified | `TestIMessageAC25ObservabilityMetadataCounts` green |

## Per-phase log
### Phase 1: Source Access, Compatibility, And Read-Only Gate - Complete
- Built: compatibility probe, permission/unsupported scan gate, read-only trace, initial diagnostics sanitizer.
- Tests added: `client/internal/localmail/imessage_test.go`
- Suite after phase: AC-1, AC-2, AC-3, AC-21 selected green; default client suite green.
- ACs closed: AC-1, AC-21; AC-2/AC-3 completed in Phase 5.
- Deviations from plan: resumed after correcting the delegated test selector.
- Commit: `837f501`

### Phase 2: Global Cursor, Lookback, And Bounded Scan Planner - Complete
- Built: cursor comparator, lookback boundary, deterministic row ordering, chunking, scan metrics.
- Tests added: `client/internal/localmail/imessage_phase2_test.go`
- Suite after phase: AC-1/2/3/19/20/21/22 selected green.
- ACs closed: AC-19, AC-20.
- Deviations from plan: none.
- Commit: `55a13ce`

### Phase 3: Core Message Normalization And Safe Skips - Complete
- Built: GUID identity, timestamp/direction validation, account fallback, participants, text normalization, skip counters.
- Tests added: `client/internal/localmail/imessage_phase3_test.go`
- Suite after phase: Phase 1-3 selected acceptance tests green.
- ACs closed: AC-4, AC-5, AC-8, AC-9, AC-10, AC-11, AC-12, AC-14, AC-17, AC-18.
- Deviations from plan: none.
- Commit: `fbfe1bc`

### Phase 4: Edit Revisions And Attachment Metadata - Complete
- Built: edit revision identities, suppression of unsafe text-only edits, attachment-only emission, metadata projection.
- Tests added: `client/internal/localmail/imessage_test.go`
- Suite after phase: AC-1 through AC-22 selected acceptance tests green.
- ACs closed: AC-6, AC-7, AC-13, AC-15, AC-16.
- Deviations from plan: none.
- Commit: `f90bdb5`

### Phase 5: Sync Chunk Outcomes And Global Watermark Safety - Complete
- Built: iMessage sync chunk outcome handling, cursor envelope conversion, global stream key, no-advance failure paths.
- Tests added: `client/internal/sync/imessage_test.go`
- Suite after phase: AC-1 through AC-23 selected acceptance tests green.
- ACs closed: AC-2, AC-3, AC-23; AC-19 reinforced.
- Deviations from plan: none.
- Commit: `f99c0ac`

### Phase 6: Observability, Privacy, And Acceptance Integration - Complete
- Built: final metadata aggregation, diagnostic privacy coverage, full iMessage acceptance closure.
- Tests added: `client/internal/localmail/imessage_phase6_test.go`, `client/internal/sync/imessage_test.go`, `client/tests/acceptance/imessage_reader_mvp_acceptance_test.go`
- Suite after phase: full AC-1 through AC-25 acceptance suite green.
- ACs closed: AC-22, AC-24, AC-25; final confirmation for AC-1 through AC-23.
- Deviations from plan: none.
- Commit: `25560b1`

## Hard ejects
- **Phase 1 - trigger 3/5:** The initial delegated selector `-run 'TestIMessageAC(1|2|3|21)'` also matched AC10-AC25 under Go regex prefix matching.
  - Question resolved: user approved resuming with `-run '^TestIMessageAC(1|2|3|21)([^0-9]|$)'`.
  - State after resolution: Phase 1 completed and committed; no later phase used the unanchored selector.

## Soft flags
- **process-deviation - setup:** Branch is `codex/imessage-reader-mvp`, not `feature/imessage-reader-mvp` - *check:* confirm branch naming before merge.
- **interpretation - Phase 3:** Fallback source account is `local-device:imessage` - *check:* confirm downstream grouping/audit display expectations.

## Not verified
- Real macOS Messages database access, Full Disk Access prompt behavior, and schema drift against live `chat.db`.
- Production adapter from filesystem `~/Library/Messages/chat.db` into the fixture-backed `IMessageStore`.
- Real ingestion API payload compatibility for attachment metadata beyond the local sync/watermark adapter contract.

## Full suite result
- `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC'`: passing.
- `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing.
- `go test -race ./client/internal/localmail ./client/internal/sync`: passing.
- Determinism note: no flaky failures observed; sandbox-only local port binding failures appeared earlier and passed with permitted `go test` execution.

## Open questions / follow-ups
- Decide whether `local-device:imessage` is the desired durable fallback source account label.
- Add a future production-adapter feature for live `chat.db` discovery/opening if this MVP should move beyond fixture-backed local source behavior.
- Confirm ingestion API field shape for attachment metadata before wiring the upload payload beyond local reader/sync contracts.

## Sign-off
[x] All ACs verified  [x] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
