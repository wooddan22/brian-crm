# Handoff: Cloud Sync Client

**Branch:** codex/cloud-sync-client-development   **Date:** 2026-06-18
**Overall status:** Completed with flags to review

## Read this first
- Branch naming deviated from the phase-orchestration template: `feature/cloud-sync-client` could not be created in this checkout, so the work landed on `codex/cloud-sync-client-development`. This was accepted by the user on 2026-06-18.
- `cloudsync.HTTPTransport` now has an injectable `HTTPClient *http.Client` seam so transport tests can use `httptest` and production code can still default to `http.DefaultClient`.
- The opt-in Apple Mail `sync.RunWithContext` cloud-sync path rejects scans over 100 messages until the reader can provide per-message or per-chunk cursor proposals. This avoids unsafe per-batch cursor advancement from a single final scan cursor.
- Full uncached `go test ./client/... -count=1` requires permission to bind local `httptest` ports in this environment. It passed after escalation.

## Acceptance Criteria Status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Authenticated upload | Verified | `TestCloudSyncAC1AuthenticatedUpload` green |
| AC-2 | Missing token stops before request | Verified | `TestCloudSyncAC2MissingTokenStopsBeforeRequest`; Phase 5 unauthorized progress tests |
| AC-3 | Batch size limit | Verified | `TestCloudSyncAC3BatchSizeLimit`; Phase 1 chunking tests |
| AC-4 | Configurable lower batch size | Verified | `TestCloudSyncAC4ConfigurableLowerBatchSize`; Phase 1 chunking tests |
| AC-5 | Retry retryable batch failure | Verified | `TestCloudSyncAC5RetryRetryableBatchFailure`; Phase 2 retry tests |
| AC-6 | Retry budget exhausted | Verified | `TestCloudSyncAC6RetryBudgetExhausted`; Phase 4 no-advance tests |
| AC-7 | Non-retryable request failure | Verified | `TestCloudSyncAC7NonRetryableRequestFailure`; Phase 2 classifier tests |
| AC-8 | Unauthorized upload | Verified | `TestCloudSyncAC8UnauthorizedUpload`; Phase 5 unauthorized reporter tests |
| AC-9 | Duplicate replay is safe | Verified | `TestCloudSyncAC9DuplicateReplayIsSafe`; Phase 4 advancement tests |
| AC-10 | Partial success with safe items | Verified | `TestCloudSyncAC10PartialSuccessWithSafeItems`; invalid quarantine advancement tests |
| AC-11 | Partial success with unsafe item | Verified | `TestCloudSyncAC11PartialSuccessWithUnsafeItem`; unsafe pending-range tests |
| AC-12 | Invalid item quarantine | Verified | `TestCloudSyncAC12InvalidItemQuarantine`; sanitizer/quarantine tests |
| AC-13 | Invalid item without quarantine | Verified | `TestCloudSyncAC13InvalidItemWithoutQuarantine`; quarantine-failure tests |
| AC-14 | Malformed success response | Verified | `TestCloudSyncAC14MalformedSuccessResponse`; verifier protocol tests |
| AC-15 | Per-batch watermark advancement | Verified | `TestCloudSyncAC15PerBatchWatermarkAdvancement`; Phase 4 multi-batch test |
| AC-16 | Progress reporting | Verified | `TestCloudSyncAC16ProgressReporting`; Phase 5 progress reporter tests |
| AC-17 | Backoff bound | Verified | `TestCloudSyncAC17BackoffBound`; deterministic backoff tests |
| AC-18 | Data integrity | Verified | `TestCloudSyncAC18DataIntegrityPrefersResendOverSkip`; unsafe resend-range tests |
| AC-19 | Diagnostic redaction | Verified | `TestCloudSyncAC19DiagnosticRedaction`; Phase 5 redaction surface tests |

## Per-Phase Log
### Phase 1: Authenticated Upload And Batching - Complete
- Built: coordinator upload facade, canonical HTTP transport, device-token preflight, batch size cap and lower config.
- Tests added: `client/internal/cloudsync/client_phase1_test.go`.
- Suite after phase: AC-1 through AC-4 passing; `go test ./client/...` passing.
- ACs closed: AC-1, AC-3, AC-4.
- Deviations from plan: none.
- Commit: `28a662a`.

### Phase 2: Retry Policy And Request-Level Failure State - Complete
- Built: retry classifier, bounded deterministic backoff, retry budget, unauthorized state.
- Tests added: `client/internal/cloudsync/retry_phase2_test.go`.
- Suite after phase: AC-1 through AC-8 and AC-17 passing; `go test ./client/...` passing.
- ACs closed: AC-5, AC-17.
- Deviations from plan: none.
- Commit: `044aa9c`.

### Phase 3: Response Verification And Safe Outcome Classification - Complete
- Built: response verifier, item safety classifier, protocol error handling, shared sanitizer.
- Tests added: `client/internal/cloudsync/verify_phase3_test.go`.
- Suite after phase: verifier-focused ACs passing; durable state remained Phase 4.
- ACs closed: none fully in this phase; AC-9, AC-10, AC-11, AC-12, AC-14, AC-18, AC-19 advanced.
- Deviations from plan: none.
- Commit: `5cc3037`.

### Phase 4: Watermark, Quarantine, And Per-Batch Advancement - Complete
- Built: durable batch advancement through `watermark.Store`, invalid quarantine handling, pending resend range tracking, multi-batch preservation.
- Tests added: `client/internal/cloudsync/client_phase4_test.go`.
- Suite after phase: AC-1 through AC-15, AC-17, AC-18, and AC-19 passing; `go test ./client/...` passing.
- ACs closed: AC-6, AC-7, AC-9, AC-10, AC-11, AC-12, AC-13, AC-14, AC-15, AC-18.
- Deviations from plan: none.
- Commit: `7cd1953`; run-log checkpoint `1472baf`.

### Phase 5: Progress, Redaction, And App/Sync Integration - Complete
- Built: progress reporter snapshots, diagnostic recorder surfaces, final redaction hardening, opt-in Apple Mail sync to cloud-sync coordinator.
- Tests added: `client/internal/cloudsync/client_phase5_test.go`; `TestRunUsesCloudSyncClientWhenConfigured` in `client/internal/sync/run_test.go`.
- Suite after phase: 19/19 Cloud Sync acceptance tests passing; `go test ./client/...` passing.
- ACs closed: AC-2, AC-8, AC-16, AC-19, with final confirmation of AC-1 through AC-15, AC-17, AC-18.
- Deviations from plan: opt-in Apple Mail cloud-sync integration rejects scans over 100 messages until cursor proposals are available per batch.
- Commit: `88384f5`.

## Stage 6 Verification
- Full Cloud Sync acceptance: `CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestCloudSync -count=1` passed.
- Full client suite: `go test ./client/... -count=1` passed after local `httptest` port binding was allowed.
- Targeted exploratory checks: `go test ./client/internal/cloudsync -run 'Test(SanitizeDiagnosticRedactsPhase5Surfaces|RunReportsProgressSnapshotsAndSanitizedDiagnostics|RunInvalidWithoutQuarantineDoesNotAdvance|RunMalformedSuccessDoesNotAdvance)' -count=1` passed.
- Cross-phase checks: AC-10, AC-12, AC-15, AC-16, AC-18, and AC-19 are green through combined upload, retry, verification, durable watermark, quarantine, progress, and redaction behavior.

## Hard Ejects
- None.

## Soft Flags
- **process-deviation - setup:** Branch is `codex/cloud-sync-client-development` instead of `feature/cloud-sync-client`; accepted by the user on 2026-06-18.
- **interface-fix - Phase 1:** Added injectable `HTTPClient` to `HTTPTransport`.
- **interpretation - Phase 5:** Apple Mail cloud-sync integration rejects oversized scans until per-message or per-chunk cursor proposals exist.

## Not Verified
- Real cloud ingestion API behavior is mocked by fake/scripted transports and `httptest`; no external cloud service was called.
- Real Wails UI rendering of progress is out of scope; the reporter/diagnostic interfaces are verified.
- Large Apple Mail cloud-sync runs over 100 messages need a future reader cursor proposal design before being enabled.

## Full Suite Result
- 19/19 Cloud Sync acceptance tests passing.
- `go test ./client/... -count=1` passing with local test server binding allowed.
- Determinism note: no flaky Cloud Sync tests observed.

## Open Questions / Follow-Ups
- Decide whether a future Apple Mail reader phase should expose per-message or per-chunk cursor proposals so opt-in cloud sync can safely handle scans over 100 messages.

## Sign-Off
[x] All ACs verified  [x] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
