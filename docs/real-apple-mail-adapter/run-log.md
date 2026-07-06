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

## Soft Flags
- type: interpretation
  phase: Phase 1
  what: `DiscoverAndScan` returns filename-only fixture records from the selected root so AC-17 can observe override-root selection.
  why: AC-17 asserts selected-root message IDs, but Phase 1 may not implement body/MIME extraction; filename-only IDs prove root selection without parsing message content.
  check: Phase 2/3 should replace this fixture shim with schema-backed metadata and message-file extraction.

## Hard Ejects
