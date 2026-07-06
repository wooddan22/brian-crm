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

## Soft Flags

## Hard Ejects
