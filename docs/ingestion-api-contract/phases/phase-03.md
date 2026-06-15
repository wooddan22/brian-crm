# Phase 3: Conversation Grouping

## Artifact Metadata
- Feature Directory: `docs/ingestion-api-contract/`
- Source Implementation Plan: `docs/ingestion-api-contract/implementation-plan.md`
- Source Feature Overview: `docs/ingestion-api-contract/feature-overview.md`
- This Phase File: `docs/ingestion-api-contract/phases/phase-03.md`

## Goal
Implement conversation grouping decisions for Apple Mail and iMessage using in-memory fake repositories. This phase does not perform PostgreSQL writes.

## Scope
- Email subject normalization.
- Email grouping by source thread and matching normalized subject.
- Email RFC header fallback with subject and participant confidence.
- Email new conversation behavior on material subject change or low confidence.
- iMessage grouping by source chat ID and 48-hour inactivity gap.
- iMessage fallback grouping by normalized participant handle set.

## Files

### New Files
- `server/internal/ingestion/grouping.go` - Grouping resolver and normalization helpers.
- `server/internal/ingestion/grouping_test.go` - Email and iMessage grouping tests.

### Modified Files
- `server/internal/ingestion/types.go` - Add valid-message fields needed by grouping.
- `server/internal/domain/models.go` - Add `Conversation` fields needed by grouping.

## Bootstrap Step (Allowed Scaffolding)
- Create only these minimal stubs:
  - `server/internal/ingestion/grouping.go` -> `func NormalizeEmailSubject(subject string) string`.
  - `server/internal/ingestion/grouping.go` -> `func ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error)`.
  - `server/internal/ingestion/grouping.go` -> repository interfaces for conversation lookup/create as needed by tests.
  - `server/internal/ingestion/grouping.go` -> `const IMessageConversationGap = 48 * time.Hour`.
- Stub functions may return not-implemented errors or empty values only.
- Do not add grouping business logic during bootstrap.

## Red-Test Validation
- Run phase tests immediately after bootstrap:
```sh
go test ./server/internal/ingestion -run 'Grouping|Email|IMessage|Subject'
```
- Expected red signal: assertion mismatch or explicit not-implemented error for grouping decisions.
- If failure is import/module missing, stop and correct scaffold only.

## Required Email Tests
- Subject normalization:
  - Trims whitespace.
  - Lowercases.
  - Removes repeated reply/forward prefixes such as `Re:`, `Fwd:`, and `FW:`.
  - Collapses repeated spaces.
- Stable source thread and matching normalized subject:
  - Existing conversation is selected.
- Header reference with material subject change:
  - New conversation is created.
- Header fallback with no source thread:
  - Existing conversation is selected only when header chain, normalized subject, and participants are confident.
- Low-confidence email:
  - New conversation is created.

## Required iMessage Tests
- Same source chat within 48 hours:
  - Existing conversation is selected.
- Same source chat beyond 48 hours:
  - New conversation is created.
- Missing source chat ID:
  - Normalized participant handle set plus gap rule can select an existing fallback conversation.
- Participant order changes:
  - Normalized handle set remains stable.
- Group participant changes:
  - Do not split when source chat ID and gap still match.

## Implementation Notes
- Grouping must always be scoped by token-derived `owner`.
- Prefer new conversations over risky merges.
- Email source thread ID is not sufficient by itself when normalized subject materially differs.
- RFC headers may support `Message-ID`, `In-Reply-To`, and `References`.
- Participant overlap can be represented in memory for tests and later mapped to repository queries.
- iMessage latest-message comparison uses canonical `occurred_at`.

## Phase Tests and Exit Criteria
- [ ] Grouping tests pass under `go test ./server/internal/ingestion`.
- [ ] Email subject normalization is deterministic.
- [ ] Email grouping avoids merging material subject changes.
- [ ] iMessage 48-hour gap is enforced exactly.
- [ ] Missing-chat iMessages can still group through participant fallback.

## Handoff Notes
Phase 4 will add repository lookup paths to support these decisions in PostgreSQL. Phase 5 will call grouping after validation and timestamp resolution.
