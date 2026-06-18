# Acceptance Suite: Cloud Sync Client

## Artifact Metadata
- Feature Directory: `docs/cloud-sync-client/`
- Source Requirements: `docs/cloud-sync-client/requirements.md`
- Output File: `docs/cloud-sync-client/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/cloud_sync_client_acceptance_test.go`

## Source
- Requirements Document: `docs/cloud-sync-client/requirements.md`
- Codebase Context: The client already has local readers, an API client with `POST /api/communications:batch`, an app shell/token boundary, and a local watermark store. This feature adds the retrying, batch-aware sync client behavior that coordinates those boundaries.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- HTTP behavior: request recording through a future cloud-sync harness backed by `httptest` or a fake transport.
- Retry behavior: fake clock/scheduler so exponential backoff and jitter are deterministic enough to assert bounds without sleeping.
- Watermark/quarantine behavior: local watermark-store boundary or an acceptance fake that exposes only durable cursor, quarantine, and resend decisions.
- Progress behavior: app/sync progress snapshots asserted as observable run/source-stream state.
- External dependencies: Cloud ingestion API is mocked; real Apple Mail, iMessage, Cognito, Wails UI, and backend persistence are not called.

## Testing Strategy Summary
The suite treats Cloud Sync Client as a black-box coordinator between normalized local messages, device-authenticated ingestion, retry policy, response validation, progress reporting, quarantine, and watermark advancement. Tests assert request shape, chunking, retry eligibility, retry budget, unauthorized handling, duplicate-safe replay, safe and unsafe item outcomes, malformed protocol responses, per-batch cursor durability, resend-over-skip integrity, and diagnostic redaction. Every test is pending by default through `CLOUD_SYNC_CLIENT_ACCEPTANCE`; code scaffolding should replace the placeholder harness with the real uploader/sync facade without renaming AC-tagged tests.

---

## Test Cases

### Test: Authenticated Upload
- **Maps to AC:** AC-1
- **Type:** Client Acceptance + HTTP
- **Description:** Verifies upload requests use the canonical communications batch endpoint and device bearer auth.
- **Given:** A saved API URL, device token, and one normalized message.
- **When:** The cloud sync client uploads the batch.
- **Then:** It sends exactly one `POST /api/communications:batch` request with `Authorization: Bearer <device token>`.
- **Meaningful Red Signal:** Request is missing, uses the wrong route/method, or omits bearer auth.

### Test: Missing Token Stops Before Request
- **Maps to AC:** AC-2
- **Type:** Client Acceptance + Negative
- **Description:** Verifies missing local device credentials stop upload before network I/O.
- **Given:** No device token is available and a cursor exists.
- **When:** Upload is requested.
- **Then:** No HTTP request is sent, connection state is unauthorized/not paired, and the watermark remains unchanged.
- **Meaningful Red Signal:** Any network request is made or the current batch cursor advances.

### Test: Batch Size Limit
- **Maps to AC:** AC-3
- **Type:** Client Acceptance + Boundary
- **Description:** Verifies default chunking never exceeds the ingestion API max of 100 messages.
- **Given:** 205 messages are ready.
- **When:** The client prepares upload requests.
- **Then:** Request batch sizes are `100`, `100`, and `5`.
- **Meaningful Red Signal:** Any request contains more than 100 messages.

### Test: Configurable Lower Batch Size
- **Maps to AC:** AC-4
- **Type:** Client Acceptance + Boundary
- **Description:** Verifies test/tuning configuration can lower chunk size while preserving the 100-message cap.
- **Given:** Batch size is configured to `37`.
- **When:** 90 messages upload.
- **Then:** Request batch sizes are `37`, `37`, and `16`, and none exceed 100.
- **Meaningful Red Signal:** The configured lower size is ignored or the API max is exceeded.

### Test: Retry Retryable Batch Failure
- **Maps to AC:** AC-5
- **Type:** Client Acceptance + Parameterized
- **Description:** Verifies retryable failures retry the same batch payload.
- **Given:** Transport error, timeout, `408`, `429`, or `5xx` occurs and retry budget remains.
- **When:** The client handles the failure.
- **Then:** It retries once in the tested scenario, preserves payload fingerprint, records one retried batch, and schedules a positive backoff.
- **Meaningful Red Signal:** Retryable failures are not retried, or retries mutate payloads.

### Test: Retry Budget Exhausted
- **Maps to AC:** AC-6
- **Type:** Client Acceptance + Failure
- **Description:** Verifies three total attempts is the retry budget.
- **Given:** A retryable failure continues for all attempts.
- **When:** The final attempt fails.
- **Then:** The run fails, progress records sanitized error and retry count, and the batch watermark remains unchanged.
- **Meaningful Red Signal:** A fourth attempt occurs or the cursor advances after uncertainty.

### Test: Non-Retryable Request Failure
- **Maps to AC:** AC-7
- **Type:** Client Acceptance + Negative
- **Description:** Verifies request-level non-retryable statuses do not retry or advance.
- **Given:** The API returns `400`, `401`, `403`, or `413`.
- **When:** The client completes the request.
- **Then:** It makes only one request and leaves the current batch watermark unchanged.
- **Meaningful Red Signal:** Non-retryable failures consume retry attempts or advance progress.

### Test: Unauthorized Upload
- **Maps to AC:** AC-8
- **Type:** Client Acceptance + Auth
- **Description:** Verifies auth failures stop retries and require user action.
- **Given:** The API returns `401` or `403`.
- **When:** The client handles the response.
- **Then:** It marks connection unauthorized, stops upload retries immediately, leaves watermark unchanged, and sets a user-action-required state.
- **Meaningful Red Signal:** The client retries unauthorized requests or resumes uploads without user action.

### Test: Duplicate Replay Is Safe
- **Maps to AC:** AC-9
- **Type:** Client Acceptance + Crash Recovery
- **Description:** Verifies replayed messages returning `duplicate` are safe outcomes.
- **Given:** A later run resends a batch that may already have been created.
- **When:** The API returns `duplicate` for all items.
- **Then:** The watermark advances to the proposed batch cursor and duplicate counts are recorded.
- **Meaningful Red Signal:** Duplicate results block advancement or are treated as errors.

### Test: Partial Success With Safe Items
- **Maps to AC:** AC-10
- **Type:** Client Acceptance + Watermark
- **Description:** Verifies mixed safe item statuses advance after invalid items are durably quarantined.
- **Given:** A batch returns `created`, `duplicate`, and `invalid`.
- **When:** The invalid item is quarantined with sanitized diagnostics.
- **Then:** The source-stream watermark advances to the batch cursor and progress counts each safe outcome.
- **Meaningful Red Signal:** Quarantined invalid items either block safe advancement or advance without being recorded.

### Test: Partial Success With Unsafe Item
- **Maps to AC:** AC-11
- **Type:** Client Acceptance + Negative
- **Description:** Verifies unsafe item outcomes block the attempted batch range.
- **Given:** A batch contains an `error`, unknown status, or missing result.
- **When:** Watermark advancement is evaluated.
- **Then:** The watermark remains unchanged for the attempted batch and progress reports the unsafe outcome.
- **Meaningful Red Signal:** Any unsafe item is skipped without being proven safe.

### Test: Invalid Item Quarantine
- **Maps to AC:** AC-12
- **Type:** Client Acceptance + Security
- **Description:** Verifies invalid item diagnostics are sanitized before durable quarantine.
- **Given:** An item returns `invalid` with diagnostics containing sensitive-looking material.
- **When:** Quarantine persistence succeeds.
- **Then:** The item may be skipped for advancement, one quarantine exists, and diagnostics are redacted.
- **Meaningful Red Signal:** Cursor advances before quarantine or quarantine leaks local/private data.

### Test: Invalid Item Without Quarantine
- **Maps to AC:** AC-13
- **Type:** Client Acceptance + Failure
- **Description:** Verifies failed quarantine makes invalid items unsafe.
- **Given:** An item returns `invalid` and quarantine persistence fails.
- **When:** Advancement is evaluated.
- **Then:** The invalid item is treated as unsafe and the watermark remains unchanged.
- **Meaningful Red Signal:** Invalid items advance without durable quarantine.

### Test: Malformed Success Response
- **Maps to AC:** AC-14
- **Type:** Client Acceptance + Protocol Negative
- **Description:** Verifies `200 OK` is not trusted until response shape and correlation are valid.
- **Given:** `200 OK` contains malformed JSON, unknown status, duplicate correlation ID, missing result, or extra result.
- **When:** The client validates the response.
- **Then:** It fails the run with a sanitized protocol error and does not advance the watermark.
- **Meaningful Red Signal:** Malformed success responses are treated as safe.

### Test: Per-Batch Watermark Advancement
- **Maps to AC:** AC-15
- **Type:** Client Acceptance + Multi-Batch
- **Description:** Verifies earlier safe batch progress stays durable when a later batch fails.
- **Given:** One source stream uploads multiple batches.
- **When:** Batch 1 is safe and batch 2 exhausts retries.
- **Then:** The watermark remains advanced through batch 1 only, so batch 2 is retried later.
- **Meaningful Red Signal:** Progress waits until end-of-run or skips the failed later batch.

### Test: Progress Reporting
- **Maps to AC:** AC-16
- **Type:** Client Acceptance + Observability
- **Description:** Verifies per-run/source-stream progress includes all required counters and sanitized last error.
- **Given:** Upload includes a retried batch with created, duplicate, and invalid/quarantined outcomes.
- **When:** Progress is reported.
- **Then:** It includes source stream, state, attempted, created, duplicate, invalid, quarantined, error, retried batch count, and redacted last error.
- **Meaningful Red Signal:** Required counters are absent or diagnostics leak sensitive content.

### Test: Backoff Bound
- **Maps to AC:** AC-17
- **Type:** Non-Functional + Timing
- **Description:** Verifies retry delays are exponential, jittered, and bounded.
- **Given:** Retryable failures occur.
- **When:** The retry schedule is computed.
- **Then:** The first delay is around 1 second, later delay increases, no delay exceeds roughly 10 seconds, and values are jittered.
- **Meaningful Red Signal:** Delays are unbounded, immediate, fixed without jitter, or sleep-based in tests.

### Test: Data Integrity Prefers Resend Over Skip
- **Maps to AC:** AC-18
- **Type:** Non-Functional + Data Integrity
- **Description:** Verifies uncertain outcomes keep the full attempted range pending for resend.
- **Given:** One item is safe but another item in the same attempted batch is unsafe.
- **When:** Progress is recorded.
- **Then:** The watermark remains unchanged and the full attempted range remains pending for a later resend.
- **Meaningful Red Signal:** The client advances past an uncertain message.

### Test: Diagnostic Redaction
- **Maps to AC:** AC-19
- **Type:** Non-Functional + Security
- **Description:** Verifies errors and diagnostics never expose sensitive message, auth, header, or local path content.
- **Given:** Upload/protocol errors include message body, bearer token, pairing code, raw header, and private path strings.
- **When:** Diagnostics are stored or shown.
- **Then:** None of those raw values appear on progress or diagnostic surfaces.
- **Meaningful Red Signal:** Any forbidden sensitive string appears in status, errors, logs, or quarantine diagnostics.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Authenticated Upload | `TestCloudSyncAC1AuthenticatedUpload` | behavior + HTTP |
| AC-2 | Missing Token Stops Before Request | `TestCloudSyncAC2MissingTokenStopsBeforeRequest` | negative + auth |
| AC-3 | Batch Size Limit | `TestCloudSyncAC3BatchSizeLimit` | boundary |
| AC-4 | Configurable Lower Batch Size | `TestCloudSyncAC4ConfigurableLowerBatchSize` | boundary |
| AC-5 | Retry Retryable Batch Failure | `TestCloudSyncAC5RetryRetryableBatchFailure` | retry + parameterized |
| AC-6 | Retry Budget Exhausted | `TestCloudSyncAC6RetryBudgetExhausted` | retry + failure |
| AC-7 | Non-Retryable Request Failure | `TestCloudSyncAC7NonRetryableRequestFailure` | negative + request failure |
| AC-8 | Unauthorized Upload | `TestCloudSyncAC8UnauthorizedUpload` | auth + state |
| AC-9 | Duplicate Replay Is Safe | `TestCloudSyncAC9DuplicateReplayIsSafe` | replay + idempotency |
| AC-10 | Partial Success With Safe Items | `TestCloudSyncAC10PartialSuccessWithSafeItems` | watermark + quarantine |
| AC-11 | Partial Success With Unsafe Item | `TestCloudSyncAC11PartialSuccessWithUnsafeItem` | negative + watermark |
| AC-12 | Invalid Item Quarantine | `TestCloudSyncAC12InvalidItemQuarantine` | quarantine + security |
| AC-13 | Invalid Item Without Quarantine | `TestCloudSyncAC13InvalidItemWithoutQuarantine` | failure + watermark |
| AC-14 | Malformed Success Response | `TestCloudSyncAC14MalformedSuccessResponse` | protocol negative |
| AC-15 | Per-Batch Watermark Advancement | `TestCloudSyncAC15PerBatchWatermarkAdvancement` | multi-batch + persistence |
| AC-16 | Progress Reporting | `TestCloudSyncAC16ProgressReporting` | observability |
| AC-17 | Backoff Bound | `TestCloudSyncAC17BackoffBound` | non-functional + retry timing |
| AC-18 | Data Integrity | `TestCloudSyncAC18DataIntegrityPrefersResendOverSkip` | non-functional + data integrity |
| AC-19 | Diagnostic Redaction | `TestCloudSyncAC19DiagnosticRedaction` | non-functional + security |

## Coverage Notes
- ACs with parameterized tests: AC-5 retryable failure classes, AC-7 non-retryable request statuses, AC-11 unsafe item classes, AC-14 malformed success response variants.
- Cross-component ACs: AC-2, AC-8, AC-10, AC-12, AC-13, AC-15, AC-16, AC-18, AC-19 because they require uploader, progress, watermark, quarantine, and app connection state boundaries.
- Security-sensitive ACs: AC-1 device bearer handling, AC-12 quarantine diagnostics, AC-16 progress errors, AC-19 global diagnostic redaction.
- Non-functional ACs: AC-17 backoff bound, AC-18 resend-over-skip data integrity, AC-19 redaction.
- Gaps or risks: exact production facade names are deferred, so the pending test file uses a placeholder acceptance harness. Code scaffolding should wire that harness to real interfaces while preserving AC-tagged test names and observable assertions.

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
