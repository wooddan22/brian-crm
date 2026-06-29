# Phase Plan: Full Disk Access + Error UX

## Phase ordering rationale
The plan starts with the source access contract because every later slice depends on a stable per-source state model and evidence-only probe result. Persistence and diagnostics come next so access checks have a durable, redacted place to record latest state and bounded history. The app-shell refresh phase then wires startup, foreground, retry, and pre-pairing checks over those lower seams without introducing sync work. Pre-sync gating follows because it consumes the established access state to decide which sources may run. System Settings integration is isolated behind a small OS boundary so it can fail recoverably. The final phase binds the behavior into the presenter/Wails-facing checklist and acceptance harness, where source copy, actions, top-level labels, and accessibility can be verified without reopening probe or storage logic.

## Phase 1: Source Access Model And Probe Classification
- **Seam / boundary:** New source-access package or submodule over `client/internal/localmail` reader probe boundaries, without touching sync extraction paths.
- **Owns (interfaces/components):** Source enum for Apple Mail and Messages, access-state enum, probe request/result types, probe interfaces, Apple Mail and iMessage adapters, reader-error-to-state mapping, read-only/openability evidence fields, missing-data and unsupported-layout classification, and no-message-work counters for tests.
- **Phase-scoped tests (written in Stage 5):** Unit tests for all allowed states; Apple Mail and Messages permission-denied mapping; missing local data mapping to neutral unavailable; unsupported layout/schema mapping; locked/busy mapping to temporary unavailable; unexpected error mapping; read-only evidence; assertions that probes do not scan, count, extract, display, upload, or modify source data.
- **Acceptance criteria satisfied:** AC-1 (full), AC-2 (full), AC-15 (partial - neutral UI copy completes in Phase 6), AC-16 (partial - UI copy/action completes in Phase 6), AC-17 (partial - UI copy/action completes in Phase 6), AC-18 (partial - UI copy/action and diagnostics exposure complete in Phase 6), AC-19 (full), AC-23 (full), AC-25 (partial - recoverable app/UI surfacing completes in later phases).
- **Context-fit note:** Working set is the requirements, acceptance probe fields, existing `localmail` probe/open-trace code, and a new small source-access boundary. It avoids app shell, SQLite, Wails presenter, System Settings, and sync orchestration.
- **Leaves system green:** Yes - source-access and existing local reader tests pass; AC-1, AC-2, AC-19, and AC-23 can be enabled with UI and orchestration ACs still pending/skipped.

## Phase 2: Access State Persistence And Sanitized Diagnostics
- **Seam / boundary:** `client/internal/appstate` SQLite boundary plus shared redaction/diagnostics helpers consumed by app shell and UI.
- **Owns (interfaces/components):** Latest per-source access state persistence, last successful access-check time per source, bounded last-50 access-check summaries, sanitized failure category, expected path category redaction, macOS/app identity diagnostic fields, diagnostics string generation, and recoverable persistence-error records.
- **Phase-scoped tests (written in Stage 5):** SQLite schema/store tests for saving and loading latest source states; summary truncation to 50; last successful check timestamps; diagnostics field presence; redaction table tests for message text, raw SQL rows, attachment paths, full local paths, bearer tokens, pairing codes, raw headers, and unrelated database content; persistence failure tests.
- **Acceptance criteria satisfied:** AC-20 (full), AC-21 (partial - copy action and presenter surface complete in Phase 6), AC-22 (partial - persisted/generated diagnostics complete here, visible UI surfaces complete in Phase 6), AC-25 (partial - diagnostics and local-state failures recorded here, UI surfacing completes in Phase 6).
- **Context-fit note:** Working set is the app-state store, redaction helpers, and Phase 1 source-access result types. It does not require sync runner behavior, OS integration, or presenter rendering.
- **Leaves system green:** Yes - app-state and diagnostics unit tests pass; AC-20 can be enabled and diagnostics privacy tests can be partially exercised with earlier source-access tests still green.

## Phase 3: App Shell Access Check Lifecycle
- **Seam / boundary:** `client/internal/appshell.App` command facade over source-access probes and access diagnostics storage.
- **Owns (interfaces/components):** `CheckAccess` command, startup access refresh, foreground refresh hook, retry refresh, local checks before cloud pairing/configuration, stale-state refresh policy, visible checking/finished status projection, restart guidance flag after failed retry, fast app-side completion boundary, and recoverable access-check failure handling.
- **Phase-scoped tests (written in Stage 5):** App facade tests for startup check; explicit Check Access while unconfigured/unpaired with no API URL, token, network, extraction, or upload dependency; retry and foreground refresh changing visible state; failed retry preserving `Needs Full Disk Access` and setting restart guidance; status latency with fake clock; access-check failure returning recoverable state.
- **Acceptance criteria satisfied:** AC-3 (full), AC-5 (full), AC-6 (partial - guidance flag complete here, presenter copy completes in Phase 6), AC-8 (full), AC-24 (partial - app-side timing complete here, presenter-visible timing confirmed in Phase 6), AC-25 (partial - access-check failure path complete here, remaining failure modes complete in Phases 5 and 6).
- **Context-fit note:** Working set is Phase 1 and Phase 2 public contracts plus the existing app shell facade. It avoids source sync execution, System Settings, and Wails rendering.
- **Leaves system green:** Yes - app-shell lifecycle tests pass; AC-3, AC-5, and AC-8 can be enabled with prior enabled ACs still passing.

## Phase 4: Pre-Sync Gate And Partial Source Execution
- **Seam / boundary:** Sync orchestration/app-shell preflight over per-source access state before manual or scheduled source execution.
- **Owns (interfaces/components):** Pre-sync access refresh, ready-source filtering, blocked-source skip reasons, all-sources-blocked short-circuit, no extraction/upload when no source is ready, partial-access run outcome, preservation of existing source order, and source-specific blocked status for manual and background sync triggers.
- **Phase-scoped tests (written in Stage 5):** Coordinator/app-shell tests for stale access state checked before manual sync and scheduled sync; one ready and one blocked source syncing only the ready source; blocked states for permission, unsupported layout, temporary unavailable, and unexpected error; all blocked sources performing no extraction/upload; blocked-source skip messages remain source-specific.
- **Acceptance criteria satisfied:** AC-4 (full), AC-12 (full), AC-13 (full), AC-14 (partial - top-level status derived here, presenter rendering completes in Phase 6), AC-19 (reinforced), AC-23 (reinforced).
- **Context-fit note:** Working set is the established access-state contract and sync coordinator/app-shell seams. It does not require diagnostics schema changes, System Settings integration, or UI copy rules.
- **Leaves system green:** Yes - targeted sync gating tests pass; AC-4, AC-12, and AC-13 can be enabled while presenter-only ACs remain pending/skipped.

## Phase 5: System Settings Recovery Boundary
- **Seam / boundary:** Small macOS privacy-settings opener interface injected into app shell/presenter, with a deterministic fake for tests.
- **Owns (interfaces/components):** `OpenSystemSettings` command, Full Disk Access pane deep-link attempt, fallback-instructions result, system-settings-open failure classification, no automatic permission modification, and recoverable failure state when the OS action cannot be completed.
- **Phase-scoped tests (written in Stage 5):** Deep-link-supported case; fallback-instructions case; opener failure maps to recoverable error without crash; command proves it does not attempt to grant, request, or mutate macOS privacy permissions; permission-recovery actions call only the opener/retry boundaries.
- **Acceptance criteria satisfied:** AC-10 (full), AC-25 (partial - System Settings failure path complete here, final UI display completes in Phase 6).
- **Context-fit note:** Working set is intentionally small: one injected OS boundary, app-shell command handling, and fake opener tests. It does not touch source probes, sync execution, or persistence schema.
- **Leaves system green:** Yes - System Settings boundary tests pass; AC-10 can be enabled with all earlier enabled ACs passing.

## Phase 6: Presenter Checklist, Copy, Accessibility, And Acceptance Wiring
- **Seam / boundary:** `client/internal/appui` presenter/Wails-facing view model and `client/tests/acceptance/full_disk_access_error_ux_acceptance_test.go` scenario harness.
- **Owns (interfaces/components):** Proactive paired/configured first-sync access checklist, top-level `Access needed` and `Partial access` labels, per-source visible copy for every state, source actions (`open_system_settings`, `retry_access_check`, `copy_diagnostics`), restart guidance copy, diagnostics copy surface, fallback instructions, recoverable error display, accessible labels for source states/actions/diagnostics, presenter-visible fast feedback, and final acceptance harness delegation to the app facade.
- **Phase-scoped tests (written in Stage 5):** Presenter tests for checklist visibility; permission recovery copy/actions for Apple Mail and Messages; source-specific copy; neutral unavailable copy; unsupported/temporary/error copy and diagnostics actions; top-level status labels; diagnostics copy redaction; fallback instructions; recoverable failure display; keyboard/assistive labels; acceptance harness tests wired to real facade fakes with `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1`.
- **Acceptance criteria satisfied:** AC-6 (full), AC-7 (full), AC-9 (full), AC-11 (full), AC-14 (full), AC-15 (full), AC-16 (full), AC-17 (full), AC-18 (full), AC-21 (full), AC-22 (full), AC-24 (full), AC-25 (full), AC-26 (full), plus final integration confirmation for AC-1 through AC-5, AC-8, AC-10, AC-12, AC-13, AC-19, AC-20, and AC-23.
- **Context-fit note:** Working set is UI/presenter and acceptance harness only because probe classification, persistence, app lifecycle, sync gating, and OS-opening behavior are already behind stable interfaces. This keeps the final slice focused on user-visible behavior and test wiring.
- **Leaves system green:** Yes - `FULL_DISK_ACCESS_ERROR_UX_ACCEPTANCE=1 go test ./client/tests/acceptance -run FullDiskAccess` passes, and `go test ./client/...` passes.

## AC -> Phase satisfiability map
| AC-ID | Satisfied by phase(s) | Goes green after |
|-------|------------------------|------------------|
| AC-1 | Phase 1 | Phase 1 |
| AC-2 | Phase 1 | Phase 1 |
| AC-3 | Phase 3 | Phase 3 |
| AC-4 | Phase 4 | Phase 4 |
| AC-5 | Phase 3 | Phase 3 |
| AC-6 | Phase 3 (partial), Phase 6 | Phase 6 |
| AC-7 | Phase 6 | Phase 6 |
| AC-8 | Phase 3 | Phase 3 |
| AC-9 | Phase 6 | Phase 6 |
| AC-10 | Phase 5 | Phase 5 |
| AC-11 | Phase 6 | Phase 6 |
| AC-12 | Phase 4 | Phase 4 |
| AC-13 | Phase 4 | Phase 4 |
| AC-14 | Phase 4 (partial), Phase 6 | Phase 6 |
| AC-15 | Phase 1 (partial), Phase 6 | Phase 6 |
| AC-16 | Phase 1 (partial), Phase 6 | Phase 6 |
| AC-17 | Phase 1 (partial), Phase 6 | Phase 6 |
| AC-18 | Phase 1 (partial), Phase 6 | Phase 6 |
| AC-19 | Phase 1, Phase 4 (reinforced) | Phase 1 |
| AC-20 | Phase 2 | Phase 2 |
| AC-21 | Phase 2 (partial), Phase 6 | Phase 6 |
| AC-22 | Phase 2 (partial), Phase 6 | Phase 6 |
| AC-23 | Phase 1, Phase 4 (reinforced) | Phase 1 |
| AC-24 | Phase 3 (partial), Phase 6 | Phase 6 |
| AC-25 | Phase 1 (partial), Phase 2 (partial), Phase 3 (partial), Phase 5 (partial), Phase 6 | Phase 6 |
| AC-26 | Phase 6 | Phase 6 |

## Status
[x] Draft  [x] Reviewed  [x] Approved
