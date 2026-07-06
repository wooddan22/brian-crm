# Scaffold: Real Apple Mail Adapter

## Module structure
```text
client/internal/applemail/
  adapter.go         # Phase 1/5 entrypoint methods: probe, scan, discover-and-scan, sync chunk
  errors.go          # Shared loud scaffold error
  types.go           # Public request/result/value contracts
  schema.go          # Phase 1/2 schema detector and extractor contracts
  message_files.go   # Phase 3 local message-file reader contract
  chunks.go          # Phase 4 bounded record chunk planner contract

client/tests/acceptance/real_apple_mail_adapter_acceptance_test.go
  wired to client/internal/applemail through type aliases and the real Adapter surface
```

## Public surface (per component)
- `applemail.Adapter`
  - `NewAdapter(store watermark.Store) Adapter` - creates the production adapter with the durable store used by sync chunk operations.
  - `Probe(ctx context.Context, request ProbeRequest) (ProbeReport, error)` - probes one Mail root for support and scan eligibility without emitting messages or advancing progress.
  - `Scan(ctx context.Context, request ScanRequest) (ScanResult, error)` - reads a supported Mail root into `localmail.AppleMailStore` and returns recoverable source failures without advancing progress.
  - `DiscoverAndScan(ctx context.Context, request DiscoverRequest) (ScanResult, error)` - resolves default/override root selection and scans only the effective root.
  - `RunSyncChunk(ctx context.Context, request SyncChunkRequest) (SyncChunkResult, error)` - applies one cloud chunk outcome to the proposed Apple Mail cursor.
- `applemail.SchemaDetector`
  - `Detect(context.Context, MailRoot) (SchemaReport, error)` - reports runtime schema capabilities for a candidate Mail root.
- `applemail.SchemaExtractor`
  - `ExtractStore(context.Context, ExtractRequest) (localmail.AppleMailStore, error)` - reads supported SQLite metadata into the existing Apple Mail store boundary.
- `applemail.MessageFileReader`
  - `ReadMessageFile(context.Context, MessageFileRequest) (MessageFileResult, error)` - reads local-only body/header content without automation, network fetch, or writes.
- `applemail.ChunkPlanner`
  - `PlanChunks(context.Context, ChunkPlanRequest) (ChunkPlanResult, error)` - creates bounded record chunks and one cursor proposal per chunk.
- Scaffold slots
  - `SonomaDetector`, `SonomaExtractor`, `SequoiaDetector`, `SequoiaExtractor`, `EMLXReader`, and `RecordChunkPlanner` each expose the intended phase seam and currently return `ErrNotImplemented`.

## Acceptance suite status
- Tests resolving against scaffold: 23/23 top-level Real Apple Mail Adapter acceptance tests.
- Tests reaching good red: 23/23 with `REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1`; failures are `ErrNotImplemented` or assertions reached after calling the scaffolded surface.
- Any test still failing for the wrong reason: none observed.
- Verification commands:
  - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/internal/applemail ./client/tests/acceptance` passed with the acceptance gate off.
  - `GOCACHE=/private/tmp/brian-crm-go-build REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1 go test ./client/tests/acceptance -run TestRealAppleMail -count=1` failed at good red against the scaffold.
  - `GOCACHE=/private/tmp/brian-crm-go-build go test ./client/...` passed.

## Design notes / open interface questions
- The production adapter lives in `client/internal/applemail` rather than extending `client/internal/localmail`; this keeps `localmail.AppleMailReader` as the normalization and dedupe authority while the real adapter owns source discovery and store production.
- The acceptance test keeps fixture-only structs local. Public adapter requests stay root-oriented so implementation code does not depend on test fixture shapes.
- `RunSyncChunk` is scaffolded on `applemail.Adapter` even though lower-level Apple Mail sync logic already exists. Phase 5 can either delegate to `client/internal/sync.RunAppleMailSyncChunk` or keep the adapter-level orchestration here after the chunk-to-reader mapping is implemented.
- The scaffold exposes schema detector/extractor contracts without baking SQL query details into comments or helper names.

## Status
[x] Draft  [x] Reviewed  [x] Approved - scaffold complete, suite at good red
