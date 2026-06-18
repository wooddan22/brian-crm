# Phase Plan: Cloud Sync Client

## Phase ordering rationale
The feature should be built from the network edge inward to the durable sync boundary. Phase 1 establishes the smallest end-to-end upload facade: token preflight, canonical HTTP request shape, and bounded batching. Phase 2 adds retry classification and unauthorized connection state on top of that stable request seam. Phase 3 isolates response validation and safe/unsafe item classification before any durable cursor movement depends on it. Phase 4 connects the verified outcomes to watermark and quarantine persistence per batch. Phase 5 finishes observable progress, redaction, and app/sync integration so all cross-component criteria are satisfied through the same facade the app will consume.

This order keeps each phase independently testable while avoiding a broad horizontal build of all API, retry, watermark, and UI-facing status code at once. The main ownership seam should be a client-side cloud sync coordinator package that depends on small interfaces for transport, token access, retry scheduling, watermark/quarantine persistence, and progress reporting.

## Phase 1: Authenticated Upload And Batching
- **Seam / boundary:** Cloud sync coordinator upload facade and HTTP transport adapter.
- **Owns (interfaces/components):** New cloud sync run facade for normalized messages; upload request DTOs; configurable batch-size policy with a hard max of 100; device-token preflight; adapter over `client/internal/api.Client` or a small `BatchTransport` interface; acceptance harness wiring for request recording.
- **Phase-scoped tests (written in Stage 5):** Unit tests for batch chunking at default, lower configured size, zero/negative config fallback, and hard max clamping; transport-adapter tests for `POST /api/communications:batch`, JSON body shape, bearer auth, and missing-token short-circuit; acceptance bodies for AC-1 through AC-4 and the preflight portion of AC-2.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (partial - progress/state refined in Phase 5), AC-3 (full), AC-4 (full), AC-16 (partial - initial attempted/state fields only), AC-19 (partial - token omission from preflight errors).
- **Context-fit note:** Working set is limited to `client/internal/api`, the new cloud sync facade, auth token-store behavior, and AC-1 through AC-4 acceptance cases. This is a small transport/batching slice and fits comfortably in the early context band.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 through AC-4 enabled and existing acceptance tests still skipped or pending.

## Phase 2: Retry Policy And Request-Level Failure State
- **Seam / boundary:** Retry/backoff scheduler and request-level failure classifier around the Phase 1 transport.
- **Owns (interfaces/components):** `RetryPolicy` with 3 total attempts; fakeable sleeper/clock or delay recorder; retryable classification for transport errors, timeouts, `408`, `429`, and `5xx`; non-retryable classification for missing token, `400`, `401`, `403`, `413`, and malformed request-level responses; unauthorized connection state and user-action-required flag.
- **Phase-scoped tests (written in Stage 5):** Unit tests for retryable and non-retryable status tables; payload fingerprint preservation across retries; retry budget exhaustion after 3 attempts; deterministic backoff bounds and jitter without sleeping; acceptance bodies for AC-5, AC-6, AC-7, AC-8, and AC-17.
- **Acceptance criteria satisfied:** AC-5 (full), AC-6 (partial - durable watermark unchanged reinforced in Phase 4), AC-7 (partial - durable watermark unchanged reinforced in Phase 4), AC-8 (partial - app-facing state completed in Phase 5), AC-16 (partial - retry/error counts), AC-17 (full), AC-18 (partial - resend-over-skip policy begins by avoiding advancement on uncertain request outcomes), AC-19 (partial - sanitized retry/request errors).
- **Context-fit note:** This phase reads only the Phase 1 facade, retry policy code, request classifier tests, and AC-5 through AC-8 plus AC-17. It avoids result validation and persistence, so the working set remains narrow.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 through AC-8 and AC-17 enabled, prior ACs still passing.

## Phase 3: Response Verification And Safe Outcome Classification
- **Seam / boundary:** Successful-response validator and item outcome classifier, independent of durable watermark writes.
- **Owns (interfaces/components):** Response parser/validator for `200 OK`; correlation and count checks; known-status enforcement; safe item classifier for `created`, `duplicate`, and quarantine-eligible `invalid`; unsafe classifier for `error`, unknown status, missing result, duplicate correlation, extra result, malformed JSON, and protocol-invalid success; diagnostic sanitizer used by validation failures.
- **Phase-scoped tests (written in Stage 5):** Table tests for valid ordered/correlated responses; duplicate and created classification; malformed JSON, unknown status, duplicate correlation, missing result, and extra result failures; sanitizer tests covering message bodies, bearer tokens, pairing codes, raw headers, and private local paths; acceptance bodies for AC-9, AC-11, AC-14, AC-18, and AC-19 where no durable quarantine is needed.
- **Acceptance criteria satisfied:** AC-9 (partial - durable advancement completed in Phase 4), AC-10 (partial - invalid quarantine completed in Phase 4), AC-11 (partial - durable resend state completed in Phase 4), AC-12 (partial - sanitized quarantine payload prepared, persistence completed in Phase 4), AC-14 (partial - protocol failure classification and redaction complete, durable no-advance reinforced in Phase 4), AC-16 (partial - item counters and last error fields), AC-18 (partial), AC-19 (partial - shared sanitizer established).
- **Context-fit note:** The phase is a pure validation/classification slice. Required reading is the acceptance response fixtures, `client/internal/api.UploadResult`, sanitizer code, and the new verifier tests, leaving ample room for implementation reasoning.
- **Leaves system green:** Yes - `go test ./client/...` with Phase 1 and 2 ACs plus verifier-focused portions enabled; watermark-dependent assertions remain pending until Phase 4.

## Phase 4: Watermark, Quarantine, And Per-Batch Advancement
- **Seam / boundary:** Durable watermark/quarantine adapter connecting verified cloud outcomes to `client/internal/watermark.Store`.
- **Owns (interfaces/components):** Stream cursor adapter from normalized messages to `watermark.SourceStream` and `CursorEnvelope`; per-batch `AdvanceAfterBatch` calls; quarantine persistence for invalid results before cursor advancement; failed-quarantine handling; pending resend range reporting; multi-batch advancement that commits each safe batch before later batches run.
- **Phase-scoped tests (written in Stage 5):** Unit/component tests for `created` and `duplicate` advancement; invalid-with-quarantine advancement; invalid-without-quarantine no advancement; unsafe item no advancement with full attempted range pending; malformed success no advancement; batch 1 durable advancement with batch 2 retry exhaustion; acceptance bodies for AC-9 through AC-15 and AC-18.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-9 (full), AC-10 (full), AC-11 (full), AC-12 (full), AC-13 (full), AC-14 (full), AC-15 (full), AC-18 (full), AC-16 (partial - durable counters surfaced, final reporting completed in Phase 5), AC-19 (partial - quarantine diagnostics sanitized).
- **Context-fit note:** This phase reads the existing watermark store contract, the Phase 3 verifier output, and AC-9 through AC-15/AC-18 acceptance cases. It deliberately avoids app UI/presenter work, keeping the durable-state slice bounded.
- **Leaves system green:** Yes - `go test ./client/...` with AC-1 through AC-15, AC-17, and AC-18 enabled and passing.

## Phase 5: Progress, Redaction, And App/Sync Integration
- **Seam / boundary:** Observable sync-run status consumed by the app shell and existing local sync orchestration.
- **Owns (interfaces/components):** Progress snapshot model for run/source-stream state; final sanitized diagnostic surfaces; integration from existing `client/internal/sync` source runs to the cloud sync coordinator; connection state propagation for unauthorized/not-paired; app-facing status hooks without adding out-of-scope UI; final acceptance harness mapping to production interfaces.
- **Phase-scoped tests (written in Stage 5):** Progress aggregation tests for attempted, created, duplicate, invalid, quarantined, error, retried batch, state, source stream, and last error; redaction tests across progress, diagnostics, quarantine, auth, protocol, and retry surfaces; sync integration tests confirming per-batch cloud client use without local extraction changes; acceptance bodies for AC-16 and AC-19 plus final full-suite run.
- **Acceptance criteria satisfied:** AC-2 (full), AC-8 (full), AC-16 (full), AC-19 (full), plus final confirmation for AC-1 through AC-15, AC-17, and AC-18.
- **Context-fit note:** The phase consumes the already-built coordinator and focuses on observable status/integration files: app shell/presenter boundaries only as needed, `client/internal/sync`, and the AC-16/AC-19 tests. Because core upload, retry, validation, and watermark logic are complete, the remaining working set stays within the early band.
- **Leaves system green:** Yes - full `go test ./client/...` with all Cloud Sync Client acceptance tests enabled and passing.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|-----------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1 (partial), Phase 5 | Phase 5 |
| AC-3 | Phase 1 | Phase 1 |
| AC-4 | Phase 1 | Phase 1 |
| AC-5 | Phase 2 | Phase 2 |
| AC-6 | Phase 2 (partial), Phase 4 | Phase 4 |
| AC-7 | Phase 2 (partial), Phase 4 | Phase 4 |
| AC-8 | Phase 2 (partial), Phase 5 | Phase 5 |
| AC-9 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-10 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-11 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-12 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-13 | Phase 4 | Phase 4 |
| AC-14 | Phase 3 (partial), Phase 4 | Phase 4 |
| AC-15 | Phase 4 | Phase 4 |
| AC-16 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 5 | Phase 5 |
| AC-17 | Phase 2 | Phase 2 |
| AC-18 | Phase 2 (partial), Phase 3 (partial), Phase 4 | Phase 4 |
| AC-19 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 4 (partial), Phase 5 | Phase 5 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
