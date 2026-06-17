# Run Log: Apple Mail Reader MVP

**Branch:** codex/apple-mail-reader-mvp
**Started:** 2026-06-16
**Mode:** phase-orchestration

## Approved envelope
- Requirements: `docs/apple-mail-reader-mvp/requirements.md` (`[x] Approved`)
- Acceptance suite: `client/tests/acceptance/apple_mail_reader_mvp_acceptance_test.go`; strategy `docs/apple-mail-reader-mvp/testing-strategy.md` (`[x] Approved`)
- Scaffold: `docs/apple-mail-reader-mvp/scaffold.md` (`[x] Approved`)
- Phase plan: `docs/apple-mail-reader-mvp/implementation-plan.md`

## Initial state
- User stated they are ready to move forward on coding the phases for the Apple Mail reader.
- Process deviation: `docs/apple-mail-reader-mvp/implementation-plan.md` still has unchecked Reviewed/Approved boxes. This run treats the user's explicit request to proceed with phase coding as approval to execute the plan.
- Branch deviation: continued on the existing dedicated branch `codex/apple-mail-reader-mvp` instead of creating `feature/apple-mail-reader-mvp`, preserving the scaffold already present in the working tree.
- Confirmed good red on 2026-06-16:
  - `go test ./client/...` passed with Apple Mail Reader MVP acceptance skipped by default.
  - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run 'TestAC'` failed only through `apple mail reader scaffold not implemented` / `apple mail sync scaffold not implemented` sentinel paths.

## Phase results
- phase: Phase 1 - Compatibility And Read-Only Access Gate
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/localmail/applemail_test.go`
  acceptance_switched_on:
    - AC-1
    - AC-2
    - AC-3
    - AC-18
    - AC-19
  acs_closed:
    - AC-1
    - AC-2
    - AC-3
    - AC-18
    - AC-19
  partial:
    - AC-23 sanitizer foundation
  verification:
    - `go test ./client/internal/localmail` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC(1|2|3|18|19)($|[A-Z])'` passed
    - `go test ./client/...` passed
  notes:
    - Implemented only the reader compatibility/access gate. Supported-store extraction still returns the scaffold sentinel for later phases.
- phase: Phase 2 - Mailbox Streams, Cursors, And Bounded Scan Planning
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/localmail/applemail_test.go`
  acceptance_switched_on:
    - AC-11
    - AC-12
    - AC-13
    - AC-14
    - AC-16
    - AC-20
  acs_closed:
    - AC-11
    - AC-12
    - AC-13
    - AC-14
    - AC-16
    - AC-20
  partial:
    - AC-22 scanned/emitted/skipped counts
  verification:
    - `go test ./client/internal/localmail` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC(1|2|3|11|12|13|14|16|18|19|20)($|[A-Z])'` passed
    - `go test ./client/...` passed
  notes:
    - Implemented bounded scan planning only. Body extraction, RFC header parsing, dedupe, sync chunk outcomes, durable watermark writes, and final observability/privacy surfaces remain for later phases.
- phase: Phase 3 - Identity, Metadata, Direction, And Mailbox Dedupe
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/localmail/applemail_test.go`
  acceptance_switched_on:
    - AC-4
    - AC-15
    - AC-17
  acs_closed:
    - AC-4
    - AC-15
    - AC-17
  partial:
    - AC-5 metadata complete; body requirement remains for Phase 4
    - AC-23 ambiguous-direction diagnostics sanitized; final privacy sweep remains for Phase 6
  verification:
    - `go test ./client/internal/localmail` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC(1|2|3|4|11|12|13|14|15|16|17|18|19|20)($|[A-Z])'` passed
    - `go test ./client/...` passed
  notes:
    - Implemented identity normalization, participant/timestamp metadata, direction inference, ambiguous-direction diagnostics, and duplicate mailbox dedupe only. MIME body extraction, RFC threading header filtering, sync chunk outcomes, and durable watermark writes remain for later phases.
- phase: Phase 4 - Body, Threading Headers, And Attachment Omission
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/localmail/applemail_test.go`
  acceptance_switched_on:
    - AC-5
    - AC-6
    - AC-7
    - AC-8
    - AC-9
    - AC-10
  acs_closed:
    - AC-5
    - AC-6
    - AC-7
    - AC-8
    - AC-9
    - AC-10
  partial:
    - AC-22 parse warning counts complete; final observability aggregation remains for Phase 6
  verification:
    - `go test ./client/internal/localmail` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC(1|2|3|4|5|6|7|8|9|10|11|12|13|14|15|16|17|18|19|20)($|[A-Z])'` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC22($|[A-Z])'` passed for the Phase 4 parse-warning partial slice
    - `go test ./client/...` passed
  notes:
    - Implemented plaintext-first body extraction, HTML retention and readable fallback text, RFC threading-header filtering, malformed-header tolerance, attachment binary omission diagnostics, corrupt-body skip cursor progress, and parse-warning counters only. Cloud upload outcomes, durable watermark writes, and final privacy/observability integration remain for later phases.
- phase: Phase 5 - Sync Chunk Outcomes And Watermark-Safe Advancement
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/sync/applemail_test.go`
  acceptance_switched_on:
    - AC-21
  acs_closed:
    - AC-21
  reinforced:
    - AC-2
    - AC-3
    - AC-11
    - AC-13
    - AC-18
  verification:
    - `go test ./client/internal/sync ./client/internal/localmail ./client/internal/watermark` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC(1|2|3|4|5|6|7|8|9|10|11|12|13|14|15|16|17|18|19|20|21)($|[A-Z])'` passed
    - `go test ./client/...` passed
  notes:
    - Implemented Apple Mail stream mapping, cursor envelope encode/decode, API upload-result mapping, request failure no-advance, unsafe item no-advance, invalid/quarantine pass-through, and source-level scan failure no-advance in the sync adapter only. Final observability/privacy harness integration remains for Phase 6.
- phase: Phase 6 - Observability, Privacy, And Acceptance Harness Integration
  status: COMPLETE
  completed: 2026-06-16
  tests_added:
    - `client/internal/localmail/applemail_test.go`
    - `client/internal/sync/applemail_test.go`
    - `client/tests/acceptance/apple_mail_reader_mvp_acceptance_test.go`
  acceptance_switched_on:
    - AC-22
    - AC-23
    - final confirmation AC-1 through AC-21
  acs_closed:
    - AC-22
    - AC-23
  final_confirmation:
    - AC-1 through AC-21
  verification:
    - `go test ./client/internal/localmail ./client/internal/sync ./client/internal/watermark` passed
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/tests/acceptance -run '^TestAC'` passed, 23/23 AC-tagged tests
    - `APPLE_MAIL_READER_MVP_ACCEPTANCE=1 go test ./client/...` passed
    - `go test ./client/...` passed
  notes:
    - Wired the fixture-backed acceptance harness to real reader and sync boundaries, including a temporary SQLite watermark store for chunk outcome checks.
    - Added mixed metadata aggregation coverage and final privacy checks across compatibility, scan, attachment, direction, and sync failure diagnostic surfaces.
    - Production Apple Mail filesystem/source adapters remain deferred; the MVP harness documents and verifies fixture-backed store assumptions only.

## Soft flags
- type: process-deviation
  phase: setup
  what: Treated the user's "ready to move forward" request as approval to proceed despite stale implementation plan status checkboxes.
  why: Requirements, testing strategy, and scaffold are approved; the phase plan is present; the suite was independently confirmed good red.
  check: Confirm `docs/apple-mail-reader-mvp/implementation-plan.md` status should be marked reviewed/approved.
- type: process-deviation
  phase: setup
  what: Continued on `codex/apple-mail-reader-mvp` instead of creating `feature/apple-mail-reader-mvp`.
  why: The existing branch is already dedicated to this feature and contains the scaffold working-tree changes.
  check: Confirm branch naming is acceptable before merge.
- type: interpretation
  phase: Phase 1
  what: Used an anchored acceptance-test regex for AC-1, AC-2, AC-3, AC-18, and AC-19 verification.
  why: The literal requested `TestAC(1|2|3|18|19)` Go regexp also selects out-of-phase tests such as AC-10 through AC-17 and AC-20 through AC-23.
  check: Confirm future phase commands should use anchored AC regexes when selecting numeric AC IDs.
- type: interpretation
  phase: Phase 3
  what: Preferred duplicate mailbox appearances by role priority `sent/outbox`, then `inbox`, then `archive/all`, then other non-excluded mailboxes with lexical/row tie breakers.
  why: The approved requirements require deterministic preferred-mailbox selection but leave the exact preference order open; this order preserves strong direction-signal mailboxes before neutral containers.
  check: Confirm this preferred-mailbox priority is acceptable for production Apple Mail duplicate appearances.
- type: interpretation
  phase: Phase 4
  what: Retained HTML only when the fixture body is at or below 1 MiB; larger HTML bodies are omitted from `BodyHTML` and counted as body parse warnings.
  why: The approved plan requires HTML retention within ingestion limits but does not specify an exact local byte limit; 1 MiB is a conservative per-message guard for the local ingestion shape.
  check: Confirm the production ingestion API's intended body-size limit before replacing fixture-backed parsing with real MIME extraction.
- type: unverified
  phase: Phase 5
  what: Durable watermark-store advancement for AC-21 is verified by focused `client/internal/sync` tests rather than by committing a change to the pre-existing untracked acceptance harness artifact.
  why: The acceptance file was already untracked in the worktree; staging a harness edit would also stage the entire prior acceptance scaffold, violating the Phase 5-only commit boundary.
  check: Ensure the acceptance harness artifact is owned/tracked before Phase 6 final integration if black-box durable store verification is required there.
- type: unverified
  phase: Phase 6
  what: Final integration uses fixture-backed Apple Mail stores and a temporary SQLite watermark store, not real production Mail filesystem sources.
  why: The approved MVP acceptance strategy excludes real Apple Mail databases, Full Disk Access prompts, and cloud calls from the suite.
  check: Verify production source adapters and real Mail fixture coverage before replacing the fixture-backed reader boundary.

## Hard ejects
