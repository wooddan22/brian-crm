# Feature: Sales Deal Email Foundation

## Artifact Metadata
- Feature Directory: `docs/sales-deal-email-foundation/`
- Source Research Brief: `docs/sales-deal-email-foundation/research-brief.md` (optional; not present)
- Output File: `docs/sales-deal-email-foundation/requirements.md`

## Summary
Build the initial scaffold and domain model foundation for an AI-assisted sales deal management application. The first version focuses on email ingestion from a local Mac client, server-side customer/deal modeling, AI triage-ready data structures, and storage for full communications plus vector embeddings.

## Users
Sales reps who use Apple Mail locally and want AI to maintain customer, deal, and relationship context from email communications.

## Requirements
- The system must include a Go server, Go local sync client, React frontend using shadcn-style components, Postgres database, pgvector extension support, and optional Redis support.
- The local Go client must be mostly stateless and responsible for reading local Apple Mail/SQLite-derived email data and sending serialized records to the server over HTTPS REST APIs.
- The local client must track enough sync metadata to avoid repeatedly sending the same email messages.
- The cloud server must own canonical business data, including users, organizations/customers, people, deals, communications, AI-derived relationship state, embeddings, and AI model settings.
- A customer must represent an organization.
- Organizations must use lifecycle status values `prospect`, `customer`, and `lost`.
- People must be modeled as separate entities associated with organizations, deals, and communications.
- A customer/organization must support many deals.
- A deal must support changing associated people over time.
- Email messages must store full communication body and metadata, including sender, recipients, CC, BCC, timestamps, subject, provider/source identifiers, and raw/content fields as appropriate.
- The system must support AI triage records that determine whether a communication maps to an existing organization/person/deal or should create a new candidate.
- The system must support AI-derived structured state, including relationship summary, deal summary, recommended next steps, last communication date, confidence, and source communication references.
- Communications must be designed for vector embedding storage using Postgres and pgvector.
- Structured fields must remain queryable directly in code and must not depend on vector search.
- The system must anticipate OpenRouter as the AI provider, with user-selectable model configuration.
- Backend tests must use `testcontainers-go` for database integration tests against real Postgres instances.
- Backend integration tests must be designed so future services can add Redis containers when caching or queue behavior requires it.
- Database behavior must be verified through real migrations/schema setup rather than mocks for core persistence logic.

## Acceptance Criteria

### AC-1: Project scaffold
- Given a new empty workspace
- When the scaffold is created
- Then it contains separate areas for Go server, Go local client, React frontend, database/schema definitions, and docs

### AC-2: User model
- Given the application stores customer data
- When the schema is defined
- Then a user entity exists and can own organizations, people, deals, communications, and model settings

### AC-3: Customer organization model
- Given a sales rep works with companies
- When the schema is defined
- Then customers are represented as organizations with lifecycle status `prospect`, `customer`, or `lost`

### AC-4: People model
- Given an email contains sender, recipient, CC, or BCC people
- When the server receives communication data
- Then people can be represented independently from organizations and associated with communications and deals

### AC-5: Deal model
- Given an organization may have multiple opportunities
- When the schema is defined
- Then an organization can have many deals, and each deal can maintain its own status, summary, value fields, and related people

### AC-6: Communication model
- Given the local client sends an email to the server
- When the server stores the communication
- Then the full body, subject, addresses, timestamps, source identifiers, and ownership metadata are persisted

### AC-7: Duplicate sync prevention
- Given the local client has previously sent a message
- When it scans local email again
- Then it can identify already-synced messages using local sync metadata

### AC-8: AI triage-ready records
- Given a new communication is stored
- When it enters server-side processing
- Then the data model supports a processing status, AI classification result, matched or suggested organization/person/deal, confidence, and error state

### AC-9: AI-derived customer/deal state
- Given AI has processed communications for a customer or deal
- When the server stores AI understanding
- Then relationship summaries, deal summaries, next steps, confidence, and source communication references are represented as structured data

### AC-10: Embedding support
- Given a communication has been processed
- When an embedding is generated
- Then the embedding can be stored with the communication or a communication chunk in Postgres using pgvector

### AC-11: OpenRouter readiness
- Given a user wants to select an AI model
- When model settings are defined
- Then the schema can store provider/model configuration suitable for OpenRouter-backed AI calls

### AC-12: Backend integration testing
- Given backend persistence or repository behavior needs verification
- When backend tests are run
- Then they use Testcontainers to start a real Postgres database with required extensions and validate behavior against real schema/database state

## Edge Cases & Constraints
- The local client must not repeatedly upload the same Apple Mail message after a successful server sync.
- AI identity matching must support uncertain matches and new customer/person/deal candidates.
- Deal participants can change over time, so deal-to-person associations must preserve effective dating or historical context.
- Full email content is stored on the server, so the architecture must leave room for access controls, auditability, retention policies, and optional AI-request redaction later.
- AI request redaction using placeholders such as `PERSON_001` or `ORG_001` is a future privacy mode, not the canonical storage model.
- Vector embeddings are useful for semantic retrieval and AI deal chat, but relational and JSON fields remain the source of truth for direct application behavior.
- Backend integration tests must run locally and in CI without requiring a manually configured developer database.

## Out of Scope
- Reading real Apple Mail databases end to end.
- Messages app integration.
- Calendar integration.
- Reminders integration.
- Full production AI processing implementation.
- Full conversational AI interface.
- Payment, auth providers, teams, or admin management.
- Production deployment.

## Open Questions
- Should backend data access use raw SQL, SQLC, Ent, GORM, or another persistence pattern after the initial schema is stable?
- Should API schemas become OpenAPI-first in a later phase?
- Should the frontend start as a dashboard shell, an admin/model explorer, or both?
- Should lifecycle status apply only to organizations, while deals use a richer deal-stage enum?
- Which embedding model dimensions should be standardized, or should embedding columns remain dimension-flexible for OpenRouter/model choice?
- Should AI privacy redaction be required in the first AI implementation phase or deferred until the first production-hardening phase?

## Research Attribution
- From research brief: None.
- From stakeholder interview: Architecture stack, organization/person/deal modeling, email-first ingestion, mostly stateless local sync client, full email storage, OpenRouter model selection, AI-derived structured state, new-customer candidate creation, vectorization, and Testcontainers-based backend testing.

## Status
[ ] Draft  [ ] Reviewed  [x] Approved
