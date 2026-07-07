# Acceptance Suite: Desktop Apple Mail Manual Sync

## Artifact Metadata
- Feature Directory: `docs/desktop-apple-mail-manual-sync/`
- Source Requirements: `docs/desktop-apple-mail-manual-sync/requirements.md`
- Output File: `docs/desktop-apple-mail-manual-sync/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/desktop_apple_mail_manual_sync_acceptance_test.go`

## Source
- Requirements Document: `docs/desktop-apple-mail-manual-sync/requirements.md`
- Codebase Fit: the suite follows the existing Go acceptance-test pattern in `client/tests/acceptance`, gated by an environment variable so tests are real, compiled, and pending until scaffolded. It models the desktop Manual Sync action as a black-box scenario and asserts observable outcomes: readiness blocking, scan/upload behavior, cloud response handling, watermark movement, progress snapshots, persisted history, and sanitized diagnostics.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- Pending gate: `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1` enables the suite after scaffolding. With the gate unset, every test is skipped as `pending: Desktop Apple Mail Manual Sync not yet implemented`.
- Harness contract: scaffolding should replace the pending local harness with a production-facing manual sync boundary that can drive the desktop Manual Sync action and report observable outcomes without asserting private helper calls. AC-4 is the explicit exception because the requirement names production source-runner wiring through `syncengine.NewAppleMailSourceAdapter`.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Manual Sync starts real Apple Mail sync | `TestDesktopAppleMailManualSyncAC1ManualSyncStartsRealAppleMailSync` | behavior + cross-component |
| AC-2 | Readiness gates block before local work | `TestDesktopAppleMailManualSyncAC2ReadinessGatesBlockBeforeLocalWork` | behavior + negative + parameterized |
| AC-3 | Apple Mail access failure recovery | `TestDesktopAppleMailManualSyncAC3AppleMailAccessFailureRecovery` | negative + recovery + diagnostics |
| AC-4 | Production source runner wiring | `TestDesktopAppleMailManualSyncAC4ProductionSourceRunnerWiring` | production wiring contract |
| AC-5 | All eligible Apple Mail content | `TestDesktopAppleMailManualSyncAC5AllEligibleAppleMailContent` | behavior + filtering |
| AC-6 | Isolated stream failure allows partial progress | `TestDesktopAppleMailManualSyncAC6IsolatedStreamFailureAllowsPartialProgress` | failure isolation |
| AC-7 | Unauthorized cloud response stops run | `TestDesktopAppleMailManualSyncAC7UnauthorizedCloudResponseStopsRun` | negative + parameterized |
| AC-8 | Transient cloud retry | `TestDesktopAppleMailManualSyncAC8TransientCloudRetry` | retry behavior + parameterized |
| AC-9 | Per-chunk watermark advancement | `TestDesktopAppleMailManualSyncAC9PerChunkWatermarkAdvancement` | durable progress |
| AC-10 | Unsafe chunk preserves retryable work | `TestDesktopAppleMailManualSyncAC10UnsafeChunkPreservesRetryableWork` | negative + parameterized |
| AC-11 | No new messages is success | `TestDesktopAppleMailManualSyncAC11NoNewMessagesIsSuccess` | no-op behavior |
| AC-12 | Live progress | `TestDesktopAppleMailManualSyncAC12LiveProgress` | UI-visible progress |
| AC-13 | Prevent overlapping manual runs | `TestDesktopAppleMailManualSyncAC13PreventOverlappingManualRuns` | concurrency guard |
| AC-14 | Persisted run history | `TestDesktopAppleMailManualSyncAC14PersistedRunHistory` | persistence + diagnostics |
| AC-15 | Batch limit | `TestDesktopAppleMailManualSyncAC15BatchLimit` | non-functional + boundary |
| AC-16 | Streaming and memory bound | `TestDesktopAppleMailManualSyncAC16StreamingAndMemoryBound` | non-functional |
| AC-17 | Progress after each batch | `TestDesktopAppleMailManualSyncAC17ProgressAfterEachBatch` | progress + batch behavior |
| AC-18 | Sanitized diagnostics | `TestDesktopAppleMailManualSyncAC18SanitizedDiagnostics` | privacy/security |
| AC-19 | Context cancellation safety | `TestDesktopAppleMailManualSyncAC19ContextCancellationSafety` | cancellation + data integrity |

## Coverage Notes
- ACs with parameterized tests: AC-2, AC-3, AC-7, AC-8, AC-10.
- Cross-component ACs: AC-1, AC-4, AC-6, AC-7, AC-8, AC-9, AC-10, AC-14, AC-17, AC-19. These depend on desktop app action handling, source access gates, sync engine orchestration, Apple Mail adapter output, cloud sync upload semantics, and durable watermark storage.
- Non-functional ACs: AC-15, AC-16, AC-17, AC-18, AC-19.
- Privacy-sensitive ACs: AC-3, AC-12, AC-14, AC-17, AC-18.
- Gaps or risks: the exact scaffold boundary does not exist yet, so the pending harness is intentionally local to the acceptance file. The next stage should expose a production-facing acceptance harness that drives Manual Sync from the desktop app boundary and returns only observable state.

## Representative Test Sample
```go
func TestDesktopAppleMailManualSyncAC2ReadinessGatesBlockBeforeLocalWork(t *testing.T) {
	requireDesktopAppleMailManualSyncAcceptance(t)

	tests := []struct {
		name     string
		scenario desktopManualSyncScenario
		blocker  desktopManualSyncBlocker
	}{
		{name: "missing API URL", blocker: desktopManualSyncBlockerMissingAPIURL},
		{name: "active run", blocker: desktopManualSyncBlockerActiveRun},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.scenario.InitialWatermark = "cursor-123"
			tt.scenario.ManualSyncClicked = true
			outcome := mustRunDesktopAppleMailManualSync(t, tt.scenario)

			if outcome.LocalScanStarted || len(outcome.UploadRequests) != 0 {
				t.Fatalf("want blocked before local work")
			}
			if !slices.Contains(outcome.Blockers, tt.blocker) {
				t.Fatalf("Blockers = %#v, missing %q", outcome.Blockers, tt.blocker)
			}
			if outcome.FinalWatermark != "cursor-123" {
				t.Fatalf("FinalWatermark = %q, want unchanged cursor-123", outcome.FinalWatermark)
			}
		})
	}
}
```

## Status
[x] Draft  [x] Reviewed  [x] Approved - all tests pending/red
