# Development Roadmap — AI Sales Management Tool

## Project Overview

An AI-powered sales management tool that ingests communications from Apple Mail and iMessage via a local macOS sync application, processes them through an AI classification and extraction pipeline, and surfaces actionable sales intelligence through a web-based dashboard and conversational assistant.

### Architecture Summary

- **Local Sync App**: Go + Wails — reads Apple Mail and iMessage SQLite databases, ships raw communications to the cloud API
- **Cloud Backend**: Go (standard library or Echo router) — API server, message processing queue, AI orchestration
- **Database**: PostgreSQL with pgvector extension — primary data store, vector search, and job queue (River)
- **AI Inference**: OpenRouter (DeepSeek / Qwen) — classification, extraction, and chat; OpenAI text-embedding-3-small for embeddings
- **Frontend**: React + TypeScript + shadcn/ui — dashboard, customer views, deal pipeline, AI chat interface
- **Testing**: Testcontainers with real PostgreSQL for integration testing

### Multi-Tenancy Model

All data is scoped by both `organization_id` and `user_id`. Users within the same organization are fully siloed — no cross-user visibility. This is a deliberate constraint for confidentiality. Cross-user sharing will be designed as a future feature with explicit permission controls.

### Current State

User management is implemented: CRUD operations for users, super admin role, and the ability to invite new users to the platform.

---

## Phase 1 — Foundation (Data Model + Multi-Tenancy)

### Goal

Establish the core database schema that every subsequent feature builds on. Get the relational model right now so that future phases can focus on behavior rather than refactoring tables.

### Scope

#### Organization Model

Extend the existing user management to support organizations. Every user belongs to an organization. The super admin can create organizations and assign users to them. All subsequent tables include an `organization_id` and `user_id` column, and a middleware layer enforces scoping on every query so that data isolation is guaranteed at the application level rather than relying on individual queries to remember the filter.

#### Customer Model

A customer represents an external person or company the user has a relationship with. Key fields include name, email addresses (a customer may have multiple), phone numbers, company name, lifecycle stage (prospect, active, churned, re-engaged, etc.), and a freeform AI-generated context summary that captures the AI's current understanding of the relationship. The lifecycle stage is independent of any specific deal — it represents the overall relationship status.

#### Deal Model

A deal belongs to a customer and represents a specific sales opportunity. Key fields include title, value (estimated revenue), pipeline stage (lead, qualified, discovery, proposal, negotiation, closed-won, closed-lost), expected close date, next steps (structured text describing what needs to happen next), open questions (things the AI has identified as unresolved), and status timestamps for when the deal entered each stage. A customer can have many deals simultaneously, and deals have their own lifecycle independent of the customer lifecycle.

#### Conversation Model

A conversation groups related messages together. For email, this maps to a thread (linked via `In-Reply-To` and `References` headers). For iMessage, conversations are defined by the contact and a configurable time-gap threshold (e.g., messages with the same contact separated by more than 48 hours are treated as distinct conversations). Key fields include source type (email or message), participants, subject (for email), and timestamps for first and last message.

#### Message Model

A message is an individual communication — one email or one text message. Key fields include raw text content, sender, recipients, timestamp, source type, direction (inbound or outbound), a foreign key to its parent conversation, and a nullable vector embedding column (populated later in Phase 5). Messages are the atomic unit of the system and are never modified or deleted — they are an immutable log of communication.

#### Historical Event Model

Historical events are significant moments in a customer relationship that the AI has identified and extracted. Examples include "customer raised budget concerns," "signed NDA," "requested demo," or "went dark for 3 weeks." Each event has a timestamp, a structured type/category, a natural language description, a reference to the source message(s) that generated it, and a vector embedding for searchability. These are stored in a separate table from messages because they represent the AI's interpretation, not raw data.

#### Database Scoping Middleware

Implement a Go middleware (or repository pattern wrapper) that automatically injects `organization_id` and `user_id` filters into every database query. This should be enforced at the data access layer so that no API handler can accidentally return data belonging to another user. The middleware should extract these IDs from the authenticated request context.

### Testing

Write integration tests using testcontainers that spin up a real PostgreSQL instance with pgvector, run migrations, and verify that scoping middleware correctly isolates data between users and organizations. Test that a user in Org A cannot access Org B data, and that User 1 in Org A cannot access User 2's data within the same org.

### Deliverables

- Database migration files for all tables
- Go models/structs for all entities
- Repository layer with scoped queries
- Scoping middleware
- Integration tests with testcontainers
- Seed data script for local development

---

## Phase 2 — Local Sync Application (Wails + Go)

### Goal

Build the macOS desktop application that reads local communication databases and reliably ships data to the cloud API. This is the data pipeline — without it, nothing else works.

### Scope

#### Apple Mail Reader

Read Apple Mail's local SQLite database. Mail stores its data across several files in `~/Library/Mail`. The key tables contain message metadata (sender, recipients, subject, date, message-id, in-reply-to) and the message body. The reader should extract both plaintext and HTML bodies, preferring plaintext when available. It should handle the `In-Reply-To` and `References` headers to reconstruct email threads. The reader needs to track what has already been synced using a local watermark (e.g., the highest message ID or timestamp seen) so that subsequent syncs only ship new messages.

#### iMessage Reader

Read iMessage's SQLite database at `~/Library/Messages/chat.db`. The key tables are `message`, `handle` (contacts), and `chat` (conversations). Extract message text, sender/recipient handle, timestamp, and the chat identifier that groups messages into conversations. iMessage attachments (images, files) should be noted in metadata but not synced initially — just the text content. As with mail, track a sync watermark to avoid re-sending messages.

#### Cloud API Client

A Go HTTP client that authenticates with the cloud backend and pushes batches of messages. The client should handle retries with exponential backoff, batch messages into reasonable chunk sizes (e.g., 50–100 per request) to avoid overwhelming the server, and report sync progress. If the server returns a conflict (duplicate message), the client should skip gracefully.

#### Sync Engine

A background process that runs on a configurable interval (e.g., every 5 minutes). It invokes the mail reader and message reader, collects new messages since the last watermark, and pushes them to the cloud API. The sync engine should persist its watermarks locally (a small SQLite database or config file in the app's data directory) so that it survives app restarts. It should also handle the case where the user's Mac was asleep — on wake, it catches up without duplicating data.

#### Wails UI

A minimal native interface showing connection status (authenticated or not), sync status (last sync time, messages synced, any errors), and controls to start/stop sync or force a manual sync. A settings screen for the cloud API URL and login credentials. This UI is intentionally minimal — the Wails app is a background utility, not the primary user experience.

#### Full Disk Access Handling

The app requires Full Disk Access to read the Mail and Messages databases. The UI should detect whether this permission is granted and guide the user to System Settings if not. This is a macOS-specific UX concern that will be a common support issue, so clear messaging matters.

#### Ingestion API (Cloud Side)

A new set of API endpoints on the cloud backend that receive batches of messages from the sync app. These endpoints should validate the incoming data, deduplicate against existing messages (using a composite key of source type + source-specific message ID + user ID), create conversation records (grouping by email thread or iMessage chat), and persist everything to the database. At this point, messages are stored but not yet processed by AI — that happens in Phase 3.

### Testing

- Unit tests for the mail and message database readers using sample SQLite databases
- Integration tests for the ingestion API using testcontainers
- End-to-end test that writes sample data to a test SQLite database, runs the sync engine, and verifies it arrives in the cloud database correctly

### Deliverables

- Wails application with mail and message readers
- Sync engine with watermark tracking
- Cloud ingestion API endpoints
- Deduplication logic
- Conversation grouping logic (threading for email, chat-based for iMessage)

---

## Phase 3 — Message Processing Queue + AI Classification

### Goal

Stand up the asynchronous processing pipeline. Every new message that arrives in the database gets classified by the AI: is this a customer interaction? If so, which customer? This phase establishes the core AI loop that everything else depends on.

### Scope

#### Job Queue Setup (River)

Integrate the River library for Postgres-backed job queues. When the ingestion API writes new messages to the database, it also enqueues a processing job for each message (or batch of messages in the same conversation). The queue worker picks up jobs, processes them, and marks them complete or failed. Configure retry logic with exponential backoff for transient failures (e.g., OpenRouter rate limits or downtime). Add a dead-letter mechanism for messages that fail repeatedly so they can be reviewed manually.

#### AI Classification Worker

The worker takes a message (or a small batch of related messages from the same conversation) and sends it to OpenRouter for classification. The AI prompt should ask several questions about the communication and return structured output (JSON). The classification should determine whether this is a customer/sales interaction or irrelevant (newsletters, automated notifications, internal team messages, personal communications). If it is a customer interaction, the AI should extract the contact's identifying information: name, email, phone number, company name.

#### Customer Matching

After classification, the system needs to determine whether this communication is from an existing customer or a new one. Match against the customer table using email address (primary match), phone number (secondary match), or fuzzy name + company matching (tertiary, with lower confidence). If no match is found and the AI classified the communication as a customer interaction, create a new customer record with the information extracted by the AI. If a match is found, link the message to the existing customer.

#### Classification Confidence and Review

Not every classification will be correct, especially early on. Store the AI's confidence score alongside the classification result. Messages classified with low confidence should be flagged for user review in the web UI (built in Phase 6). The user should be able to confirm or correct classifications, and these corrections should be tracked (though using them for fine-tuning is a future consideration, not part of this phase).

#### Rate Limiting and Cost Management

OpenRouter has rate limits and per-token costs. The worker should respect these limits by throttling job processing. Implement a configurable concurrency limit (start with 1 worker processing 1 job at a time) and a delay between jobs. Log token usage per job so you can monitor costs. Consider batching multiple short messages from the same conversation into a single API call to reduce overhead.

### Testing

- Unit tests for customer matching logic (exact email match, phone match, fuzzy name match, no match)
- Integration tests with testcontainers that enqueue jobs, process them (with a mocked OpenRouter response), and verify customer records are created or linked correctly
- Test retry and dead-letter behavior for failed jobs

### Deliverables

- River queue integration with job types defined
- AI classification worker with OpenRouter integration
- Customer matching and creation logic
- Confidence scoring and low-confidence flagging
- Rate limiting and cost tracking
- Queue monitoring (pending, processing, failed, completed counts accessible via API)

---

## Phase 4 — Customer State + Deal Management

### Goal

Extend the AI processing pipeline to extract richer structured data from communications. The AI now not only classifies messages but updates customer relationship state, identifies deal signals, and tracks the evolving sales process.

### Scope

#### Enhanced AI Extraction

Extend the classification worker's prompt to extract additional structured data from customer interactions. Beyond basic classification, the AI should now identify deal signals (mentions of budget, timeline, decision-makers, buying intent, competitor mentions), next steps (explicit or implied commitments like "I'll send the proposal by Friday" or "let's schedule a call next week"), questions or objections raised by the customer, sentiment and tone of the communication, and lifecycle stage indicators (new interest, active evaluation, going dark, re-engagement).

#### Deal Detection and Management

When the AI identifies a new sales opportunity in a conversation (distinct from general customer communication), it should create a deal record. The AI determines the initial pipeline stage based on the content. Subsequent messages related to the same deal should update the deal rather than create new ones — this requires the AI to have context about existing deals for the customer. When processing a message, the worker should fetch the customer's current state (active deals, recent context) and include it in the AI prompt so the model can make informed decisions about whether to update an existing deal or flag a new opportunity.

#### Customer State Updates

After processing each message, update the customer record with the AI's assessment. This includes updating the lifecycle stage if the AI detects a transition (e.g., prospect to active evaluation), appending to the relationship context summary, and recording any significant changes. The context summary should be a living document that the AI updates incrementally — not regenerated from scratch each time, but amended with new information.

#### Historical Event Extraction

When the AI identifies significant moments in the conversation, create historical event records. Examples include key decisions ("customer approved the budget"), relationship changes ("new stakeholder introduced"), risks ("customer mentioned evaluating competitor"), or milestones ("contract sent for review"). Each event should be categorized by type so they can be filtered and queried in the UI.

#### State Consistency

Because messages may arrive out of order (especially during initial sync of historical data) or be processed in parallel, implement safeguards against inconsistent state updates. Use optimistic locking or versioning on customer and deal records. When the worker processes a message, it should fetch the current state, process, and write — if the state changed between fetch and write (another worker updated it), retry with the updated state.

### Testing

- Integration tests that simulate a sequence of messages forming a deal lifecycle (initial inquiry, qualification call follow-up, proposal discussion, negotiation, close) and verify that the deal progresses through stages correctly
- Test that customer context accumulates sensibly across multiple messages
- Test out-of-order message processing
- Test that historical events are created with correct categorization

### Deliverables

- Enhanced AI extraction prompts with structured JSON output schemas
- Deal creation and stage transition logic
- Customer state update pipeline
- Historical event extraction and storage
- Context accumulation strategy (incremental updates to customer summaries)
- Optimistic locking for concurrent state updates

---

## Phase 5 — Embeddings + Vector Storage

### Goal

Make all communications and historical events searchable via natural language. This is the retrieval foundation that the AI chat interface (Phase 7) will depend on.

### Scope

#### Embedding Service

Build a standalone service (or module within the backend) that generates vector embeddings. This service calls OpenAI's `text-embedding-3-small` API, which produces 1536-dimensional vectors. The service should handle batching (OpenAI supports up to 2048 inputs per request), rate limiting, and retries. It should be idempotent — if a message already has an embedding, skip it.

#### Message Embedding Pipeline

Integrate embedding generation into the message processing pipeline. After a message is classified and processed (Phase 3/4), it is also embedded. The embedding is stored directly on the message row in the `embedding` column (pgvector `vector(1536)` type). For messages that were processed before this phase was implemented, run a backfill job that iterates through all un-embedded messages and generates their embeddings.

#### Historical Event Embedding

Historical events should also be embedded so they are discoverable via semantic search. The text being embedded should include the event description and enough context to make the embedding meaningful (e.g., "Customer: Acme Corp — Budget approved for $50k annual contract — January 2025"). Store the embedding on the historical event row.

#### Search API

Build a search API endpoint that accepts a natural language query, embeds it using the same model, and performs a cosine similarity search against the message and historical event embeddings. The search should be scoped to the authenticated user's data (enforced by the same scoping middleware from Phase 1). Return results ranked by similarity score, with each result including the matched text, the similarity score, the parent conversation ID (so the UI can link to the full conversation), and the associated customer/deal if applicable. Support optional filters: date range, customer, source type (email or message), minimum similarity threshold.

#### Hybrid Search

Some queries are better served by keyword search than semantic search (e.g., searching for a specific company name or email address). Implement a hybrid approach that combines pgvector similarity search with PostgreSQL full-text search (`tsvector`). Score and merge results from both methods. The weighting between semantic and keyword results can be tuned over time, but a reasonable starting point is to use keyword results when the query looks like a name or identifier and semantic results for natural language questions.

### Testing

- Integration tests that embed sample messages, perform similarity searches, and verify that relevant messages rank higher than irrelevant ones
- Test that search results are properly scoped by user
- Test the backfill job processes all un-embedded messages without duplicating work
- Test hybrid search ranking

### Deliverables

- Embedding service with OpenAI integration
- Message and historical event embedding pipeline
- Backfill job for existing data
- Search API with similarity search, filtering, and pagination
- Hybrid search combining semantic and keyword results
- pgvector index configuration for query performance

---

## Phase 6 — Web Application Core Views

### Goal

Build the primary user interface. This is where the user spends their time — viewing their pipeline, managing customers, browsing conversations, and searching across their communications.

### Scope

#### Dashboard

The landing page after login. Shows a summary of the user's sales activity: active deals grouped by pipeline stage (a kanban-style board or column view), deals with overdue next steps highlighted, recently updated customers, and a quick-stats bar (total active deals, total pipeline value, deals closing this month). This view should answer the question "what does my sales world look like right now?" at a glance.

#### Customer List and Detail

A searchable, filterable list of all customers. Filters include lifecycle stage, last communication date, and whether they have active deals. Clicking a customer opens a detail view showing their lifecycle stage, AI-generated relationship context summary, list of deals (active and historical), recent communications timeline, and historical events. The user should be able to edit customer information (name, company, contact details) and manually adjust the lifecycle stage if the AI got it wrong.

#### Deal Pipeline View

A focused view on deals. Two display modes: a kanban board (columns by stage, cards for deals, drag-to-move between stages) and a list/table view with sorting and filtering. Each deal card shows the customer name, deal value, days in current stage, and next steps preview. Clicking a deal opens a detail panel showing full next steps, open questions, timeline of stage transitions, and related communications. The user should be able to manually edit deal details, move deals between stages, and close deals (won or lost) with notes.

#### Conversation Browser

A view for browsing conversations. Shows a list of conversations grouped by customer, with the most recent first. Clicking a conversation shows the full message thread in chronological order, styled to visually distinguish inbound vs. outbound messages (similar to an email client or chat view). The user should be able to see which customer and deal (if any) a conversation is linked to, and manually re-link if the AI assigned it incorrectly.

#### Global Search

A search bar accessible from any view (consider a command palette style, which shadcn supports well). Accepts natural language queries, calls the search API from Phase 5, and displays results with snippets and links to the source conversation. Search results should show which customer and deal they relate to, making it easy to navigate from a search hit to the full context.

#### AI Classification Review Queue

A view showing messages that the AI classified with low confidence (from Phase 3). The user can confirm or correct classifications, link messages to the correct customer, or mark them as non-customer communications. This feedback should be stored and used to improve the system's accuracy over time.

#### Settings and Configuration

User settings for sync preferences (sync interval, email/phone exclusion list), notification preferences, and deal pipeline stage customization (allow users to rename or reorder stages to match their sales process). Organization settings for the super admin.

### Testing

- Component tests for critical UI interactions (deal stage drag-and-drop, search, classification review)
- API integration tests for all frontend data flows
- Responsive design verification (the app should work well on laptop screens and large monitors)

### Deliverables

- Dashboard with pipeline overview and quick stats
- Customer list and detail views
- Deal pipeline (kanban + table)
- Conversation browser with thread view
- Global search with semantic results
- Classification review queue
- Settings and configuration screens
- React Router setup with authenticated routes

---

## Phase 7 — AI Chat Interface

### Goal

Add a conversational assistant that the user can interact with to ask questions about their sales pipeline, customer relationships, and communication history. This is the "intelligent" layer that transforms raw data into actionable guidance.

### Scope

#### Chat UI

A chat panel in the web app — either a sidebar that can be toggled from any page or a dedicated chat view. The UI should support streaming responses (server-sent events or WebSocket) so the user sees the AI's response as it's generated, not after a multi-second wait. The chat should maintain conversation history within a session so the user can ask follow-up questions. Message styling should clearly distinguish user messages from AI responses.

#### Query Router

When the user asks a question, the backend needs to determine the retrieval strategy before sending anything to the LLM. Not every question requires the same approach. The query router classifies the user's question into one of several categories.

Structured queries are questions answerable from the database schema: "how many active deals do I have," "what deals are in the proposal stage," "what's my total pipeline value," "which deals have overdue next steps." These translate to SQL queries against the deals and customers tables.

Semantic searches are questions about historical context or communication content: "what did Sarah at Acme say about their timeline," "have I discussed pricing with anyone at TechCorp," "what concerns has John raised." These use the vector search from Phase 5.

Hybrid queries need both: "which of my active deals have had budget objections" requires a structured query for active deals and a semantic search for budget-related communications within those deals.

The router can itself be an LLM call (a lightweight, fast classification prompt) or a rules-based system that looks for keywords and patterns. Start with rules-based and upgrade to LLM-based if needed.

#### Context Assembly

After retrieval, the backend assembles a context package for the LLM. This includes the retrieved data (query results, relevant messages, customer state), the user's question, and a system prompt that instructs the AI to answer based on the provided context, cite specific communications when relevant, and acknowledge when it doesn't have enough information rather than guessing. The context package should be sized carefully to stay within token limits — prioritize the most relevant retrieved items and truncate if necessary.

#### Response Generation

Send the assembled context to OpenRouter for response generation. Stream the response back to the frontend via SSE. The response should be natural language with references to specific customers, deals, and conversations where applicable. When the AI mentions a specific conversation or message, the frontend should render it as a clickable link that navigates to the conversation browser view.

#### Suggested Questions

When the user first opens the chat (or when the pipeline state changes significantly), show suggested questions based on their current data. Examples: "You have 3 deals with overdue next steps — want to review them?" or "You haven't communicated with Acme Corp in 2 weeks — should we draft a check-in?" This makes the chat feel proactive rather than purely reactive.

### Testing

- Test the query router with a variety of question types to ensure correct classification
- Test context assembly stays within token limits
- Integration test the full pipeline: question → route → retrieve → assemble → generate → stream
- Test chat session history is maintained across follow-up questions

### Deliverables

- Chat UI with streaming responses
- Query router (rules-based initially)
- Context assembly pipeline
- SSE/WebSocket streaming endpoint
- Suggested questions engine
- Clickable references in AI responses linking to source data

---

## Phase 8 — Refinement + Proactive Intelligence

### Goal

Move from reactive (user asks, system answers) to proactive (system identifies opportunities and risks and surfaces them). Also polish the overall experience based on real usage.

### Scope

#### Proactive Alerts and Suggestions

A notification system that surfaces actionable insights without the user asking. Stale deals (no communication in X days, configurable per stage), overdue next steps, customers who have gone quiet, deals where the AI detects risk signals (competitor mentions, negative sentiment trends), and follow-up reminders based on commitments made in conversations ("you told Sarah you'd send the proposal by Friday — it's Thursday"). These surface as a notification feed on the dashboard and optionally as daily email digests.

#### User Feedback Loop

Let users correct AI outputs throughout the application. When viewing a customer, they can fix the lifecycle stage and the correction is noted. When viewing a deal, they can override the AI's stage assignment. When reviewing a message classification, they can confirm or reject. All corrections are stored in a feedback table that can later be used for prompt optimization or fine-tuning. Track accuracy metrics: what percentage of classifications are confirmed vs. corrected.

#### Contact Exclusion List

Allow users to explicitly mark email addresses or phone numbers as "never process." These contacts are filtered out before messages enter the queue. This handles the personal contacts, family, and irrelevant senders that shouldn't be in the sales pipeline. The exclusion list is configurable from the settings page.

#### Analytics Dashboard

Add a secondary dashboard focused on metrics: deals won and lost over time, average deal cycle time by stage, conversion rates between stages, communication volume trends, and pipeline velocity. These are straightforward aggregation queries against the deals and messages tables, displayed as charts. This gives users insight into their sales performance over time, not just the current snapshot.

#### Performance Optimization

By this phase, the system has been running with real data and real usage patterns. Optimize based on what you've observed. Common areas include pgvector index tuning (IVFFlat vs. HNSW, depending on data volume), query optimization for the dashboard (materialized views or caching for aggregate stats), and embedding batch processing optimization.

### Testing

- Test proactive alert logic (stale deal detection, overdue next steps)
- Test feedback storage and accuracy metrics calculation
- Test exclusion list filtering in the ingestion pipeline
- Performance benchmarks for search and dashboard queries at realistic data volumes

### Deliverables

- Proactive alert engine with configurable thresholds
- Notification feed UI
- User feedback collection and accuracy tracking
- Contact exclusion list management
- Analytics dashboard with key sales metrics
- Performance optimizations based on real usage data

---

## Phase 9 — Future Expansion

### Goal

Extend the platform's data sources and enable collaboration within organizations. Each item here is a substantial effort and should be scoped as its own project when the time comes.

### Scope

#### Call Transcript Ingestion

Integrate with call recording and transcription services (e.g., Fireflies.ai, Otter.ai, Gong, or a custom solution using Whisper). Call transcripts are rich data sources for deal intelligence — they contain nuance that email often misses. The challenge is transcript length (a 30-minute call produces thousands of words), which affects both AI processing costs and embedding strategy. Transcripts will likely need to be chunked into segments for embedding, with each segment linked back to a timestamp in the call. The ingestion pipeline would need a new source adapter but should flow through the same classification and extraction pipeline as email and messages.

#### Chat Application Integration (Teams, Slack)

Integrate with Microsoft Teams and/or Slack to capture sales-relevant conversations happening in chat platforms. Unlike the local database approach for Mail and iMessage, these require OAuth-based API integrations. Teams uses the Microsoft Graph API, and Slack has its own API with event subscriptions. Both support webhook-based real-time message delivery, which would replace the polling-based sync model used for local databases. The data would flow into the same message and conversation tables, with a new source type, and through the same processing pipeline.

#### Cross-User Sharing Within Organizations

This is the most architecturally complex future feature. Currently, all data is siloed by user. Sharing requires several design decisions: what is shared (customers, deals, conversations, or all three), how is sharing controlled (per-customer, per-deal, or blanket org-wide visibility), how are conflicts handled (two users both tracking the same customer separately — do their records merge?), and what about confidentiality (a user may have communicated sensitive information that shouldn't be visible to colleagues). A reasonable starting approach is opt-in sharing at the customer level: a user explicitly shares a customer with specific colleagues, and only the shared customer's data (not all of the sharing user's communications) becomes visible. This requires a permissions model layered on top of the existing scoping middleware.

#### Mobile Experience

A mobile-optimized version of the web app (or a dedicated React Native app) for quick pipeline checks and AI chat on the go. Sales professionals are often away from their desks and need to quickly look up a customer before a meeting or check what deals need attention today. The AI chat interface is particularly well-suited to mobile — a quick question and answer without needing to navigate a complex UI.

---

## Technical Decisions Log

This section records key architectural decisions made during planning so that future contributors understand the reasoning.

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Local sync app framework | Go + Wails | Native performance for SQLite reading, Go concurrency for background sync, lightweight UI without Electron overhead |
| Backend language | Go | Consistency with sync app, strong concurrency model, team familiarity |
| Primary database | PostgreSQL + pgvector | Single database for structured data and vector search avoids cross-database complexity; pgvector handles expected scale (thousands to low millions of embeddings) |
| Job queue | River (Postgres-backed) | No additional infrastructure, transactional guarantees with main data store, full SQL visibility into queue state |
| AI inference | OpenRouter (DeepSeek / Qwen) | Access to premium open-source models, single API for multiple model options, cost-effective |
| Embedding model | OpenAI text-embedding-3-small | Proven quality, low cost at scale, 1536-dim vectors work well with pgvector, stable API |
| Frontend | React + TypeScript + shadcn/ui | Large ecosystem, strong chat UI patterns, shadcn provides customizable accessible components |
| Multi-tenancy | Org + user scoped, user-siloed | Privacy-first approach; easier to relax isolation later than to add it |
| Data retention | Store all communications, classify but never discard | AI classification is imperfect; retaining everything allows reclassification and prevents data loss |
| Conversation threading | Email: header-based; iMessage: chat ID + time gap | Email threads have reliable headers; iMessage needs heuristic boundaries |

---

## Appendix: Data Model Summary

```
organizations
├── users
│   ├── customers
│   │   ├── deals
│   │   │   └── (next_steps, questions, stage_history)
│   │   ├── historical_events (with vector embeddings)
│   │   └── contact_info (emails, phone_numbers)
│   ├── conversations
│   │   └── messages (with vector embeddings)
│   ├── classification_reviews
│   └── user_feedback
└── settings
```

All tables scoped by `organization_id` and `user_id`. Messages and historical events carry vector embeddings for semantic search via pgvector.
