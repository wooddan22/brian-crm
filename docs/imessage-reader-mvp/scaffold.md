# Scaffold: iMessage Reader MVP

## Module structure
```text
client/internal/localmail/
  imessage.go        # Reader contracts, fixture/record types, cursor, metadata, access trace
client/internal/sync/
  imessage.go        # Sync chunk / watermark-safe advancement contract
client/tests/acceptance/
  imessage_reader_mvp_acceptance_test.go
                     # Acceptance harness wired to exported scaffold types
docs/imessage-reader-mvp/
  scaffold.md        # This design note
```

## Public surface (per component)
- `localmail.IMessageReader`
  - `ProbeCompatibility(ctx context.Context, store IMessageStore) (IMessageCompatibilityReport, error)` - reports Messages schema support and scan eligibility without extracting rows or advancing progress.
  - `Scan(ctx context.Context, request IMessageScanRequest) (IMessageScanResult, error)` - returns one bounded scan result, emitted communications, proposed cursor progress, diagnostics, and metadata without persisting progress.
  - `OpenTrace(ctx context.Context, store IMessageStore) (IMessageAccessTrace, error)` - exposes read-only `chat.db` access behavior for verification.
- `localmail.IMessageStore`
  - Fixture/production input describing layout, clock, permission state, missing schema parts, source rows, source error counts, and diagnostic inputs.
- `localmail.IMessageRecord`
  - Pre-ingestion Messages row plus joined chat, handle, edit marker, and attachment fields.
- `localmail.IMessageAttachment`
  - Source attachment fields before projection; `LocalPath` and `BinaryContents` are explicitly source-only and must not be emitted.
- `localmail.IMessageScanRequest`
  - Scan scope: store, optional global cursor, first-run lookback, batch size, and source account hint.
- `localmail.IMessageScanResult`
  - Emitted communications, deterministic chunks, cursor proposal, recoverable failure details, diagnostics, bounded-scan metrics, and aggregate metadata.
- `localmail.IMessageCommunication`
  - Normalized iMessage payload with source identity, account, chat id, participant handles, direction, timestamp, body text, and lightweight attachment metadata.
- `localmail.IMessageCursor`
  - Global Messages cursor with highest `message.ROWID`, last source timestamp, and GUID/revision tie breaker.
- `sync.RunIMessageSyncChunk`
  - `RunIMessageSyncChunk(ctx context.Context, request IMessageSyncChunkRequest) (IMessageSyncChunkResult, error)` - applies cloud item outcomes to the iMessage cursor boundary and must reject unsafe advancement.
- `sync.IMessageSourceStream`
  - Maps the global iMessage source stream to the durable local watermark stream key.

## Acceptance suite status
- Tests resolving against scaffold: 25/25 iMessage Reader MVP acceptance tests.
- Tests reaching good red (not implemented/assertion, not import/compile): 25/25.
- Any test still failing for the wrong reason: none.

Verification commands:
```bash
env GOCACHE=/private/tmp/brian-crm-go-build go test ./client/tests/acceptance
env GOCACHE=/private/tmp/brian-crm-go-build IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestIMessageAC
```

Observed status:
- `go test ./client/tests/acceptance` passes with iMessage MVP acceptance skipped by default.
- `IMESSAGE_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestIMessageAC` fails on `iMessage reader scaffold not implemented` / `iMessage sync scaffold not implemented` sentinels or direct assertions reached after those sentinels.

## Design notes / open interface questions
- No iMessage implementation plan file existed before this scaffold, so the module boundaries follow the approved requirements and acceptance matrix while mirroring the existing Apple Mail reader/sync seams.
- `IMessageCommunication` is separate from the existing email-oriented `localmail.Message` so the attachment metadata contract is explicit and does not broaden Apple Mail payloads.
- The scaffold models fixture rows directly. Production filesystem fields for `~/Library/Messages/chat.db` can be added to `IMessageStore` or supplied through an adapter without changing the reader method signatures.
- The exact supported `chat.db` fixture names, reliable edit marker source fields, attachment metadata JSON shape, and deterministic `source_account` fallback format remain implementation-phase decisions.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
