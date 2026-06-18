# Scaffold: Cloud Sync Client

## Module structure
```text
client/internal/cloudsync/
  errors.go      - shared loud scaffold error
  types.go       - coordinator config, request/result, progress, and seam interfaces
  client.go      - top-level coordinator constructor and run/backoff signatures
  transport.go   - canonical communications batch transport signature
  retry.go       - retry policy signature
  verify.go      - response verifier and diagnostic sanitizer signatures

client/tests/acceptance/cloud_sync_client_acceptance_test.go
  wired to client/internal/cloudsync through an acceptance adapter
```

## Public surface (per component)
- `cloudsync.Client`
  - `NewClient(cfg Config) *Client` - constructs the cloud sync coordinator from explicit external boundaries.
  - `Run(ctx context.Context, req RunRequest) (RunResult, error)` - uploads one source-stream run and must only advance durable progress after safe cloud outcomes.
  - `BackoffSchedule(totalAttempts int) ([]time.Duration, error)` - exposes retry delays without sleeping in tests.
- `cloudsync.Config`
  - Fields for API URL, batch sizing, attempt budget, token provider, batch transport, retry policy, watermark store, progress reporter, and diagnostic recorder.
- `cloudsync.TokenProvider`
  - `DeviceToken() (string, error)` - supplies the device bearer token.
- `cloudsync.BatchTransport`
  - `UploadBatch(ctx context.Context, req UploadBatchRequest) (UploadBatchResponse, error)` - sends one bounded batch to the cloud endpoint.
- `cloudsync.RetryPolicy`
  - `IsRetryable(failure BatchFailure) bool` - classifies request-level failures.
  - `BackoffSchedule(totalAttempts int) ([]time.Duration, error)` - returns bounded retry delays.
- `cloudsync.ProgressReporter`
  - `ReportProgress(ctx context.Context, progress Progress) error` - receives sanitized source-stream progress snapshots.
- `cloudsync.DiagnosticRecorder`
  - `RecordDiagnostic(ctx context.Context, value string) error` - receives sanitized diagnostics for app/status surfaces.
- `cloudsync.HTTPTransport`
  - `UploadBatch(ctx context.Context, req UploadBatchRequest) (UploadBatchResponse, error)` - owns the canonical `POST /api/communications:batch` transport boundary.
- `cloudsync.StandardRetryPolicy`
  - `IsRetryable(failure BatchFailure) bool` - retry classifier contract.
  - `BackoffSchedule(totalAttempts int) ([]time.Duration, error)` - backoff schedule contract.
- `cloudsync.Verifier`
  - `VerifyBatch(messages []Message, response UploadBatchResponse) (VerifiedBatch, error)` - validates response shape and classifies item safety before persistence.
- `cloudsync.SanitizeDiagnostic`
  - `SanitizeDiagnostic(value string) string` - removes sensitive message, token, header, and local-path data before exposure.

## Acceptance suite status
- Tests resolving against scaffold: 19/19 AC tests.
- Tests reaching good red: 19/19 AC tests fail on `cloud sync client not implemented` when `CLOUD_SYNC_CLIENT_ACCEPTANCE=1` is set.
- Any test still failing for the wrong reason: none observed.

Verification commands:
```sh
go test ./client/internal/cloudsync ./client/tests/acceptance
CLOUD_SYNC_CLIENT_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestCloudSync
go test ./client/...
```

## Design notes / open interface questions
- The scaffold creates `client/internal/cloudsync` as the phase-owned coordinator seam instead of expanding `client/internal/api.Client` or `client/internal/sync` directly.
- Acceptance wiring now targets `cloudsync.NewClient(...).Run(...)` and `BackoffSchedule(...)`; implementation phases can replace the loud stubs without changing AC test names.
- `RunRequest.ResponseScript` is an acceptance hook for deterministic fake transport outcomes. Production code can ignore it when a real `BatchTransport` is provided.
- Cursor shape is intentionally represented as `watermark.CursorEnvelope` at the coordinator boundary so Apple Mail and iMessage can share the same cloud sync path.
- `StandardRetryPolicy.IsRetryable` currently panics with `ErrNotImplemented` because its signature returns only `bool`; implementation should replace the panic in Phase 2.
- `SanitizeDiagnostic` currently panics with `ErrNotImplemented` because its signature returns only `string`; implementation should replace the panic in Phase 3.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
