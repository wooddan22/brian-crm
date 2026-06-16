# Run Log: Local Watermark Store

**Branch:** local-watermark-store
**Started:** 2026-06-16
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/local-watermark-store/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/local_watermark_store_acceptance_test.go`
- Scaffold: `docs/local-watermark-store/scaffold.md`
- Phase plan: `docs/local-watermark-store/implementation-plan.md` (`[x] Approved`)

## Initial state
- User stated scaffolding is finished and requested agentic coding.
- Scaffold document still has unchecked Reviewed/Approved boxes, but records 17/17 acceptance tests resolving and reaching good red.
- Confirmed good red on 2026-06-16:
  - `go test ./client/internal/watermark` passed with no test files.
  - `go test ./client/tests/acceptance` passed with Local Watermark Store acceptance tests skipped by default.
  - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance` failed only through `local watermark store not implemented` scaffold paths.
- Branch deviation: `git switch -c feature/local-watermark-store` failed due local Git ref namespace creation error, so this run continues on the existing dedicated `local-watermark-store` branch.

## Phase results
- Phase 1 - Stream Cursor Domain And Durable Persistence
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
  - acceptance_switched_on: AC-1, AC-2, AC-3, AC-4, AC-5
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC[1-5]($|[^0-9])'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-1, AC-2, AC-3, AC-4, AC-5
  - partial: AC-15 cursor durability via component reopen test; AC-17 recoverable validation errors
  - deviations: none
  - soft_flags: none
- Phase 2 - Batch Advancement And Quarantine Transaction
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
  - acceptance_switched_on: AC-6, AC-7, AC-8; AC-9 duplicate replay partial
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC[1-9]($|[^0-9])'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-6, AC-7, AC-8
  - partial: AC-9 duplicate advancement; AC-16 cursor/quarantine atomicity via component rollback tests; AC-17 quarantine diagnostics sanitization
  - deviations: implemented only the minimal cursor/quarantine portion of `LoadStreamStatus` needed for AC-8 visibility; metadata status remains Phase 3
  - soft_flags: 1 boundary interpretation recorded below
- Phase 3 - Sync Run Metadata And Diagnostic Status
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
  - acceptance_switched_on: AC-10, AC-16; AC-17 partial
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC(10|16|17|[1-9])($|[^0-9])'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-10, AC-16
  - partial: AC-15 metadata/quarantine durability via component reopen coverage; AC-17 metadata/quarantine diagnostics
  - deviations: none
  - soft_flags: 1 acceptance fixture coverage flag recorded below
- Phase 4 - Per-Stream Concurrency Controls
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
  - acceptance_switched_on: AC-11, AC-12
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC(11|12|10|16|17|[1-9])($|[^0-9])'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-11, AC-12
  - reinforced: AC-7, AC-16 stale/unsafe attempts preserve durable cursor
  - deviations: none
  - soft_flags: none
- Phase 5 - Debug Reset And Full Purge
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
  - acceptance_switched_on: AC-13, AC-14
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC(13|14|11|12|10|16|17|[1-9])($|[^0-9])'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-13, AC-14
  - reinforced: AC-2 full source-stream scoping for reset and purge
  - deviations: none
  - soft_flags: none
- Phase 6 - Restart Durability And Acceptance Harness Integration
  - status: COMPLETE
  - tests_added:
    - `client/internal/watermark/store_test.go`
      - `TestRestartReopensSameDataDirectoryAndPreservesFullStreamStatus`
      - `TestDuplicateReplayAfterRestartAdvancesAndSurvivesSecondReopen`
      - `TestDiagnosticsRemainRedactedAfterRestartAcrossStatusSurfaces`
  - acceptance_switched_on: AC-9, AC-15, AC-17; all Local Watermark Store ACs final enabled
  - suite_result:
    - `go test ./client/internal/watermark`: passing
    - `LOCAL_WATERMARK_STORE_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'`: passing
    - `go test ./client/...`: passing with Local Watermark Store acceptance tests skipped by default
  - acs_closed: AC-9, AC-15, AC-17
  - final_confirmation: AC-1 through AC-16
  - deviations: none
  - soft_flags: none

## Soft flags
- type: process-deviation
  phase: setup
  what: Treated the user's "scaffolding finished" request as approval to proceed despite stale scaffold status checkboxes.
  why: Requirements and phase plan are approved, scaffold reports good red, and the suite was independently confirmed good red.
  check: Confirm `docs/local-watermark-store/scaffold.md` status should be marked reviewed/approved.
- type: process-deviation
  phase: setup
  what: Continued on `local-watermark-store` instead of creating `feature/local-watermark-store`.
  why: The existing branch is dedicated to this feature and Git could not create the requested `feature/*` ref namespace in this checkout.
  check: Confirm branch naming is acceptable before merge.
- type: interpretation
  phase: Phase 2 - Batch Advancement And Quarantine Transaction
  what: Implemented minimal `LoadStreamStatus` cursor and quarantine loading so AC-8 can observe persisted quarantines.
  why: The Phase 2 boundary note explicitly allows this for AC-8 while deferring full metadata/diagnostic repository semantics to Phase 3.
  check: Ensure Phase 3 extends `LoadStreamStatus` metadata and diagnostics without replacing the Phase 2 cursor/quarantine behavior.
- type: overfitting
  phase: Phase 3 - Sync Run Metadata And Diagnostic Status
  what: AC-16 acceptance fixture reaches rollback through existing incomplete-quarantine validation instead of the injected metadata-write failure path.
  why: The approved acceptance test still passes without proving metadata transaction participation; Phase 3 added a package-level injected-failure test with complete cursor, quarantine, and metadata payloads.
  check: Consider strengthening `TestAC16BatchStateWritesAreAtomicAcrossCursorQuarantineAndMetadata` in a later acceptance-suite revision so it requires the injected write failure path.

## Hard ejects
