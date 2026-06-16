# Scaffold: Apple Mail Reader MVP

## Module structure
```text
client/internal/localmail/
  applemail.go        # Phase 1-4 reader contracts, scan types, cursor, metadata, access trace
client/internal/sync/
  applemail.go        # Phase 5 sync chunk / watermark-safe advancement contract
client/tests/acceptance/
  apple_mail_reader_mvp_acceptance_test.go
                     # Acceptance harness wired to exported scaffold types
docs/apple-mail-reader-mvp/
  scaffold.md         # This design note
```

## Public surface (per component)
- `localmail.AppleMailReader`
  - `ProbeCompatibility(ctx context.Context, store AppleMailStore) (AppleMailCompatibilityReport, error)` - reports support/eligibility without scanning or advancing progress.
  - `Scan(ctx context.Context, request AppleMailScanRequest) (AppleMailScanResult, error)` - extracts a deterministic bounded scan result and proposes cursor progress without persisting it.
  - `OpenTrace(ctx context.Context, store AppleMailStore) (AppleMailAccessTrace, error)` - exposes read-only SQLite/message-file access behavior for verification.
- `localmail.AppleMailStore`
  - Fixture/production input describing layout, permission/busy states, mailboxes, records, scan mutations, source error counts, and diagnostic inputs.
- `localmail.AppleMailRecord`
  - Pre-ingestion Apple Mail row/message record used by the reader before conversion to `localmail.Message`.
- `localmail.AppleMailScanRequest`
  - Scan scope: store, optional per-mailbox cursor, mailbox ID, initial lookback, batch size, and account identities.
- `localmail.AppleMailScanResult`
  - Emitted messages, deterministic chunks, cursor proposal, recoverable failure details, diagnostics, scan bounds, buffering metrics, and aggregate metadata.
- `localmail.AppleMailCursor`
  - Per-mailbox cursor with `MailboxID`, `HighestRowID`, `LastSourceTimestamp`, `TieBreakerMessageID`, and compound-cursor marker.
- `localmail.AppleMailCompatibilityReport`
  - Supported/eligible/status/diagnostics result for compatibility probing.
- `localmail.AppleMailAccessTrace`
  - Read-only access verification surface for SQLite and message files.
- `sync.RunAppleMailSyncChunk`
  - `RunAppleMailSyncChunk(ctx context.Context, request AppleMailSyncChunkRequest) (AppleMailSyncChunkResult, error)` - applies cloud item outcomes to the Apple Mail cursor boundary and must reject unsafe advancement.
- `sync.AppleMailSyncChunkRequest`
  - Messages, previous cursor, proposed cursor, and cloud outcome for one upload chunk.
- `sync.AppleMailCloudOutcome`
  - Request-level error and per-item results returned by ingestion.
- `sync.AppleMailSyncChunkResult`
  - Watermark advancement flag and resulting cursor.

## Acceptance suite status
- Tests resolving against scaffold: 23/23 Apple Mail Reader MVP acceptance tests.
- Tests reaching good red (NotImplemented/assertion, not import/compile): 23/23.
- Any test still failing for the wrong reason: none.

Verification commands:
```bash
go test ./client/...
APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'
```

Observed status:
- `go test ./client/...` passes with Apple Mail MVP acceptance skipped by default.
- `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'` fails on `apple mail reader scaffold not implemented` / `apple mail sync scaffold not implemented` sentinels.

## Design notes / open interface questions
- The scaffold keeps fixture inputs as exported reader-boundary structs so acceptance tests can pin behavior without requiring real Apple Mail, Full Disk Access, or cloud calls.
- The pre-MVP `localmail.Scanner` / `AppleMailScanner` path has been removed; top-level sync should use `AppleMailReader` and the Apple Mail sync chunk boundary directly.
- Production Apple Mail filesystem fields are not yet modeled beyond `AppleMailStore.Layout`; Phase 1 implementation should decide whether to extend `AppleMailStore` or introduce a production store adapter behind the same reader methods.
- The deterministic preferred-mailbox rule, attachment metadata shape, account alias source, and exact busy timeout values remain implementation decisions from the approved requirements.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
