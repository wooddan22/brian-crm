CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL UNIQUE,
    display_name text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_model_settings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL DEFAULT 'openrouter',
    model text NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX ai_model_settings_one_default_per_user
    ON ai_model_settings(user_id)
    WHERE is_default;

CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    domain text NOT NULL DEFAULT '',
    lifecycle_status text NOT NULL CHECK (lifecycle_status IN ('prospect', 'customer', 'lost')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX organizations_user_status_idx ON organizations(user_id, lifecycle_status);
CREATE INDEX organizations_user_domain_idx ON organizations(user_id, lower(domain)) WHERE domain <> '';

CREATE TABLE people (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    primary_organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL,
    email text NOT NULL,
    display_name text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, email)
);

CREATE INDEX people_user_primary_org_idx ON people(user_id, primary_organization_id);

CREATE TABLE organization_people (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    person_id uuid NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    role text NOT NULL DEFAULT '',
    source text NOT NULL DEFAULT 'ai',
    confidence double precision NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, person_id)
);

CREATE INDEX organization_people_user_person_idx ON organization_people(user_id, person_id);

CREATE TABLE deals (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'won', 'lost')),
    stage text NOT NULL DEFAULT '',
    value_cents bigint,
    currency_code char(3) NOT NULL DEFAULT 'USD',
    expected_close_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX deals_user_org_idx ON deals(user_id, organization_id);
CREATE INDEX deals_user_status_idx ON deals(user_id, status);

CREATE TABLE deal_people (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    deal_id uuid NOT NULL REFERENCES deals(id) ON DELETE CASCADE,
    person_id uuid NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    role text NOT NULL DEFAULT '',
    source text NOT NULL DEFAULT 'ai',
    confidence double precision NOT NULL DEFAULT 0,
    active_from timestamptz NOT NULL DEFAULT now(),
    active_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX deal_people_active_idx ON deal_people(user_id, deal_id, active_until);
CREATE INDEX deal_people_person_idx ON deal_people(user_id, person_id);

CREATE TABLE communications (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL,
    deal_id uuid REFERENCES deals(id) ON DELETE SET NULL,
    source_system text NOT NULL,
    source_account text NOT NULL DEFAULT '',
    source_mailbox text NOT NULL DEFAULT '',
    source_message_id text NOT NULL,
    source_thread_id text NOT NULL DEFAULT '',
    subject text NOT NULL DEFAULT '',
    from_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    to_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    cc_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    bcc_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    body_text text NOT NULL DEFAULT '',
    body_html text NOT NULL DEFAULT '',
    raw_headers_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    sent_at timestamptz,
    received_at timestamptz,
    processing_status text NOT NULL DEFAULT 'pending' CHECK (processing_status IN ('pending', 'processing', 'processed', 'failed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source_system, source_account, source_message_id)
);

CREATE INDEX communications_user_received_idx ON communications(user_id, received_at DESC);
CREATE INDEX communications_user_processing_idx ON communications(user_id, processing_status, created_at);
CREATE INDEX communications_org_idx ON communications(user_id, organization_id);
CREATE INDEX communications_deal_idx ON communications(user_id, deal_id);

CREATE TABLE communication_people (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    communication_id uuid NOT NULL REFERENCES communications(id) ON DELETE CASCADE,
    person_id uuid NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('from', 'to', 'cc', 'bcc')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (communication_id, person_id, role)
);

CREATE INDEX communication_people_person_idx ON communication_people(user_id, person_id);

CREATE TABLE communication_chunks (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    communication_id uuid NOT NULL REFERENCES communications(id) ON DELETE CASCADE,
    chunk_index integer NOT NULL,
    content text NOT NULL,
    embedding_model text NOT NULL DEFAULT '',
    embedding vector,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (communication_id, chunk_index)
);

CREATE INDEX communication_chunks_user_comm_idx ON communication_chunks(user_id, communication_id);
-- The embedding column intentionally starts dimension-flexible because model
-- choice is user-configurable through OpenRouter. Add model-specific expression
-- indexes once the first embedding model contract is chosen.

CREATE TABLE ai_triage_results (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    communication_id uuid NOT NULL REFERENCES communications(id) ON DELETE CASCADE,
    outcome text NOT NULL CHECK (outcome IN ('matched_existing', 'suggested_new', 'needs_review')),
    matched_organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL,
    suggested_organization_name text NOT NULL DEFAULT '',
    matched_deal_id uuid REFERENCES deals(id) ON DELETE SET NULL,
    suggested_deal_name text NOT NULL DEFAULT '',
    matched_person_ids uuid[] NOT NULL DEFAULT '{}',
    suggested_people_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    confidence double precision NOT NULL DEFAULT 0,
    reasoning_summary text NOT NULL DEFAULT '',
    error_message text NOT NULL DEFAULT '',
    model_provider text NOT NULL DEFAULT 'openrouter',
    model_name text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ai_triage_results_comm_idx ON ai_triage_results(user_id, communication_id, created_at DESC);

CREATE TABLE ai_relationship_states (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_type text NOT NULL CHECK (target_type IN ('organization', 'deal')),
    target_id uuid NOT NULL,
    summary text NOT NULL DEFAULT '',
    recommended_next_steps_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    last_communication_at timestamptz,
    confidence double precision NOT NULL DEFAULT 0,
    source_communication_ids uuid[] NOT NULL DEFAULT '{}',
    model_provider text NOT NULL DEFAULT 'openrouter',
    model_name text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, target_type, target_id)
);

CREATE INDEX ai_relationship_states_user_target_idx ON ai_relationship_states(user_id, target_type, target_id);
