# Phase Plan: Desktop Apple Mail Manual Sync

## Phase ordering rationale
The safest order is to start with the Manual Sync command boundary and its preflight gates, because those gates must prevent every local scan and upload side effect when configuration, pairing, Apple Mail access, or run availability is missing. Production wiring comes next so later behavior is built against the same `syncengine.NewAppleMailSourceAdapter` seam the desktop app will use. The happy path then composes the real Apple Mail adapter, cloud sync client, and durable watermark store for one end-to-end run. Failure semantics follow after the happy path because they reuse the same runner and cloud/watermark contracts. Progress, diagnostics, and persisted history come after run results are stable. The final phase binds the completed behavior through the Wails/frontend Manual Sync button and confirms background sync remains preference-only.

## Phase 1: Manual Sync Command And Readiness Gates
- **Seam / boundary:** `appshell.App` Manual Sync facade, `appui.Presenter`, Wails binding contract, `sourceaccess.Service`, and `syncengine.Coordinator` admission.
- **Owns (interfaces/components):** Replace the placeholder Manual Sync result with a real app-shell command shape; add a manual-sync result/status DTO that can represent blocked, already-running, source-access recovery, and accepted states; check API URL, device token, Apple Mail source access, and active run before any source runner is invoked; preserve Start Background Sync as preference-only.
- **Phase-scoped tests (written in Stage 5):** App facade tests for missing API URL, missing token, missing Full Disk Access, unsupported Apple Mail layout, active run rejection, no source-runner calls, no cloud calls, unchanged watermark, and sanitized recovery diagnostics; Wails binding tests proving Manual Sync delegates through presenter/app facade instead of returning a placeholder.
- **Acceptance criteria satisfied:** AC-2 (full), AC-3 (partial - recovery state exists; persisted diagnostics completed in Phase 5), AC-13 (partial - active-run rejection exists; UI disabling completed in Phase 6).
- **Context-fit note:** Working set is small: app shell, presenter/binding contract, source-access gate, syncengine active-run behavior, and AC-2/AC-3/AC-13 tests. It intentionally avoids Apple Mail extraction, cloud upload, watermarks, and frontend layout.
- **Leaves system green:** Yes - phase tests for blocked Manual Sync pass; existing source-access, app-shell, syncengine, and Wails binding tests remain green. Acceptance tests for AC-2 can be enabled once the scaffold harness targets this command boundary.

## Phase 2: Production Apple Mail Source Runner Wiring
- **Seam / boundary:** Production bootstrap in `client/internal/wailsshell`, syncengine source adapter slot, and a new Apple Mail manual-sync source-runner boundary over existing `applemail.Adapter`, `cloudsync.Client`, config store, token store, and durable watermark store.
- **Owns (interfaces/components):** Construct the production Apple Mail `SourceRunner` through `syncengine.NewAppleMailSourceAdapter`; inject production Apple Mail adapter, cloud sync client, HTTP transport, API URL config, Keychain token store, and SQLite watermark store; expose acceptance-harness wiring evidence without coupling tests to private helper calls; keep iMessage and scheduled/background execution out of scope.
- **Phase-scoped tests (written in Stage 5):** Bootstrap tests proving production runtime includes exactly one Apple Mail source runner for Manual Sync; adapter-construction tests proving the source runner is created via `syncengine.NewAppleMailSourceAdapter`; dependency tests proving API URL, token provider, cloud client, and durable watermark store are passed through; negative tests proving missing runner fails before local work.
- **Acceptance criteria satisfied:** AC-4 (full), AC-1 (partial - accepted Manual Sync reaches a real Apple Mail runner; scan/upload behavior completed in Phase 3).
- **Context-fit note:** Working set is bootstrap, syncengine `SourceRunner`, `applemail.Adapter` constructor, cloudsync config, and watermark store constructors. It avoids implementing scan/upload loops and UI progress.
- **Leaves system green:** Yes - production wiring tests pass; existing app startup and shell tests stay green because Start Background Sync still only persists preference.

## Phase 3: Happy Path Scan, Upload, Chunking, And No-op
- **Seam / boundary:** Apple Mail manual-sync source runner, `applemail.Adapter.DiscoverAndScan`, `cloudsync.Client.Run`, and durable watermark cursor conversion.
- **Owns (interfaces/components):** Execute a Manual Sync Apple Mail run after gates pass; discover the default Apple Mail store; attempt every eligible discovered stream without user selection; convert adapter chunks to cloudsync messages with per-chunk cursor proposals; use cloudsync max batch size of 100; advance durable watermark only for safe uploaded chunks; complete no-message runs as successful no-ops with zero counts; report bounded memory telemetry from adapter chunking.
- **Phase-scoped tests (written in Stage 5):** Source-runner tests with fake adapter/cloud/watermark proving successful upload to configured API, all eligible streams attempted, no account/mailbox selection required, batch sizes `100,100,remainder`, safe per-chunk watermark advancement, no-message success message, zero-count summary, and peak buffered messages bounded by chunk size.
- **Acceptance criteria satisfied:** AC-1 (full), AC-5 (full), AC-9 (full), AC-11 (full), AC-15 (full), AC-16 (full).
- **Context-fit note:** Working set is the runner plus adapter/cloudsync/watermark public types and happy-path tests. It excludes unauthorized/retry/unsafe failure branches and persisted diagnostics, keeping the implementation session focused.
- **Leaves system green:** Yes - happy-path runner tests pass; AC-1, AC-5, AC-9, AC-11, AC-15, and AC-16 acceptance tests can be enabled with Phase 1 and 2 tests still green.

## Phase 4: Failure Isolation, Cloud Retry Safety, And Cancellation
- **Seam / boundary:** Apple Mail source-runner failure handling over `cloudsync.Client` results, `syncengine.SourceRunResult`, context cancellation, and durable watermark retry state.
- **Owns (interfaces/components):** Continue remaining safe Apple Mail streams after isolated stream failures; return partial-failure source summaries; stop immediately on `401` or `403`; mark unauthorized/user-action-required state; preserve current-batch watermark on unauthorized, retry exhaustion, malformed responses, unsafe item results, timeout, failed quarantine, and other unsafe outcomes; surface retry-eligible work; observe context cancellation before further scan/upload work and avoid overlapping watermark-affecting operations.
- **Phase-scoped tests (written in Stage 5):** Parameterized runner tests for stream-local failures, `401`, `403`, retryable network failures, timeout, `429`, `503`, malformed response, unsafe item results, quarantine persistence failure, and context cancellation after a batch; tests proving failed batch cursor does not advance and pending source IDs remain retry-eligible.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-8 (full), AC-10 (full), AC-19 (full).
- **Context-fit note:** Working set is the Phase 3 runner plus cloudsync failure/result types, syncengine source result fields, and cancellation tests. It avoids frontend and persistent history so the error matrix remains tractable.
- **Leaves system green:** Yes - all failure-safety runner tests pass; previously enabled happy-path and gate tests remain green.

## Phase 5: Progress, Sanitized Diagnostics, And Persisted Run History
- **Seam / boundary:** Progress reporter/diagnostic recorder used by cloudsync, syncengine status store, app-state or sync-status persistence, and app-facing diagnostics view.
- **Owns (interfaces/components):** Emit compact live status `"Syncing Apple Mail"` with active stream/mailbox context, attempted/created/duplicate/invalid/quarantined/error counters, and latest sanitized error; update app-visible progress after each completed or failed batch; persist bounded recent Manual Sync history with start/end time, outcome, stream summaries, counters, durable watermark, retry-eligible count, and sanitized errors; reuse/extend syncengine redaction so tokens, pairing codes, paths, raw headers, bodies, and message content are never stored or displayed; record source-access recovery diagnostics from Phase 1.
- **Phase-scoped tests (written in Stage 5):** Progress reporter tests for per-batch snapshots and counter aggregation; status-store tests for latest summary and last-50 history retention; redaction table tests across UI status, logs, history, source-access diagnostics, cloud errors, raw headers, local paths, device tokens, pairing codes, and body-like strings; reload diagnostics tests after app restart.
- **Acceptance criteria satisfied:** AC-3 (full), AC-12 (full), AC-14 (full), AC-17 (full), AC-18 (full).
- **Context-fit note:** Working set is the status/diagnostic surfaces after source-run behavior is stable. It does not alter scan/upload logic except through progress callbacks and diagnostic recording.
- **Leaves system green:** Yes - progress/history/privacy tests pass; all acceptance criteria except final UI integration can be enabled against the app-shell harness.

## Phase 6: Desktop UI And Acceptance Harness Integration
- **Seam / boundary:** `client/desktop/frontend` Manual Sync control, Wails-bound `BoundApp.ManualSync`, appui view model normalization, and the desktop manual-sync acceptance harness.
- **Owns (interfaces/components):** Enable the Manual Sync button when gates are plausibly satisfiable; disable or prevent duplicate execution while a run is active; call the real Wails Manual Sync binding; render compact live progress and latest result from the app-facing status; keep Start Background Sync preference-only; replace the local pending acceptance harness with the production-facing desktop Manual Sync boundary; confirm acceptance tests observe the same behavior as the app.
- **Phase-scoped tests (written in Stage 5):** Frontend component tests for enabled/disabled Manual Sync states, duplicate-click prevention, busy state, progress/status rendering, no placeholder copy, and sanitized error display; binding tests proving Manual Sync returns real status/result; acceptance-harness tests proving no separate test-only behavior path bypasses app shell.
- **Acceptance criteria satisfied:** AC-13 (full), AC-1 through AC-19 (integration confirmation; behavioral satisfaction remains owned by Phases 1-5).
- **Context-fit note:** Working set is frontend/binding/appui glue plus the already-stable app-shell command and acceptance harness. All source, cloud, watermark, and diagnostics behavior is already behind stable seams, so the UI phase stays small.
- **Leaves system green:** Yes - frontend tests, Wails binding tests, `DESKTOP_APPLE_MAIL_MANUAL_SYNC_ACCEPTANCE=1 go test ./tests/acceptance -run DesktopAppleMailManualSync`, and `go test ./...` from `client/` pass.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 2 (partial), Phase 3 | Phase 3 |
| AC-2 | Phase 1 | Phase 1 |
| AC-3 | Phase 1 (partial), Phase 5 | Phase 5 |
| AC-4 | Phase 2 | Phase 2 |
| AC-5 | Phase 3 | Phase 3 |
| AC-6 | Phase 4 | Phase 4 |
| AC-7 | Phase 4 | Phase 4 |
| AC-8 | Phase 4 | Phase 4 |
| AC-9 | Phase 3 | Phase 3 |
| AC-10 | Phase 4 | Phase 4 |
| AC-11 | Phase 3 | Phase 3 |
| AC-12 | Phase 5 | Phase 5 |
| AC-13 | Phase 1 (partial), Phase 6 | Phase 6 |
| AC-14 | Phase 5 | Phase 5 |
| AC-15 | Phase 3 | Phase 3 |
| AC-16 | Phase 3 | Phase 3 |
| AC-17 | Phase 5 | Phase 5 |
| AC-18 | Phase 5 | Phase 5 |
| AC-19 | Phase 4 | Phase 4 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
