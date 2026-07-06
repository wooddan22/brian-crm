# Run Log: Real Apple Mail Adapter

**Branch:** feature/apple-mail-adapter
**Started:** 2026-07-06
**Orchestrator:** phase-orchestration

## Preconditions
- Requirements: `docs/real-apple-mail-adapter/requirements.md` approved with AC-1 through AC-23.
- Acceptance suite: `client/tests/acceptance/real_apple_mail_adapter_acceptance_test.go` approved and at good red.
- Scaffold: `client/internal/applemail/` approved.
- Phase plan: `docs/real-apple-mail-adapter/implementation-plan.md` approved with AC to phase satisfiability map.

## Setup Verification
- Branch confirmed: `feature/apple-mail-adapter`.
- Gated-off scaffold check: `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance` passed.
- Good red check: `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` failed for scaffold `ErrNotImplemented` / reached assertions only; no missing-symbol failures observed.

## Phase Results
- phase: Phase 1 - Discovery, Root Selection, And Schema Probe
  status: complete
  date: 2026-07-06
  acs_closed: AC-1, AC-3, AC-17
  partial_acs: AC-2, AC-4, AC-15, AC-21, AC-23
  tests_added:
    - `client/internal/applemail/adapter_phase1_test.go`: default-vs-override root selection, runtime schema capability selection with misleading version folders, unsupported missing capabilities, permission/locked/busy classification, read-only SQLite DSN intent, sanitized probe diagnostics
  acceptance_switched_on:
    - AC-1: `TestRealAppleMailAC1SupportedLayoutDiscovery`
    - AC-3: `TestRealAppleMailAC3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames`
    - AC-17: `TestRealAppleMailAC17RootOverrideForFixtures`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(1SupportedLayoutDiscovery|3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames|17RootOverrideForFixtures)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
  notes:
    - Probe now resolves default `~/Library/Mail` roots, honors explicit overrides, discovers version folders as hints only, opens SQLite through read-only DSNs, and reports recoverable unsupported/permission/locked classifications with sanitized diagnostics.
- phase: Phase 2 - Schema-Backed Store Extraction
  status: complete
  date: 2026-07-06
  acs_closed: AC-2, AC-5, AC-6, AC-7, AC-8, AC-12, AC-13, AC-15
  partial_acs: AC-21, AC-23
  tests_added:
    - `client/internal/applemail/schema_phase2_test.go`: Sonoma/Sequoia SQLite extractor coverage, stable source-account fallback, Apple-local ID vs RFC `Message-ID`, participant/timestamp/subject mapping, mailbox appearance preservation, default mailbox filtering, unsupported scans with no records/no progress, and systemic permission/locked no-advance behavior.
  acceptance_switched_on:
    - AC-2: `TestRealAppleMailAC2UnsupportedLayoutRecovery`
    - AC-7: `TestRealAppleMailAC7StableSourceAccountFallback`
    - AC-12: `TestRealAppleMailAC12MailboxAppearancePreservation`
    - AC-13: `TestRealAppleMailAC13DefaultMailboxScope`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(2UnsupportedLayoutRecovery|7StableSourceAccountFallback|12MailboxAppearancePreservation|13DefaultMailboxScope)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(1SupportedLayoutDiscovery|2UnsupportedLayoutRecovery|3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames|7StableSourceAccountFallback|12MailboxAppearancePreservation|13DefaultMailboxScope|17RootOverrideForFixtures)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
    - Full gated Real Apple Mail sweep: 15/23 top-level AC tests passed, 8 failed, 0 skipped; failures remain in Phase 3/4/5 areas: AC-4, AC-10, AC-11, AC-14, AC-16, AC-18, AC-19, AC-20.
  notes:
    - `Adapter.Scan` now selects Sonoma/Sequoia extractors after probe, reads synthetic fixture SQLite metadata read-only into `localmail.AppleMailStore`, preserves every non-excluded mailbox appearance before reader dedupe, filters default mailbox scope, and returns recoverable unsupported/permission/locked scan failures without watermark advancement.
    - Acceptance fixtures now create real synthetic `Envelope Index.sqlite` files with layout, capability, mailbox, subject, message, and source-failure tables while retaining sidecar and message files for later phases.
- phase: Phase 3 - Message File And Body Extraction
  status: complete
  date: 2026-07-06
  acs_closed: AC-4, AC-5, AC-6, AC-8, AC-9, AC-10, AC-11, AC-14, AC-16
  partial_acs: AC-21, AC-23
  tests_added:
    - `client/internal/applemail/message_files_phase3_test.go`: `.emlx` parser coverage for plaintext plus HTML, HTML-only fallback, missing local bodies, corrupt files, missing files, valid and malformed threading headers, body/header limits, read-only access trace, no automation/network/write operations, and adapter-through-reader HTML fallback normalization.
  acceptance_switched_on:
    - AC-4: `TestRealAppleMailAC4ReadOnlySourceAccess`
    - AC-10: `TestRealAppleMailAC10BodyExtractionPriority`
    - AC-11: `TestRealAppleMailAC11HTMLBodyFallback`
    - AC-14: `TestRealAppleMailAC14MessageLocalFailureHandling`
    - AC-16: `TestRealAppleMailAC16StrictLocalOperation`
  reinforced:
    - AC-5: `TestRealAppleMailAC5RealAdapterFixtureScan`
    - AC-6: `TestRealAppleMailAC6MessageIdentityPreservation`
    - AC-8: `TestRealAppleMailAC8SourceMessageIDSelection`
    - AC-9: `TestRealAppleMailAC9ThreadingHeaderPreservation`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(4ReadOnlySourceAccess|10BodyExtractionPriority|11HTMLBodyFallback|14MessageLocalFailureHandling|16StrictLocalOperation)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(1SupportedLayoutDiscovery|2UnsupportedLayoutRecovery|3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames|4ReadOnlySourceAccess|5RealAdapterFixtureScan|6MessageIdentityPreservation|7StableSourceAccountFallback|8SourceMessageIDSelection|9ThreadingHeaderPreservation|10BodyExtractionPriority|11HTMLBodyFallback|12MailboxAppearancePreservation|13DefaultMailboxScope|14MessageLocalFailureHandling|15SystemicFailureHandling|16StrictLocalOperation|17RootOverrideForFixtures)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
    - Full gated Real Apple Mail sweep: 20/23 top-level AC tests passed, 3 failed, 0 skipped; failures remain in later phases: AC-18, AC-19, AC-20.
  notes:
    - `EMLXReader` now opens message files read-only, unwraps `.emlx` byte-count envelopes, reads MIME/plain/HTML bodies, derives readable text from HTML-only local bodies, preserves only valid threading headers, and returns deterministic local item failures for missing, corrupt, or locally unavailable bodies.
    - `Adapter.Scan` now enriches schema metadata records with local message-file body/header content before `localmail.AppleMailReader` normalization, records message-file read-only access trace evidence, skips deterministic item-level body failures with sanitized count diagnostics, and advances the scan cursor proposal past skipped message-local failures.
    - Acceptance and package fixtures now create concrete local message files for scan fixtures, including corrupt `.emlx` content when an existing fixture marks `CorruptBody`.
- phase: Phase 4 - Streaming Pagination And Per-Chunk Cursor Proposals
  status: complete
  date: 2026-07-06
  acs_closed: AC-18, AC-22
  partial_acs: AC-21, AC-23
  reinforced:
    - AC-14
  tests_added:
    - `client/internal/applemail/chunks_phase4_test.go`: deterministic extractor ordering for the chunk iterator, 205-record and 1000-record chunk planning, per-chunk cursor proposals from the last emitted record, batch-size normalization with a hard cap of 100, scan cursor advancement past deterministic item-level file failures, bounded peak-buffer metrics, and preservation of the ordered iterator stream without planner-side sorting.
  acceptance_switched_on:
    - AC-18: `TestRealAppleMailAC18PerChunkCursorProposals`
    - AC-22: `TestRealAppleMailAC22BoundedMemoryAndPagination`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -run 'Test(ExtractorOrdersRecordsDeterministicallyForChunkIterator|RecordChunkPlanner|ScanChunkPlanning)' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(18PerChunkCursorProposals|22BoundedMemoryAndPagination)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(1SupportedLayoutDiscovery|2UnsupportedLayoutRecovery|3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames|4ReadOnlySourceAccess|5RealAdapterFixtureScan|6MessageIdentityPreservation|7StableSourceAccountFallback|8SourceMessageIDSelection|9ThreadingHeaderPreservation|10BodyExtractionPriority|11HTMLBodyFallback|12MailboxAppearancePreservation|13DefaultMailboxScope|14MessageLocalFailureHandling|15SystemicFailureHandling|16StrictLocalOperation|17RootOverrideForFixtures|18PerChunkCursorProposals|22BoundedMemoryAndPagination)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` failed only AC-19 and AC-20, which remain Phase 5 sync/watermark work; 21/23 top-level AC tests passed, 2 failed, 0 skipped.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
  notes:
    - `RecordChunkPlanner` now normalizes empty, negative, and over-limit batch sizes to a hard cap of 100, emits bounded record chunks in iterator order, records peak buffered messages, and attaches one cursor proposal per chunk based on that chunk's last emitted record.
    - `Adapter.Scan` now exposes chunk records, per-chunk cursor proposals, peak-buffer metrics, and `LoadedFullMailboxBeforeEmit=false` while preserving the scan-level cursor proposal that can advance past deterministic item-level failures.
- phase: Phase 5 - Sync Chunk Integration And Watermark Safety
  status: complete
  date: 2026-07-06
  acs_closed: AC-15, AC-19, AC-20
  partial_acs: AC-21
  reinforced:
    - AC-18
  tests_added:
    - `client/internal/applemail/sync_phase5_test.go`: record-chunk-to-reader message conversion with cursor proposal preservation, adapter sync advancement for `created`, `duplicate`, and `quarantined_safe`, request failure and unsafe item no-advance behavior, and durable no-advance confirmation for unsupported, permission denied, and locked/busy scans.
  acceptance_switched_on:
    - AC-19: `TestRealAppleMailAC19SafeWatermarkAdvancement`
    - AC-20: `TestRealAppleMailAC20UnsafeOutcomeDoesNotAdvance`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(19SafeWatermarkAdvancement|20UnsafeOutcomeDoesNotAdvance)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` passed; 23/23 top-level Real Apple Mail Adapter AC tests passed, 0 skipped.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
  notes:
    - `Adapter.RunSyncChunk` now delegates to the existing Apple Mail sync chunk boundary, preserving the previous cursor on context failure, mapping adapter cloud outcomes into sync outcomes, and using the durable watermark store supplied to `NewAdapter`.
    - Adapter-level `quarantined_safe` outcomes are passed through as safe invalid/quarantine records so durable progress can advance only after the watermark store receives matching quarantine evidence.
    - Source account and mailbox stream propagation remains aligned with existing sync behavior: the source account is inferred from normalized messages and the mailbox stream from the proposed or previous cursor.
- phase: Phase 6 - Privacy, Immutability, And Full Acceptance Wiring
  status: complete
  date: 2026-07-06
  acs_closed: AC-21, AC-23
  final_verification: AC-1 through AC-20, AC-22
  partial_acs: none
  tests_added:
    - `client/internal/applemail/privacy_phase6_test.go`: diagnostics leak coverage for local paths, body text, raw headers, bearer tokens, and pairing codes; probe+scan hash/mtime preservation for SQLite databases, sidecars, and message files; mixed success/skip metadata aggregation; access trace completeness.
  acceptance_switched_on:
    - AC-21: `TestRealAppleMailAC21PrivacySafeDiagnostics`
    - AC-23: `TestRealAppleMailAC23NoSourceFileModification`
  verification:
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -run 'TestPhase6|TestSanitizeProbeDiagnosticsRedactsPathsAndSecrets' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestRealAppleMailAC(21PrivacySafeDiagnostics|23NoSourceFileModification)$' -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` passed; 23/23 top-level Real Apple Mail Adapter AC tests passed, 0 skipped.
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance -count=1` passed
    - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...` passed
  notes:
    - `newRealAppleMailAdapterHarness` remains wired directly to `applemail.NewAdapter` with a real SQLite watermark store.
    - Diagnostics are sanitized through a shared adapter sanitizer across probe, schema, parser, pagination, and synthetic sync-facing diagnostic surfaces before scan results are returned.
    - Synthetic fixtures model supported Sonoma and Sequoia layouts using `Envelope Index.sqlite` plus optional sidecars, `fixture.capabilities`, local `Messages/<mailbox>/<source>.emlx` files, and an `apple_mail_diagnostic_inputs` table used only to exercise privacy redaction paths.
    - The final Phase 6 decision for the Phase 4 bounded-memory soft flag is to keep the approved fixture-level metric proof: acceptance confirms chunks never exceed 100, peak buffered messages is capped at 100, and `LoadedFullMailboxBeforeEmit=false`.

## Soft Flags
- type: interpretation
  phase: Phase 1
  what: `DiscoverAndScan` returns filename-only fixture records from the selected root so AC-17 can observe override-root selection.
  why: AC-17 asserts selected-root message IDs, but Phase 1 may not implement body/MIME extraction; filename-only IDs prove root selection without parsing message content.
  check: Phase 2/3 should replace this fixture shim with schema-backed metadata and message-file extraction.
- type: unverified
  phase: Phase 2
  what: `TestRealAppleMailAC22BoundedMemoryAndPagination` is top-level green even though adapter chunk planning is still Phase 4.
  why: The current acceptance assertion allows zero chunks and zero buffered messages, so Phase 2 does not claim AC-22 despite the full gated count marking it pass.
  check: Phase 4 should add adapter chunk planning and strengthen or satisfy AC-22 with non-empty bounded chunks.
- type: unverified
  phase: Phase 4
  what: Large-mailbox no-full-load behavior is verified at the chunk planner buffer boundary, while current fixture extraction still materializes `Store.Messages` for acceptance visibility.
  why: The approved scaffold and acceptance harness expose an in-memory `localmail.AppleMailStore`; replacing schema extraction with a streaming database iterator would cross the Phase 4 contract more broadly than needed for AC-18/AC-22.
  check: Phase 6 should decide whether to keep the fixture-level metric proof or add a production iterator metric once the final harness is wired.

## Hard Ejects
