# Phase 2: Ingestion DTOs, Validation, And Timestamps

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-02.md`

## Goal
Define the ingestion item contract and implement item-level validation plus timestamp resolution. This phase does not persist records or resolve conversations.

## Scope
- Request/result DTOs needed by service and HTTP layers.
- Required field validation.
- Forbidden client-controlled field validation.
- Supported source system, source kind, and direction validation.
- Per-item size limits.
- Timestamp confidence and warning generation.
- User default timezone input for timestamp resolution.

## Files

### New Files
- `server/internal/ingestion/validation.go` - Validation constants and functions.
- `server/internal/ingestion/timestamps.go` - Timestamp resolver.
- `server/internal/ingestion/validation_test.go` - Validation tests.
- `server/internal/ingestion/timestamps_test.go` - Timestamp tests.

### Modified Files
- `server/internal/ingestion/types.go` - Expand DTOs as tests require.
- `server/internal/domain/models.go` - Add domain enums/types for timestamp confidence, source kind, direction, and user default timezone.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs:
  - `server/internal/ingestion/validation.go` -> constants `MaxBatchMessages`, `MaxBodyTextBytes`, `MaxBodyHTMLBytes`, `MaxRawHeadersBytes`; function `ValidateMessage(raw RawMessage) []ValidationError`.
  - `server/internal/ingestion/timestamps.go` -> `TimestampInput`, `ResolvedTimestamp`, `Clock`, and `ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error)`.
  - `server/internal/domain/models.go` -> enum/type declarations needed for compilation.
- Stub functions may return not-implemented errors or empty values only.
- Do not add validation or timestamp business logic during bootstrap.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test ./server/internal/ingestion
```
- Expected red signal: assertion mismatch or explicit not-implemented error for forbidden fields, size limits, source enums, or timestamp precedence.
- If failure is import/module missing, stop and correct scaffold only.

## Required Validation Tests
- Forbidden fields produce item-level validation errors with `field`, `code`, and `message`:
  - `user_id`
  - `organization_id`
  - `deal_id`
  - `conversation_id`
  - server IDs such as `id` and `communication_id`
  - `processing_status`
  - AI/classification fields
- Missing `client_message_id` is invalid.
- Missing `source_system`, `source_account`, or `source_message_id` is invalid.
- Unsupported `source_system` is invalid; accepted values are `apple_mail` and `imessage`.
- Invalid `source_kind` is invalid.
- Invalid `direction` is invalid.
- Oversized `body_text`, `body_html`, and raw headers are item-level invalid.
- Validation errors are deterministic and stable enough for client logging.

## Required Timestamp Tests
- Exact RFC 3339 timestamp with timezone:
  - Stores UTC canonical `occurred_at`.
  - Preserves source timestamp metadata.
  - Sets `timestamp_confidence = exact`.
  - Emits no warning.
- Ambiguous timestamp without timezone:
  - Uses per-message timezone first.
  - Uses batch timezone second.
  - Uses user default timezone third.
  - Uses explicit server fallback timezone last.
  - Sets `timestamp_confidence = timezone_inferred`.
  - Emits a timestamp warning.
- Missing source timestamp:
  - Uses injectable clock fallback.
  - Sets `timestamp_confidence = server_fallback`.
  - Emits a timestamp warning.
- Invalid IANA timezone:
  - Falls through to the next configured timezone source where possible.
  - Produces deterministic error or warning behavior if no fallback can resolve.

## Implementation Notes
- Keep raw JSON inspection available so forbidden fields can be detected even if they are not part of the accepted DTO.
- Count size limits in bytes, not runes.
- Use Go's `time` package and IANA locations through `time.LoadLocation`.
- Store canonical times in UTC.
- Keep timestamp resolver independent from persistence.

## Phase Tests and Exit Criteria
- [ ] `go test ./server/internal/ingestion` passes for validation and timestamp tests.
- [ ] Validation rejects forbidden fields and required-field omissions.
- [ ] Item-size violations are item-level invalid, not request-level errors.
- [ ] Timestamp warnings are emitted only when confidence is not `exact`.
- [ ] Ambiguous timestamps are accepted when a timezone source or fallback exists.

## Handoff Notes
Phase 5 will call these validators and timestamp resolver from the batch service. Phase 4 will persist the resolved timestamp fields.
