# Run Log: Cloud Sync Client

**Branch:** codex/cloud-sync-client-development
**Started:** 2026-06-18
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/cloud-sync-client/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/cloud_sync_client_acceptance_test.go`
- Testing strategy: `docs/cloud-sync-client/testing-strategy.md` (`[x] Approved - all tests pending/red`)
- Scaffold: `docs/cloud-sync-client/scaffold.md` (`[x] Approved - scaffold complete, suite at good red`)
- Phase plan: `docs/cloud-sync-client/implementation-plan.md` (`[x] Approved`)

## Initial state
- User stated scaffolding is finished and requested phase orchestration.
- Confirmed default tests:
  - `go test ./client/internal/cloudsync ./client/tests/acceptance`: passing
- Confirmed good red:
  - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestCloudSync`: failing only through `cloud sync client not implemented` scaffold paths.
- Branch deviation:
  - Requested skill branch `feature/cloud-sync-client` could not be created because Git could not create the `feature/*` namespace in this checkout.
  - Created and continued on `codex/cloud-sync-client-development`, matching the app branch convention and preserving a dedicated discardable branch.

## Phase results
- Phase 1 - Authenticated Upload And Batching
  - status: complete
  - closed: AC-1, AC-3, AC-4
  - partial: AC-2 preflight; AC-16 initial attempted/state fields; AC-19 token omission from missing-token preflight
  - verification:
    - `go test ./client/internal/cloudsync`: passing
    - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestCloudSyncAC[1-4]($|[^0-9])'`: passing
    - `go test ./client/internal/cloudsync ./client/tests/acceptance`: passing
    - `go test ./client/...`: passing
- Phase 2 - Retry Policy And Request-Level Failure State
  - status: complete
  - closed: AC-5, AC-17
  - partial: AC-6 retry budget/run watermark unchanged; AC-7 non-retryable request failure/run watermark unchanged; AC-8 unauthorized request state; AC-16 retry/error counts; AC-19 sanitized request/retry errors
  - verification:
    - `go test ./client/internal/cloudsync`: passing
    - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestCloudSyncAC([1-8]|17)($|[^0-9])'`: passing
    - `go test ./client/...`: passing
- Phase 3 - Response Verification And Safe Outcome Classification
  - status: complete
  - closed: none
  - partial: AC-9 duplicate classification and in-memory proposed cursor exposure; AC-10 invalid quarantine-eligible classification with prepared quarantine record; AC-11 unsafe outcome classification/no run cursor advancement; AC-12 sanitized quarantine payload prepared; AC-14 protocol failure classification and redaction; AC-18 full attempted range retained for resend on unsafe outcome; AC-19 shared verifier/protocol sanitizer
  - note: AC-10 and AC-12 acceptance assertions pass through prepared run results only; durable quarantine and cursor persistence remain Phase 4.
  - verification:
    - `go test ./client/internal/cloudsync`: passing
    - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestCloudSyncAC([1-9]|1[0124]|17|18|19)($|[^0-9])'`: passing
    - `go test ./client/...`: passing
- Phase 4 - Watermark, Quarantine, And Per-Batch Advancement
  - status: complete
  - closed: AC-6, AC-7, AC-9, AC-10, AC-11, AC-12, AC-13, AC-14, AC-15, AC-18
  - partial: AC-16 durable counters surfaced; AC-19 quarantine diagnostics sanitized
  - verification:
    - `go test ./client/internal/cloudsync`: passing
    - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestCloudSyncAC([1-9]|1[0-5]|17|18|19)($|[^0-9])'`: passing
    - `go test ./client/...`: passing
- Phase 5 - Progress, Redaction, And App/Sync Integration
  - status: complete
  - closed: AC-2, AC-8, AC-16, AC-19; final confirmation AC-1 through AC-15, AC-17, AC-18
  - partial: none
  - verification:
    - `go test ./client/internal/cloudsync`: passing
    - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestCloudSync`: passing
    - `go test ./client/...`: passing

## Soft flags
- type: process-deviation
  phase: setup
  what: Continued on `codex/cloud-sync-client-development` instead of `feature/cloud-sync-client`.
  why: Creating `feature/cloud-sync-client` failed before implementation; `codex/cloud-sync-client-development` was created successfully as a dedicated feature branch.
  check: Confirm branch naming is acceptable before merge.
- type: interface-fix
  phase: Phase 1 - Authenticated Upload And Batching
  what: Added `HTTPClient *http.Client` to the local `cloudsync.HTTPTransport` seam.
  why: The adapter needed an injectable HTTP client so Phase 1 could verify canonical request shape with `httptest` without external network I/O.
  check: Confirm this local transport seam remains acceptable when production wiring is added.
- type: interpretation
  phase: Phase 5 - Progress, Redaction, And App/Sync Integration
  what: The opt-in Apple Mail `sync.RunWithContext` cloudsync path rejects scans over 100 messages until per-message cursor proposals are available.
  why: The existing reader exposes only a final scan cursor, and Phase 5 explicitly excluded local reader extraction changes; rejecting oversized opt-in runs avoids unsafe per-batch advancement.
  check: Decide whether a future reader phase should expose per-message or per-chunk cursor proposals for large Apple Mail cloudsync runs.

## Hard ejects

## Stage 6 integration verification
- Full Cloud Sync acceptance:
  - `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestCloudSync -count=1`: passing
- Full client suite:
  - `go test ./client/... -count=1`: failed inside the default sandbox because existing and new `httptest` tests could not bind local listener ports.
  - `go test ./client/... -count=1` with local test server binding allowed: passing
- Exploratory checks:
  - `go test ./client/internal/cloudsync -run 'Test(SanitizeDiagnosticRedactsPhase5Surfaces|RunReportsProgressSnapshotsAndSanitizedDiagnostics|RunInvalidWithoutQuarantineDoesNotAdvance|RunMalformedSuccessDoesNotAdvance)' -count=1`: passing
- Handoff overview:
  - `docs/cloud-sync-client/handoff-overview.md`
