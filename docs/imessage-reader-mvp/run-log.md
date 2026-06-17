# Run Log: iMessage Reader MVP

**Branch:** codex/imessage-reader-mvp
**Started:** 2026-06-17
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/imessage-reader-mvp/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/imessage_reader_mvp_acceptance_test.go` (`[x] Approved - all tests pending/red`)
- Scaffold: `docs/imessage-reader-mvp/scaffold.md` (`[x] Approved`)
- Phase plan: `docs/imessage-reader-mvp/implementation-plan.md` (`[x] Approved`)

## Initial state
- User reviewed and approved the code-scaffolding and architect-implementation-planning artifacts on 2026-06-17.
- Branch deviation: `git switch -c feature/imessage-reader-mvp` failed due local Git ref namespace creation error, so this run continues on `codex/imessage-reader-mvp`.

## Good red verification
- `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/tests/acceptance`: passing with iMessage MVP acceptance skipped by default.
- `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestIMessageAC`: good red; fails only through `iMessage reader scaffold not implemented`, `iMessage sync scaffold not implemented`, or direct assertions reached from those sentinels.
- `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing with iMessage MVP acceptance skipped by default.

## Phase results
- Phase 1 - Source Access, Compatibility, And Read-Only Gate
  - status: COMPLETE
  - tests_added:
    - `client/internal/localmail/imessage_test.go`
  - acceptance_switched_on: AC-1, AC-2, AC-3, AC-21
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(1|2|3|21)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing
    - Previous worker-reported required command `IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestIMessageAC(1|2|3|21)'`: failed because Go regex prefix matching also selected AC10-AC25; resumed with approved anchored selector.
  - acs_closed: AC-1, AC-21
  - partial: AC-2, AC-3, AC-24, AC-25
  - deviations: previous delegated phase command was not regex-anchored, causing out-of-phase acceptance tests to run; resumed verification used the approved anchored selector
  - soft_flags: none
  - commit: Implement iMessage reader Phase 1 gate
- Phase 2 - Global Cursor, Lookback, And Bounded Scan Planner
  - status: COMPLETE
  - tests_added:
    - `client/internal/localmail/imessage_phase2_test.go`
  - acceptance_switched_on: AC-19, AC-20, AC-22
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(19|20|22)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(1|2|3|19|20|21|22)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: sandbox run failed only because `httptest` local port binding was blocked in `client/internal/api` and `client/internal/appshell`; elevated rerun passed
  - acs_closed: AC-19, AC-20
  - partial: AC-22, AC-25
  - deviations: none
  - soft_flags: none
  - commit: Implement iMessage reader Phase 2 planner for AC-19 AC-20 AC-22
- Phase 3 - Core Message Normalization And Safe Skips
  - status: COMPLETE
  - tests_added:
    - `client/internal/localmail/imessage_phase3_test.go`
  - acceptance_switched_on: AC-4, AC-5, AC-8, AC-9, AC-10, AC-11, AC-12, AC-14, AC-17, AC-18
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(4|5|8|9|10|11|12|14|17|18)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(1|2|3|4|5|8|9|10|11|12|14|17|18|19|20|21|22)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: sandbox run failed only because `httptest` local port binding was blocked in `client/internal/api` and `client/internal/appshell`; elevated rerun passed
  - acs_closed: AC-4, AC-5, AC-8, AC-9, AC-10, AC-11, AC-12, AC-14, AC-17, AC-18
  - partial: AC-22, AC-24, AC-25
  - deviations: none
  - soft_flags: 1
  - commit: Implement iMessage reader Phase 3 normalization for AC-4 AC-5 AC-8 AC-12 AC-14 AC-17 AC-18
- Phase 4 - Edit Revisions And Attachment Metadata
  - status: COMPLETE
  - tests_added:
    - `client/internal/localmail/imessage_test.go`
  - acceptance_switched_on: AC-6, AC-7, AC-13, AC-15, AC-16
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(6|7|13|15|16)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(1|2|3|4|5|6|7|8|9|10|11|12|13|14|15|16|17|18|19|20|21|22)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: sandbox run failed only because `httptest` local port binding was blocked in `client/internal/api` and `client/internal/appshell`; elevated rerun was not performed because the phase instruction says the orchestrator will rerun this case with elevated permission
  - acs_closed: AC-6, AC-7, AC-13, AC-15, AC-16
  - partial: AC-24, AC-25
  - deviations: none
  - soft_flags: none
  - commit: Implement iMessage reader Phase 4 edits and attachments for AC-6 AC-7 AC-13 AC-15 AC-16
- Phase 5 - Sync Chunk Outcomes And Global Watermark Safety
  - status: COMPLETE
  - tests_added:
    - `client/internal/sync/imessage_test.go`
  - acceptance_switched_on: AC-23, AC-2, AC-3, AC-19
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/sync`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(2|3|19|23)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(1|2|3|4|5|6|7|8|9|10|11|12|13|14|15|16|17|18|19|20|21|22|23)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/sync ./client/internal/watermark ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing
  - acs_closed: AC-23, AC-2, AC-3
  - partial: AC-24, AC-25
  - deviations: none
  - soft_flags: none
  - commit: Implement iMessage reader Phase 5 sync safety for AC-23 AC-2 AC-3 AC-19
- Phase 6 - Observability, Privacy, And Acceptance Integration
  - status: COMPLETE
  - tests_added:
    - `client/internal/localmail/imessage_phase6_test.go`
    - `client/internal/sync/imessage_test.go`
    - `client/tests/acceptance/imessage_reader_mvp_acceptance_test.go`
  - acceptance_switched_on: AC-22, AC-24, AC-25; full AC suite
  - suite_result:
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/sync`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC(22|24|25)([^0-9]|$)'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/localmail ./client/internal/sync ./client/tests/acceptance`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestIMessageAC'`: passing
    - `env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...`: passing
  - acs_closed: AC-22, AC-24, AC-25; final AC-1 through AC-23 confirmation green
  - partial: none
  - deviations: none
  - soft_flags: none
  - commit: Implement iMessage reader Phase 6 observability privacy for AC-22 AC-24 AC-25

## Soft flags
- type: process-deviation
  phase: setup
  what: Continued on `codex/imessage-reader-mvp` instead of `feature/imessage-reader-mvp`.
  why: Git could not create `feature/imessage-reader-mvp` in this checkout; `codex/imessage-reader-mvp` still provides a dedicated discardable orchestration branch.
  check: Confirm branch naming is acceptable before merge.
- type: interpretation
  phase: Phase 3
  what: Used `local-device:imessage` as the deterministic `source_account` fallback when no source account is available.
  why: The approved scaffold left the exact fallback string as an implementation-phase decision; the value is stable and local-device scoped.
  check: Confirm this fallback label is acceptable for downstream grouping and audit displays.

## Hard ejects
- **Phase 1 - trigger 3/5:** The delegated acceptance command used `-run 'TestIMessageAC(1|2|3|21)'`, which Go treats as a prefix match and therefore selected AC10-AC25 in addition to AC1, AC2, AC3, and AC21.
  - Question for you: Should I resume Phase 1 with the corrected anchored command `-run '^TestIMessageAC(1|2|3|21)([^0-9]|$)'`, or should the approved phase plan/testing instructions be amended first to use anchored AC selection consistently?
  - State when stopped: Phase 1 source access, compatibility, permission, unsupported-schema scan gate, read-only trace, and initial diagnostic sanitizer changes were present but uncommitted. Human approved resuming with the anchored selector; Phase 1 is now complete.
