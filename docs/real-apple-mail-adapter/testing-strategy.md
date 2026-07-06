# Acceptance Suite: Real Apple Mail Adapter

## Artifact Metadata
- Feature Directory: `docs/real-apple-mail-adapter/`
- Source Requirements: `docs/real-apple-mail-adapter/requirements.md`
- Output File: `docs/real-apple-mail-adapter/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/real_apple_mail_adapter_acceptance_test.go`

## Source
- Requirements Document: `docs/real-apple-mail-adapter/requirements.md`
- Codebase Fit: the suite follows the existing Go acceptance-test pattern in `client/tests/acceptance`, gated by an environment variable so tests are real, compiled, and pending until scaffolded. It treats the adapter as a black-box producer of `localmail.AppleMailStore`, then uses the existing `localmail.AppleMailReader` and Apple Mail sync chunk boundary where the criteria require normalized messages or durable watermark behavior.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Fixture roots: synthetic Mail roots under `t.TempDir()` with version folders, SQLite placeholder files, sidecars, and `.emlx` message files. Scaffolding should replace the pending harness with a production adapter boundary that reads real fixture SQLite layouts.
- Adapter contract: `Probe`, `Scan`, and `DiscoverAndScan` populate `localmail.AppleMailStore`, `AppleMailMailbox`, and `AppleMailRecord` without exposing internals.
- Reader/sync contract: `localmail.AppleMailReader.Scan` proves adapter-populated records normalize into `localmail.Message`; `sync.RunAppleMailSyncChunk` proves safe/unsafe cloud outcomes advance or preserve durable progress correctly.
- Pending gate: `REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE=1` enables the suite after scaffolding. With the gate unset, every test is skipped as `pending: Real Apple Mail Adapter not yet implemented`.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Supported layout discovery | `TestRealAppleMailAC1SupportedLayoutDiscovery` | behavior + parameterized fixture |
| AC-2 | Unsupported layout recovery | `TestRealAppleMailAC2UnsupportedLayoutRecovery` | negative + recoverable failure |
| AC-3 | Runtime schema selection | `TestRealAppleMailAC3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames` | behavior + negative + parameterized |
| AC-4 | Read-only source access | `TestRealAppleMailAC4ReadOnlySourceAccess` | security + non-functional |
| AC-5 | Real adapter fixture scan | `TestRealAppleMailAC5RealAdapterFixtureScan` | cross-component behavior |
| AC-6 | Message identity preservation | `TestRealAppleMailAC6MessageIdentityPreservation` | behavior |
| AC-7 | Stable source account fallback | `TestRealAppleMailAC7StableSourceAccountFallback` | behavior + privacy |
| AC-8 | Source message ID selection | `TestRealAppleMailAC8SourceMessageIDSelection` | behavior |
| AC-9 | Threading header preservation | `TestRealAppleMailAC9ThreadingHeaderPreservation` | behavior + negative + parameterized |
| AC-10 | Body extraction priority | `TestRealAppleMailAC10BodyExtractionPriority` | behavior |
| AC-11 | HTML body fallback | `TestRealAppleMailAC11HTMLBodyFallback` | cross-component behavior |
| AC-12 | Mailbox appearance preservation | `TestRealAppleMailAC12MailboxAppearancePreservation` | behavior |
| AC-13 | Default mailbox scope | `TestRealAppleMailAC13DefaultMailboxScope` | filtering |
| AC-14 | Message-local failure handling | `TestRealAppleMailAC14MessageLocalFailureHandling` | negative + cursor behavior |
| AC-15 | Systemic failure handling | `TestRealAppleMailAC15SystemicFailureHandling` | negative + parameterized |
| AC-16 | Strict local operation | `TestRealAppleMailAC16StrictLocalOperation` | security + negative |
| AC-17 | Root override for fixtures | `TestRealAppleMailAC17RootOverrideForFixtures` | behavior |
| AC-18 | Per-chunk cursor proposals | `TestRealAppleMailAC18PerChunkCursorProposals` | pagination + cursor behavior |
| AC-19 | Safe watermark advancement | `TestRealAppleMailAC19SafeWatermarkAdvancement` | non-functional + sync behavior |
| AC-20 | Unsafe outcome does not advance | `TestRealAppleMailAC20UnsafeOutcomeDoesNotAdvance` | non-functional + negative |
| AC-21 | Privacy-safe diagnostics | `TestRealAppleMailAC21PrivacySafeDiagnostics` | security |
| AC-22 | Bounded memory and pagination | `TestRealAppleMailAC22BoundedMemoryAndPagination` | non-functional + pagination |
| AC-23 | No source file modification | `TestRealAppleMailAC23NoSourceFileModification` | non-functional + security |

## Coverage Notes
- ACs with parameterized tests: AC-1, AC-3, AC-9, AC-15, AC-19, AC-20.
- Cross-component ACs: AC-5, AC-11, AC-18, AC-19, AC-20. These will depend on adapter, reader normalization, chunking, and watermark/sync boundaries.
- Security-sensitive ACs: AC-4, AC-7, AC-16, AC-21, AC-23.
- Pagination/cursor ACs: AC-14, AC-18, AC-19, AC-20, AC-22.
- Gaps or risks: exact Sonoma/Sequoia SQLite schemas and detector names still need the architecture/scaffolding stage to pin concrete fixture files. The current suite deliberately asserts observable capability selection and output contracts rather than private SQL queries or extractor functions.

## Representative Test Sample
```go
func TestRealAppleMailAC3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	tests := []struct {
		name       string
		folders    []string
		capability string
		want       string
		supported  bool
	}{
		{name: "sonoma schema in sequoia folder", folders: []string{"V10"}, capability: "macos14-sonoma", want: "macos14-sonoma", supported: true},
		{name: "sequoia schema in sonoma folder", folders: []string{"V9"}, capability: "macos15-sequoia", want: "macos15-sequoia", supported: true},
		{name: "future folder without capabilities", folders: []string{"V11"}, capability: "unknown-future", want: "", supported: false},
	}
	// Test body asserts support comes from runtime schema capabilities, not folder names.
}
```

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
