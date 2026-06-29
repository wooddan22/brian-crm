# Acceptance Suite: Full Disk Access + Error UX

## Artifact Metadata
- Feature Directory: `docs/full-disk-access-error-ux/`
- Source Requirements: `docs/full-disk-access-error-ux/requirements.md`
- Output File: `docs/full-disk-access-error-ux/testing-strategy.md`
- Pending Test File: `client/tests/acceptance/full_disk_access_error_ux_acceptance_test.go`

## Source
- Requirements Document: `docs/full-disk-access-error-ux/requirements.md`
- Codebase Context: The client already has Apple Mail and iMessage reader boundaries, local app shell/settings/state, sync orchestration, support diagnostics, and Wails-facing view model concepts. This feature adds per-source access status, evidence-based permission UX, pre-sync gates, recovery actions, sanitized diagnostics, and persistence for access-check summaries.

## Testing Stack
- Client acceptance tests: Go standard `testing` package under `client/tests/acceptance`.
- UI behavior: acceptance harness exposes source rows, actions, top-level status, diagnostics copy, and accessibility labels.
- Source probes: fake Apple Mail and Messages probe outcomes for read-only openability, missing data, unsupported layout, transient failures, denied access, and unexpected errors.
- Sync behavior: fake sync runner records source gating, skipped sources, extraction work, upload work, and cloud/network side effects.
- Persistence behavior: local diagnostics store records latest per-source state plus bounded access-check summaries.
- External dependencies: no real Full Disk Access grant, System Settings mutation, Apple Mail database, Messages database, message extraction, upload, or network API is invoked.

## Testing Strategy Summary
The suite treats Full Disk Access + Error UX as a black-box local app behavior over source probes, Wails UI state, sync gating, System Settings opening, diagnostics, and persistence. Tests assert source-specific states, evidence-based reporting, startup/pre-sync/foreground/retry checks, local checks before pairing, permission recovery actions, partial-access sync, blocked-source handling, metadata-only read-only probing, bounded diagnostics history, redaction, fast feedback, recoverable failure UX, and accessibility. Every test is pending by default through `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE`; code scaffolding should wire the placeholder scenario runner to the real facade without renaming AC-tagged tests.

## Traceability Matrix
| AC-ID | Criterion (short name) | Test(s) | Type |
|-------|------------------------|---------|------|
| AC-1 | Per-Source Access States | `TestFullDiskAccessAC1PerSourceAccessStates` | behavior |
| AC-2 | Evidence-Based Permission Reporting | `TestFullDiskAccessAC2EvidenceBasedPermissionReporting` | behavior + privacy |
| AC-3 | Startup Access Check | `TestFullDiskAccessAC3StartupAccessCheckDoesNotScanOrUpload` | startup + negative |
| AC-4 | Pre-Sync Access Check | `TestFullDiskAccessAC4PreSyncAccessCheckRunsOnlyReadySources` | behavior + sync gating |
| AC-5 | Foreground And Retry Refresh | `TestFullDiskAccessAC5ForegroundAndRetryRefreshVisibleStatus` | behavior + refresh |
| AC-6 | Restart Guidance After Failed Retry | `TestFullDiskAccessAC6RestartGuidanceAfterFailedRetry` | recovery UX |
| AC-7 | Proactive Access Checklist | `TestFullDiskAccessAC7ProactiveAccessChecklist` | UI behavior |
| AC-8 | Check Access Before Pairing | `TestFullDiskAccessAC8CheckAccessBeforePairingNeedsNoCloud` | behavior + negative |
| AC-9 | Permission Recovery UX | `TestFullDiskAccessAC9PermissionRecoveryUX` | UI behavior |
| AC-10 | Open System Settings | `TestFullDiskAccessAC10OpenSystemSettingsWithFallback` | OS integration + fallback |
| AC-11 | Source-Specific Copy | `TestFullDiskAccessAC11SourceSpecificCopy` | UI copy + parameterized |
| AC-12 | Partial Access Sync | `TestFullDiskAccessAC12PartialAccessSync` | sync gating + parameterized |
| AC-13 | All Sources Blocked | `TestFullDiskAccessAC13AllSourcesBlocked` | negative + sync gating |
| AC-14 | Partial Access Top-Level Status | `TestFullDiskAccessAC14PartialAccessTopLevelStatus` | UI summary |
| AC-15 | Neutral Unavailable Source | `TestFullDiskAccessAC15NeutralUnavailableSource` | edge case + UI copy |
| AC-16 | Unsupported Layout | `TestFullDiskAccessAC16UnsupportedLayout` | error UX + diagnostics |
| AC-17 | Temporarily Unavailable | `TestFullDiskAccessAC17TemporarilyUnavailable` | transient failure + retry |
| AC-18 | Unexpected Source Error | `TestFullDiskAccessAC18UnexpectedSourceError` | error UX + diagnostics |
| AC-19 | Metadata-Only Access Checks | `TestFullDiskAccessAC19MetadataOnlyAccessChecks` | privacy + negative |
| AC-20 | Persist Access Diagnostics | `TestFullDiskAccessAC20PersistAccessDiagnostics` | persistence + bounded history |
| AC-21 | Copy Diagnostics | `TestFullDiskAccessAC21CopyDiagnostics` | diagnostics |
| AC-22 | Privacy-Safe Diagnostics | `TestFullDiskAccessAC22PrivacySafeDiagnostics` | non-functional + security |
| AC-23 | Read-Only Probing | `TestFullDiskAccessAC23ReadOnlyProbing` | non-functional + data safety |
| AC-24 | Fast UI Feedback | `TestFullDiskAccessAC24FastUIFeedback` | non-functional + timing |
| AC-25 | Recoverable Failure UX | `TestFullDiskAccessAC25RecoverableFailureUX` | non-functional + failure recovery |
| AC-26 | Accessibility | `TestFullDiskAccessAC26Accessibility` | non-functional + accessibility |

## Coverage Notes
- ACs with parameterized tests: AC-4 trigger variants, AC-5 foreground/retry variants, AC-9 source variants, AC-10 deep-link/fallback variants, AC-11 source copy variants, AC-12 blocked-state variants, AC-24 check/retry timing variants, AC-25 failure-mode variants.
- Cross-component ACs: AC-3, AC-4, AC-5, AC-7, AC-8, AC-10, AC-12, AC-13, AC-19, AC-20, AC-21, AC-22, AC-23, AC-24, AC-25, AC-26.
- Security/privacy-sensitive ACs: AC-2, AC-3, AC-8, AC-19, AC-21, AC-22, AC-23.
- Gaps or risks: exact macOS Full Disk Access deep-link, exact app bundle identifier/name, persisted diagnostics schema, and exact reader-error-to-state mapping remain deferred in the approved requirements and should be resolved during architecture/scaffolding.

## Representative Pending Tests
```go
func TestFullDiskAccessAC8CheckAccessBeforePairingNeedsNoCloud(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
		Action:     fdaActionCheckAccess,
		Configured: false,
		Paired:     false,
	})

	if !outcome.CheckBeforePairing {
		t.Fatalf("CheckBeforePairing = false, want local access checks before pairing")
	}
	if outcome.CloudConfigRequired || outcome.NetworkCalls != 0 {
		t.Fatalf("cloud required=%v network calls=%d, want no cloud dependency", outcome.CloudConfigRequired, outcome.NetworkCalls)
	}
}
```

```go
func TestFullDiskAccessAC12PartialAccessSync(t *testing.T) {
	requireFullDiskAccessErrorUXAcceptance(t)

	blockedStates := []fdaAccessState{
		fdaStateNeedsFullDiskAccess,
		fdaStateUnsupportedSourceLayout,
		fdaStateTemporarilyUnavailable,
		fdaStateError,
	}
	for _, blockedState := range blockedStates {
		t.Run(string(blockedState), func(t *testing.T) {
			outcome := mustRunFullDiskAccessScenario(t, fdaScenario{
				Action: fdaActionRunSync,
				SourceStates: map[fdaSource]fdaAccessState{
					fdaSourceAppleMail: fdaStateReady,
					fdaSourceMessages:  blockedState,
				},
			})

			assertFDASyncedSources(t, outcome, []fdaSource{fdaSourceAppleMail})
			assertFDASkipped(t, outcome, fdaSourceMessages)
		})
	}
}
```

## Status
[x] Draft  [ ] Reviewed  [ ] Approved - all tests pending/red
