# Handoff: Local Sync App Shell + Settings

**Branch:** codex-local-sync-app-shell-settings   **Date:** 2026-06-15
**Overall status:** Completed with flags to review

## Read this first
- Phase 7 widened `appui.ShellApp` from startup render only to the command surface the Wails-facing presenter exposes. Confirm this matches the intended Wails binding shape before generating native bindings.
- Verification used Go presenter/facade tests and mocked local stores/API endpoints. Real macOS Keychain behavior and a packaged Wails app were not exercised in this sandbox.
- `Check Connection` responsiveness is verified at the app-side completion boundary, excluding network latency as required; it is not a real-network timing measurement.

## Acceptance criteria status
| AC-ID | Criterion | Status | Evidence |
|-------|-----------|--------|----------|
| AC-1 | Save API URL | Verified | `TestAC1SaveAPIURLPersistsNonSecretConfigAndFeedsFutureActions` green |
| AC-2 | Pair With Code | Verified | `TestAC2PairWithCodeExchangesCodeStoresTokenInKeychainAndRecordsSuccess` green |
| AC-3 | Pairing Failure | Verified | `TestAC3PairingFailureDoesNotStoreTokenAndShowsSanitizedError` green |
| AC-4 | No Human Credentials | Verified | `TestAC4NativeAppNeverRequestsStoresOrSubmitsHumanCredentials` green; presenter guard tests green |
| AC-5 | Local Storage Boundaries | Verified | `TestAC5LocalStorageBoundariesSeparateSecretsConfigAndSQLiteState` green |
| AC-6 | Connection States | Verified | `TestAC6ConnectionStatesAreDerivedFromConfigurationTokenCloudAndPreference` green |
| AC-7 | Support Diagnostics | Verified | `TestAC7SupportDiagnosticsIncludeUsefulStateAndExcludeToken` green |
| AC-8 | Check Connection | Verified | `TestAC8CheckConnectionUpdatesCloudStatusHistoryWithoutScanningOrUploading` green |
| AC-9 | Background Preference Start | Verified | `TestAC9StartSavesBackgroundPreferenceWithoutStartingSchedulerOrExtraction` green |
| AC-10 | Background Preference Stop | Verified | `TestAC10StopSavesPausedPreferenceWithoutClearingURLOrToken` green |
| AC-11 | Disconnect Online | Verified | `TestAC11DisconnectOnlineRevokesCloudDeviceDeletesTokenAndShowsNotPaired` green |
| AC-12 | Disconnect Offline | Verified | `TestAC12DisconnectOfflineStillDeletesTokenAndRecordsRevocationFailure` green |
| AC-13 | App Restart | Verified | `TestAC13AppRestartReloadsLocalStateAndChecksKeychainTokenPresence` green |
| AC-14 | Secret Handling | Verified | `TestAC14SecretHandlingRedactsTokenAndPairingCodeEverywhere` green |
| AC-15 | Check Responsiveness | Verified | `TestAC15CheckConnectionUpdatesVisibleStatusWithinTwoSecondsAfterResponse` green |
| AC-16 | Failure Recovery | Verified | `TestAC16StorageAndKeychainFailuresProduceRecoverableErrorsWithoutCrash` green |
| AC-17 | Background Utility Scope | Verified | `TestAC17NativeUIRemainsCompactBackgroundUtility` green |

## Per-phase log
### Phase 1: Local Persistence And Startup State - Complete
- Built: file-backed non-secret config, SQLite app-state store, startup rehydration, redaction helpers.
- Tests added: `client/internal/appsettings/store_test.go`, `client/internal/appstate/store_test.go`, `client/internal/appshell/app_test.go`.
- Suite after phase: Phase-1 acceptance slice green; full client/server/frontend checks green.
- ACs closed: AC-1.
- Deviations from plan: none.
- Commit: `f85356e`.

### Phase 2: Pairing Flow And Secret Boundary - Complete
- Built: app-facade pairing, Keychain-only token save/no-save, sanitized pairing status, human-credential guard.
- Tests added: app-shell pairing and credential-surface tests.
- Suite after phase: AC-1 through AC-3 green with partial security/storage slices.
- ACs closed: AC-2, AC-3.
- Deviations from plan: none.
- Commit: `a476b27`.

### Phase 3: Device-Authenticated Cloud Check And Self-Revoke Contract - Complete
- Built: client/server current-device check and self-revoke endpoints.
- Tests added: client API tests, server service tests, server route auth tests.
- Suite after phase: prior acceptance green; client/server checks green.
- ACs closed: none; advanced AC-8, AC-11, AC-12, AC-14, AC-16.
- Deviations from plan: none.
- Commit: `ff2a9ef`.

### Phase 4: Connection State, Diagnostics, And Check Connection - Complete
- Built: connection-state derivation, diagnostics, Check Connection status history, no-scan/no-upload sentinels, restart and responsiveness coverage.
- Tests added: `client/internal/appshell/phase4_test.go`.
- Suite after phase: AC-1 through AC-8, AC-13, AC-15 green.
- ACs closed: AC-5, AC-6, AC-7, AC-8, AC-13, AC-15.
- Deviations from plan: none.
- Commit: `51adce9`.

### Phase 5: Background Preference Start Stop - Complete
- Built: Start/Stop preference-only controls and restart retention.
- Tests added: `client/internal/appshell/background_test.go`.
- Suite after phase: AC-9 and AC-10 green.
- ACs closed: AC-9, AC-10.
- Deviations from plan: none.
- Commit: `eb2623a`.

### Phase 6: Disconnect Flow - Complete
- Built: online/offline disconnect, best-effort revoke, guaranteed local token deletion attempt, revocation failure history, deletion failure recovery.
- Tests added: `client/internal/appshell/disconnect_test.go`.
- Suite after phase: AC-1 through AC-16 green.
- ACs closed: AC-11, AC-12.
- Deviations from plan: none.
- Commit: `e35eeca`.

### Phase 7: Wails Utility Shell - Complete
- Built: compact presenter command surface, diagnostics/action fields, no-human-credential and no-CRM-surface UI guardrails.
- Tests added: `client/internal/appui/presenter_test.go`.
- Suite after phase: 17/17 acceptance tests green.
- ACs closed: AC-4, AC-14, AC-16, AC-17.
- Deviations from plan: none.
- Commit: `e2e5224`.

## Hard ejects
- None.

## Soft flags
- **interface-fix - Phase 7:** Expanded `appui.ShellApp` to include facade commands exposed by the Wails-facing presenter. This was defensible because Phase 7 required UI command bindings over already-approved app facade methods. Check that future Wails binding generation uses this presenter surface or an equivalent command surface.

## Not verified
- Real macOS Keychain integration was not exercised; tests use the existing token-store boundary and fakes.
- Packaged Wails native runtime was not built or manually opened; verification is through Go presenter/facade tests.
- Real network latency and real cloud deployment behavior were not measured.

## Full suite result
- `go test ./client/...` passed.
- `go test ./server/...` passed.
- `npm run build` passed.
- `LOCAL_SYNC_APP_SHELL_SETTINGS_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'` passed, 17/17 acceptance tests green.
- Determinism note: no flaky tests observed during orchestration verification.

## Open questions / follow-ups
- Confirm the Phase 7 presenter command surface before generating or wiring real Wails bindings.
- Future feature pass should add real packaged-app smoke coverage once Wails runtime scaffolding is introduced.

## Sign-off
[x] All ACs verified  [x] Non-functional verified  [ ] Flags reviewed  [ ] Human review complete  [ ] Merge approved
