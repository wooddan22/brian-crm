# Run Log: Full Disk Access + Error UX

**Branch:** feature/full-disk-access-error-ux
**Started:** 2026-06-25
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/full-disk-access-error-ux/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/full_disk_access_error_ux_acceptance_test.go`
- Testing strategy: `docs/full-disk-access-error-ux/testing-strategy.md` (status checkboxes still unchecked, but suite exists and scaffold approval records good red)
- Scaffold: `docs/full-disk-access-error-ux/scaffold.md` (`[x] Approved - scaffold complete, suite at good red`)
- Phase plan: `docs/full-disk-access-error-ux/implementation-plan.md` (`[x] Approved`)

## Initial state
- User stated the feature is ready for phase orchestration.
- Created branch `feature/full-disk-access-error-ux` from the current scaffold branch state.
- Confirmed good red:
  - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run FullDiskAccess -count=1`: failing only through `full disk access error UX not implemented` scaffold paths.
- Setup note:
  - `testing-strategy.md` has unchecked Reviewed/Approved boxes, while `scaffold.md` records the acceptance suite as approved and good red. Proceeding under the user's explicit request and the scaffold approval.
  - The scaffold artifacts were already present as untracked files before orchestration began. After Phase 1 verification, they were committed as `f4830fd Add full disk access scaffold artifacts` so subsequent phase checkpoints operate on a fully tracked branch state.

## Phase results
- Phase 1: Source Access Model And Probe Classification
  - status: complete
  - tests added:
    - `client/internal/sourceaccess/probe_test.go`
  - acceptance switched on:
    - AC-1
    - AC-2
    - AC-19
    - AC-23
  - ACs closed:
    - AC-1
    - AC-2
    - AC-19
    - AC-23
  - partial:
    - AC-15
    - AC-16
    - AC-17
    - AC-18
    - AC-25
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess -count=1`: pass
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(1PerSourceAccessStates|2EvidenceBasedPermissionReporting|19MetadataOnlyAccessChecks|23ReadOnlyProbing)$' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/localmail -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Phase 2: Access State Persistence And Sanitized Diagnostics
  - status: complete
  - tests added:
    - `client/internal/appstate/source_access_store_test.go`
    - `client/internal/sourceaccess/diagnostics_test.go`
  - acceptance switched on:
    - AC-20
  - ACs closed:
    - AC-20
  - partial:
    - AC-21
    - AC-22
    - AC-25
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess ./client/internal/appstate -count=1`: pass
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(1PerSourceAccessStates|2EvidenceBasedPermissionReporting|19MetadataOnlyAccessChecks|20PersistAccessDiagnostics|23ReadOnlyProbing)$' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Phase 3: App Shell Access Check Lifecycle
  - status: complete
  - tests added:
    - `client/internal/appshell/access_test.go`
  - acceptance switched on:
    - AC-3
    - AC-5
    - AC-8
  - ACs closed:
    - AC-3
    - AC-5
    - AC-8
  - partial:
    - AC-6
    - AC-24
    - AC-25
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell -run 'TestAccess(StartupRunsLocalRefreshWithoutMessageWork|CheckLatencyUsesAppObservedClock|CheckFailureReturnsRecoverableState)|TestCheckAccessBeforePairingUsesNoCloudDependency|TestForegroundAndRetryRefreshProjectFinishedVisibleState|TestRetryFailedPermissionDeniedSetsRestartGuidance' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell ./client/internal/sourceaccess -count=1`: pass with escalated loopback permission for existing `httptest` suites
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(1PerSourceAccessStates|2EvidenceBasedPermissionReporting|3StartupAccessCheckDoesNotScanOrUpload|5ForegroundAndRetryRefreshVisibleStatus|8CheckAccessBeforePairingNeedsNoCloud|19MetadataOnlyAccessChecks|20PersistAccessDiagnostics|23ReadOnlyProbing)$' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Phase 4: Pre-Sync Gate And Partial Source Execution
  - status: complete
  - tests added:
    - `client/internal/sourceaccess/sync_gate_test.go`
    - `client/internal/appshell/access_sync_test.go`
  - acceptance switched on:
    - AC-4
    - AC-12
    - AC-13
  - ACs closed:
    - AC-4
    - AC-12
    - AC-13
  - partial:
    - AC-14
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess -run 'Test(DefaultSyncGate|ServiceRunSyncWithAccessGate)' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell -run 'TestRunSyncWithAccessGate' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell ./client/internal/sourceaccess -count=1`: pass with escalated loopback permission for existing `httptest` suites
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(1PerSourceAccessStates|2EvidenceBasedPermissionReporting|3StartupAccessCheckDoesNotScanOrUpload|4PreSyncAccessCheckRunsOnlyReadySources|5ForegroundAndRetryRefreshVisibleStatus|8CheckAccessBeforePairingNeedsNoCloud|12PartialAccessSync|13AllSourcesBlocked|19MetadataOnlyAccessChecks|20PersistAccessDiagnostics|23ReadOnlyProbing)$' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Phase 5: System Settings Recovery Boundary
  - status: complete
  - tests added:
    - `client/internal/sourceaccess/settings_test.go`
    - `client/internal/appshell/access_settings_test.go`
  - acceptance switched on:
    - AC-10
  - ACs closed:
    - AC-10
  - partial:
    - AC-25 (`system_settings_open_failed` path only)
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell ./client/internal/sourceaccess -count=1`: pass with escalated loopback permission for existing `httptest` suites
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(1PerSourceAccessStates|2EvidenceBasedPermissionReporting|3StartupAccessCheckDoesNotScanOrUpload|4PreSyncAccessCheckRunsOnlyReadySources|5ForegroundAndRetryRefreshVisibleStatus|8CheckAccessBeforePairingNeedsNoCloud|10OpenSystemSettingsWithFallback|12PartialAccessSync|13AllSourcesBlocked|19MetadataOnlyAccessChecks|20PersistAccessDiagnostics|23ReadOnlyProbing)$' -count=1`: pass
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC25RecoverableFailureUX/system_settings_open_failed$' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Phase 6: Presenter Checklist, Copy, Accessibility, And Acceptance Wiring
  - status: complete
  - tests added:
    - `client/internal/sourceaccess/projector_test.go`
    - `client/internal/appui/access_test.go`
    - `client/internal/appshell/access_diagnostics_test.go`
  - acceptance switched on:
    - AC-6
    - AC-7
    - AC-9
    - AC-11
    - AC-14
    - AC-15
    - AC-16
    - AC-17
    - AC-18
    - AC-21
    - AC-22
    - AC-24
    - AC-25
    - AC-26
  - ACs closed:
    - AC-6
    - AC-7
    - AC-9
    - AC-11
    - AC-14
    - AC-15
    - AC-16
    - AC-17
    - AC-18
    - AC-21
    - AC-22
    - AC-24
    - AC-25
    - AC-26
  - partial:
    - none
  - verification:
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess -run 'TestDefaultProjector' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appui -run 'TestPresenterAccess' -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appui ./client/internal/sourceaccess ./client/internal/appshell -count=1`: pass with escalated loopback permission for existing `httptest` suites
    - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run FullDiskAccess -count=1`: pass
    - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites

## Soft flags
- type: interpretation
  phase: 1
  what: Used an anchored `-run` expression for Phase 1 acceptance tests because Go test regexes are unanchored.
  why: The example `TestFullDiskAccessAC(1|2|19|23)` also selects later ACs such as AC10-18 and AC20-26, which are intentionally still scaffolded for later phases.
  check: Future workers should use exact AC names or an anchored regex when verifying phase-scoped acceptance tests.
- type: overfitting
  phase: 1
  what: Strengthened source-access adapter tests to reject compatibility success when open-trace evidence is not read-only.
  why: The first green path could have treated unsupported read-only evidence as ready; the stronger test now pins general read-only behavior.
  check: Future adapter work should preserve non-read-only evidence as a non-ready state and avoid broadening probe interfaces to include scan work.
- type: interface-fix
  phase: 3
  what: Added `appshell.Dependencies.SourceAccess` behind a narrow `SourceAccessService` interface.
  why: The approved app-shell facade needed an injectable source-access lifecycle seam, and this keeps Phase 3 wiring local to the app boundary.
  check: Future phases should reuse the seam for presenter commands instead of adding parallel source-access entry points.
- type: interface-fix
  phase: 4
  what: Added optional `SyncGateRequest.SourceOrder` and extended the app-shell source-access seam with `RunSyncWithAccessGate`.
  why: The approved Phase 4 behavior requires preserving source order and routing manual/background sync through the pre-sync gate, while the scaffold only exposed source states as a map at the gate request boundary.
  check: Future sync or presenter work should pass an explicit source order when user-configured source ordering is introduced; the current default remains Apple Mail then Messages.
- type: interface-fix
  phase: 5
  what: Extended the app-shell `SourceAccessService` seam with `OpenSystemSettings`.
  why: The approved Phase 5 app-shell command needed to delegate to the injected source-access settings opener boundary instead of returning the scaffold `ErrNotImplemented`.
  check: Phase 6 presenter actions should reuse `App.OpenFullDiskAccessSettings` rather than adding a second System Settings opener path.
- type: interface-fix
  phase: 6
  what: Added the presenter's optional `AccessApp` field, extended `ProjectRequest` with presenter-visible status fields, and wired `App.AccessDiagnostics` through an optional source-access diagnostics service.
  why: The approved Phase 6 presenter needed access-specific Wails bindings, latency/restart/recoverable projection, and diagnostics copy without changing earlier shell UI bindings.
  check: Future app construction should inject the same app facade into both `Presenter.App` and `Presenter.AccessApp` or use an app type that implements both interfaces.

## Hard ejects

## Stage 6 integration verification
- Full Full Disk Access acceptance:
  - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run FullDiskAccess -count=1`: pass
- Core package verification:
  - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess ./client/internal/appui ./client/internal/appstate -count=1`: pass
  - `gofmt -l client/internal/sourceaccess client/internal/appui client/internal/appshell client/internal/appstate client/tests/acceptance`: no output
- Full client suite:
  - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/... -count=1`: pass with escalated loopback permission for existing `httptest` suites
- Non-functional acceptance slice:
  - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 GOCACHE=/private/tmp/brian-crm-gocache go test ./client/tests/acceptance -run 'TestFullDiskAccessAC(21CopyDiagnostics|22PrivacySafeDiagnostics|24FastUIFeedback|25RecoverableFailureUX|26Accessibility)$' -count=1`: pass
- Exploratory negative pass:
  - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/sourceaccess -run 'Test(RedactDiagnosticsTextRemovesSensitiveCategories|ServiceDiagnosticsLoadsSnapshotSummariesAndHandlesPersistenceFailure|DefaultSyncGateAllSourcesBlocked|ServiceRunSyncWithAccessGateAllBlockedDoesNoExtractionOrUpload|ServiceRunSyncWithAccessGateReturnsRecoverableRefreshFailure|DefaultProjectorSanitizesDiagnosticsAndShowsRecoverableFallbacks)$' -count=1`: pass
  - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appui -run 'TestPresenter(CopyAccessDiagnosticsReturnsSanitizedText|AccessRecoverableFailureIsVisible|AccessCommandsDelegateAndRenderFastFeedback)$' -count=1`: pass
  - `GOCACHE=/private/tmp/brian-crm-gocache go test ./client/internal/appshell -run 'Test(AccessDiagnosticsFailureIsRecoverable|AccessCheckFailureReturnsRecoverableState|RunSyncWithAccessGate)' -count=1`: pass with escalated loopback permission
- Handoff overview:
  - `docs/full-disk-access-error-ux/handoff-overview.md`
