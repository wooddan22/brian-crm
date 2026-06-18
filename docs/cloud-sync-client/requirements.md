# Feature: Cloud Sync Client

## Summary
The Cloud Sync Client reliably pushes normalized local Apple Mail and iMessage messages from the Wails sync app to the cloud ingestion API. It handles device authentication, bounded batching, retry/backoff, duplicate-safe replay, partial batch outcomes, progress reporting, and watermark-safe sync advancement.

## Users
- Wails sync app: starts sync runs, displays progress, and surfaces connection/upload status.
- Local sync engine: scans source streams, submits normalized messages, and advances watermarks only after safe cloud outcomes.
- Ingestion API: receives authenticated batches and returns ordered per-item results.

## Requirements
- The client must send device bearer auth headers on every upload request.
- The client must upload to `POST /api/communications:batch`.
- The client must send normalized local message payloads that match the ingestion API contract and omit server-controlled fields.
- The default batch size must be 100 messages, matching the ingestion API maximum.
- The batch size must be configurable downward for tests and future tuning, but the client must never send more than 100 messages per request.
- The client must retry retryable batch failures per HTTP batch, not per individual message.
- Retryable failures are transport errors, timeouts, `408`, `429`, and `5xx`.
- Non-retryable failures are missing token, `401`, `403`, malformed requests, request body or batch-size errors, protocol-invalid `200 OK` responses, and item-level `invalid`.
- The retry budget must be 3 total attempts per batch with exponential backoff starting around 1 second, capped around 10 seconds, with jitter.
- Retried batches must resend the same payload and rely on ingestion API idempotency to turn already-created messages into `duplicate` results.
- The client must validate successful responses before using them for watermark advancement.
- A valid batch response must contain exactly one result per submitted message, in request order or with unambiguous correlation, using known statuses only.
- `created` and `duplicate` results are safe for watermark advancement.
- `invalid` results are safe for watermark advancement only after the item has been durably quarantined with sanitized diagnostics.
- `error`, unknown status, missing result, duplicate correlation ID, timeout, request-level failure, or malformed response must be unsafe and must not advance the watermark for that attempted range.
- The sync engine must advance watermarks after each successfully verified safe batch, only to that batch's proposed cursor.
- If a later batch fails, earlier successfully advanced batch progress must remain durable.
- On `401` or `403`, the client must stop retrying immediately, mark the connection unauthorized, leave watermarks unchanged for the current batch, and require user action before uploads resume.
- The client must report progress per sync run and source stream.
- Progress reporting must include counts for `attempted`, `created`, `duplicate`, `invalid`, `quarantined`, `error`, `retried_batches`, current state, and sanitized last error.
- Progress and diagnostics must not expose message bodies, bearer tokens, pairing codes, raw headers, or local private paths.

## Acceptance Criteria

### AC-1: Authenticated Upload
- Given the app has a saved cloud API URL and device token
- When the sync client uploads a batch of normalized messages
- Then it posts to `POST /api/communications:batch` with `Authorization: Bearer <device token>`

### AC-2: Missing Token Stops Before Request
- Given no device token is available
- When an upload is requested
- Then the client sends no HTTP request, reports an unauthorized or not-paired state, and leaves watermarks unchanged

### AC-3: Batch Size Limit
- Given more than 100 messages are ready for upload
- When the sync client prepares upload requests
- Then it splits them into batches of at most 100 messages

### AC-4: Configurable Lower Batch Size
- Given the client is configured with a batch size lower than 100
- When it uploads messages
- Then it uses that lower size for chunking without exceeding the ingestion API maximum

### AC-5: Retry Retryable Batch Failure
- Given a batch upload fails with a transport error, timeout, `408`, `429`, or `5xx`
- When retry budget remains
- Then the client retries the same batch payload with exponential backoff and jitter

### AC-6: Retry Budget Exhausted
- Given a retryable batch failure continues through 3 total attempts
- When the final attempt fails
- Then the sync run fails, progress records the sanitized error and retry count, and the current batch watermark is not advanced

### AC-7: Non-Retryable Request Failure
- Given the API returns a non-retryable request-level response such as `400`, `401`, `403`, or `413`
- When the batch upload completes
- Then the client does not retry that batch and does not advance the current batch watermark

### AC-8: Unauthorized Upload
- Given the API returns `401` or `403`
- When the client handles the response
- Then it marks the connection unauthorized, stops upload retries immediately, leaves watermarks unchanged, and requires user action before uploads resume

### AC-9: Duplicate Replay Is Safe
- Given a previous attempt may have created some messages but failed before local progress was saved
- When the same batch is retried or resent in a later run
- Then `duplicate` item results are treated as safe success states for watermark advancement

### AC-10: Partial Success With Safe Items
- Given every submitted item in a batch returns `created`, `duplicate`, or durably quarantined `invalid`
- When the client verifies the batch result
- Then it advances the source stream watermark to that batch's proposed cursor

### AC-11: Partial Success With Unsafe Item
- Given one item in a batch returns `error`, an unknown status, or has no matching result
- When the client evaluates watermark advancement
- Then it leaves the watermark unchanged for that attempted batch range and reports the unsafe outcome

### AC-12: Invalid Item Quarantine
- Given an item returns `invalid` with validation diagnostics
- When the client can persist a quarantine record with sanitized diagnostics for that source item
- Then the invalid item may be skipped for cursor advancement

### AC-13: Invalid Item Without Quarantine
- Given an item returns `invalid` but quarantine persistence fails
- When the client evaluates watermark advancement
- Then the invalid item is treated as unsafe and the batch watermark is not advanced

### AC-14: Malformed Success Response
- Given the API returns `200 OK` with malformed JSON, unknown statuses, duplicate result correlation IDs, missing results, or extra results
- When the client validates the response
- Then it treats the batch as unsafe, fails the sync run with a sanitized protocol error, and does not advance the watermark

### AC-15: Per-Batch Watermark Advancement
- Given a source stream uploads multiple batches in one sync run
- When batch 1 is verified safe and batch 2 later fails
- Then the watermark remains advanced through batch 1 only, and batch 2 is retried on a later run

### AC-16: Progress Reporting
- Given a sync run uploads one or more batches
- When progress is reported
- Then it includes source stream, current state, attempted count, created count, duplicate count, invalid count, quarantined count, error count, retried batch count, and sanitized last error

## Non-Functional Criteria

### AC-17: Backoff Bound
- Given retryable failures occur
- When the client schedules retries
- Then it uses exponential backoff starting around 1 second, capped around 10 seconds, with jitter

### AC-18: Data Integrity
- Given upload results are uncertain or unsafe
- When the client records sync progress
- Then it prefers resending later over skipping any message that has not been proven created, duplicate, or quarantined invalid

### AC-19: Diagnostic Redaction
- Given upload, validation, auth, or protocol errors are reported
- When diagnostics are stored or shown
- Then they do not include message bodies, bearer tokens, pairing codes, raw headers, or local private paths

## Edge Cases & Constraints
- Depends on the ingestion API contract for endpoint shape, max batch size, idempotency, and ordered per-item results.
- Depends on local watermark semantics for per-source-stream cursor advancement and quarantine storage.
- Request-level failures never prove item-level persistence.
- A `200 OK` response is not safe until result count, correlation, and statuses are validated.
- Watermark safety takes priority over maximizing progress during partial failures.
- Duplicate sends are acceptable and expected during retries or crash recovery.

## Decisions & Assumptions
- Decision: retry only transport/timeouts plus `408`, `429`, and `5xx`.
- Decision: treat auth/config/schema/request-limit failures as non-retryable.
- Decision: use 100 messages as the default and maximum batch size.
- Decision: retry per batch by resending the same payload.
- Decision: retry budget is 3 total attempts with capped exponential backoff and jitter.
- Decision: report progress using run/source-stream counters and sanitized status fields.
- Decision: malformed successful responses are unsafe protocol errors.
- Decision: `401` and `403` require user action before uploads resume.
- Decision: advance watermarks after each safe batch, not only at end of source-stream run.
- Assumption: ingestion API idempotency returns `duplicate` for already-created source messages.
- Assumption: local watermark store can durably quarantine invalid items before cursor advancement.

## Out of Scope
- Local database extraction.
- Backend AI processing.
- Dashboard UI.
- Ingestion API server implementation.
- Wails visual design beyond consuming progress/status data.
- Local reader parsing, source normalization, and database permission handling.

## Open / Deferred Questions
- Exact Go type names and package boundaries for the retrying uploader and progress reporter.
- Exact persisted schema for progress history if existing sync metadata is insufficient.
- Whether future settings should expose batch size or retry budget to users; for now they are implementation configuration only.

## Status
[x] Draft  [x] Reviewed  [x] Approved
