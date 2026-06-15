# Sales Deal Email Foundation

AI-assisted sales deal management scaffold focused on email-derived customer and deal intelligence.

## Project Layout

- `server/`: Go cloud API and canonical domain models.
- `client/`: Go local Mac sync client scaffold for Apple Mail/SQLite-derived email data.
- `frontend/`: React frontend shell using shadcn-style components.
- `server/migrations/`: Postgres schema with pgvector support.
- `docs/sales-deal-email-foundation/`: Approved first-phase requirements.

## First Milestone

The first milestone establishes model boundaries rather than full product behavior:

- Users own organizations, people, deals, communications, AI state, and AI model settings.
- Organizations represent customers and move through `prospect`, `customer`, and `lost`.
- Organizations can have many deals.
- People are independent entities that can be associated with organizations, communications, and deals over time.
- Communications store full email content and metadata.
- AI triage can match existing records or suggest new organization/person/deal candidates.
- Embeddings are stored with communication chunks using Postgres + pgvector.
- Backend integration testing is expected to use Testcontainers.

## Local Verification

```sh
go test ./server/...
go test ./client/...
```

Integration tests that need real containers are intended to run with:

```sh
go test -tags=integration ./server/tests/integration
```
