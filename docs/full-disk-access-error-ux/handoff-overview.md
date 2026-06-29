# Handoff: Full Disk Access + Error UX

**Branch:** feature/full-disk-access-error-ux   **Date:** 2026-06-25
**Overall status:** Completed with flags to review

## Read this first
- `testing-strategy.md` still has unchecked Reviewed/Approved boxes, although `scaffold.md` records the suite as approved/good-red and the user explicitly requested orchestration.
- The scaffold artifacts were already present as untracked files when orchestration started. They were committed after Phase 1 as `f4830fd Add full disk access scaffold artifacts`.
- Several local interface seams were added to keep the implementation injectable: `appshell.Dependencies.SourceAccess`, `SyncGateRequest.SourceOrder`, `SourceAccessService.OpenSystemSettings`, presenter `AccessApp`, and presenter-visible projection fields.
- Real macOS Full Disk Access changes and System Settings deep-link behavior were not exercised against the OS. They are verified through injected deterministic fakes only.
- Full client verification needs loopback permission because existing `httptest` suites bind local ports in `api`, `appshell`, and `cloudsync`.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Per-source access states | Verified | `TestFullDiskAccessAC1PerSourceAccessStates` green; `TestAccessStatesAreExactlyAllowedRequirementStates` |
| AC-2 | Evidence-based permission reporting | Verified | `TestFullDiskAccessAC2EvidenceBasedPermissionReporting` green; probe tests reject global permission claims |
| AC-3 | Startup access check | Verified | `TestFullDiskAccessAC3StartupAccessCheckDoesNotScanOrUpload` green; app shell startup test |
| AC-4 | Pre-sync access check | Verified | `TestFullDiskAccessAC4PreSyncAccessCheckRunsOnlyReadySources` green; sync gate tests |
| AC-5 | Foreground and retry refresh | Verified | `TestFullDiskAccessAC5ForegroundAndRetryRefreshVisibleStatus` green |
| AC-6 | Restart guidance after failed retry | Verified | `TestFullDiskAccessAC6RestartGuidanceAfterFailedRetry` green |
| AC-7 | Proactive access checklist | Verified | `TestFullDiskAccessAC7ProactiveAccessChecklist` green |
| AC-8 | Check access before pairing | Verified | `TestFullDiskAccessAC8CheckAccessBeforePairingNeedsNoCloud` green |
| AC-9 | Permission recovery UX | Verified | `TestFullDiskAccessAC9PermissionRecoveryUX` green |
| AC-10 | Open System Settings | Verified | `TestFullDiskAccessAC10OpenSystemSettingsWithFallback` green; sourceaccess/settings tests |
| AC-11 | Source-specific copy | Verified | `TestFullDiskAccessAC11SourceSpecificCopy` green; projector copy tests |
| AC-12 | Partial access sync | Verified | `TestFullDiskAccessAC12PartialAccessSync` green |
| AC-13 | All sources blocked | Verified | `TestFullDiskAccessAC13AllSourcesBlocked` green; all-blocked exploratory test |
| AC-14 | Partial access top-level status | Verified | `TestFullDiskAccessAC14PartialAccessTopLevelStatus` green |
| AC-15 | Neutral unavailable source | Verified | `TestFullDiskAccessAC15NeutralUnavailableSource` green |
| AC-16 | Unsupported layout | Verified | `TestFullDiskAccessAC16UnsupportedLayout` green |
| AC-17 | Temporarily unavailable | Verified | `TestFullDiskAccessAC17TemporarilyUnavailable` green |
| AC-18 | Unexpected source error | Verified | `TestFullDiskAccessAC18UnexpectedSourceError` green |
| AC-19 | Metadata-only access checks | Verified | `TestFullDiskAccessAC19MetadataOnlyAccessChecks` green; probe counters stay zero |
| AC-20 | Persist access diagnostics | Verified | `TestFullDiskAccessAC20PersistAccessDiagnostics` green; appstate store tests |
| AC-21 | Copy diagnostics | Verified | `TestFullDiskAccessAC21CopyDiagnostics` green; presenter diagnostics test |
| AC-22 | Privacy-safe diagnostics | Verified | `TestFullDiskAccessAC22PrivacySafeDiagnostics` green; redaction exploratory test |
| AC-23 | Read-only probing | Verified | `TestFullDiskAccessAC23ReadOnlyProbing` green; probe read-only evidence tests |
| AC-24 | Fast UI feedback | Verified | `TestFullDiskAccessAC24FastUIFeedback` green; appui command latency test |
| AC-25 | Recoverable failure UX | Verified | `TestFullDiskAccessAC25RecoverableFailureUX` green; app shell/sourceaccess failure tests |
| AC-26 | Accessibility | Verified | `TestFullDiskAccessAC26Accessibility` green; projector accessibility-label tests |

## Per-phase log
### Phase 1: Source Access Model And Probe Classification - Complete
- Built: source/state model, probe classification, local reader adapter classification, metadata-only/read-only evidence.
- Tests added: `client/internal/sourceaccess/probe_test.go`
- Suite after phase: 4/26 Full Disk Access AC tests green.
- ACs closed: AC-1, AC-2, AC-19, AC-23
- Deviations from plan: anchored acceptance regex used to avoid selecting later ACs accidentally.
- Commit: `a0eb1ad Implement phase 1 source access classification`

### Phase 2: Access State Persistence And Sanitized Diagnostics - Complete
- Built: source-access persistence in appstate, bounded last-50 summaries, diagnostics generation/redaction.
- Tests added: `client/internal/appstate/source_access_store_test.go`, `client/internal/sourceaccess/diagnostics_test.go`
- Suite after phase: 5/26 Full Disk Access AC tests green.
- ACs closed: AC-20
- Deviations from plan: none.
- Commit: `d123037 Implement phase 2 access diagnostics persistence`

### Phase 3: App Shell Access Check Lifecycle - Complete
- Built: startup/check/foreground/retry lifecycle, local pre-pairing checks, restart guidance, recoverable check failure.
- Tests added: `client/internal/appshell/access_test.go`
- Suite after phase: 8/26 Full Disk Access AC tests green.
- ACs closed: AC-3, AC-5, AC-8
- Deviations from plan: local app-shell source-access seam added.
- Commit: `0040dd7 Implement phase 3 access lifecycle`

### Phase 4: Pre-Sync Gate And Partial Source Execution - Complete
- Built: pre-sync gate, ready-source filtering, source-specific skips, all-blocked short-circuit, source order preservation.
- Tests added: `client/internal/sourceaccess/sync_gate_test.go`, `client/internal/appshell/access_sync_test.go`
- Suite after phase: 11/26 Full Disk Access AC tests green.
- ACs closed: AC-4, AC-12, AC-13
- Deviations from plan: local source-order request extension added.
- Commit: `ac385dc Implement phase 4 access sync gate`

### Phase 5: System Settings Recovery Boundary - Complete
- Built: injected Full Disk Access settings opener, fallback result, no permission mutation, recoverable opener failure.
- Tests added: `client/internal/sourceaccess/settings_test.go`, `client/internal/appshell/access_settings_test.go`
- Suite after phase: 12/26 Full Disk Access AC tests green.
- ACs closed: AC-10
- Deviations from plan: local app-shell source-access seam extended with settings command.
- Commit: `e1b1a2a Implement phase 5 system settings recovery`

### Phase 6: Presenter Checklist, Copy, Accessibility, And Acceptance Wiring - Complete
- Built: presenter access checklist, source copy/actions, diagnostics copy, fallback/recoverable UX, accessibility labels, full acceptance harness.
- Tests added: `client/internal/sourceaccess/projector_test.go`, `client/internal/appui/access_test.go`, `client/internal/appshell/access_diagnostics_test.go`
- Suite after phase: 26/26 Full Disk Access AC tests green.
- ACs closed: AC-6, AC-7, AC-9, AC-11, AC-14, AC-15, AC-16, AC-17, AC-18, AC-21, AC-22, AC-24, AC-25, AC-26
- Deviations from plan: local presenter/source-access projection seams extended.
- Commit: `bf186bd Implement phase 6 access presenter UX`

## Hard ejects
- None.

## Soft flags
- **Process/approval - setup:** `testing-strategy.md` approval boxes were unchecked; proceeded because scaffold approval and user instruction established the envelope.
- **Process/checkpoint - setup:** scaffold files were committed after Phase 1 because they were inherited as untracked files.
- **Interpretation - Phase 1:** exact anchored acceptance regexes are needed for phase-scoped `go test -run` commands.
- **Overfitting - Phase 1:** adapter tests were strengthened so non-read-only evidence cannot be treated as ready.
- **Interface fix - Phase 3:** added `appshell.Dependencies.SourceAccess` behind a narrow `SourceAccessService` interface.
- **Interface fix - Phase 4:** added `SyncGateRequest.SourceOrder` and app-shell `RunSyncWithAccessGate`.
- **Interface fix - Phase 5:** extended `SourceAccessService` with `OpenSystemSettings`.
- **Interface fix - Phase 6:** added presenter `AccessApp`, presenter-visible projection fields, and optional diagnostics service wiring.

## Not verified
- Real macOS privacy permission changes are not verifiable in automated tests; the app still does not attempt to grant or mutate permissions.
- Actual System Settings deep-link behavior is represented by injected open/fallback outcomes, not a live macOS UI launch.
- The Wails/browser frontend surface is not visually tested here; this feature currently verifies Go presenter/view-model behavior.
- Latency AC-24 is verified with fake/local operation timing, excluding OS and disk delays as allowed by the requirement.

## Full suite result
- Full acceptance: `26/26` Full Disk Access acceptance tests green.
- Full client: `go test ./client/... -count=1` green with loopback permission for existing `httptest` suites.
- Determinism note: no flaky tests observed during orchestration; sandbox-only loopback failures were reproducible and environmental.

## Open questions / follow-ups
- Confirm the final app construction should inject the same app facade into both `Presenter.App` and `Presenter.AccessApp`, or replace both with one combined interface.
- Validate the real macOS Full Disk Access pane URL/fallback behavior on a supported macOS host before release.
- Decide whether `testing-strategy.md` should be updated to mark Reviewed/Approved for artifact consistency.

## Sign-off
[x] All ACs verified  [x] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
