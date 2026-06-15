ALTER TABLE users
    ADD COLUMN default_timezone text NOT NULL DEFAULT '';

CREATE TABLE conversations (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL,
    source_system text NOT NULL DEFAULT '',
    source_account text NOT NULL DEFAULT '',
    source_kind text NOT NULL DEFAULT '',
    source_thread_id text NOT NULL DEFAULT '',
    source_chat_id text NOT NULL DEFAULT '',
    fallback_key text NOT NULL DEFAULT '',
    normalized_subject text NOT NULL DEFAULT '',
    participant_summary_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    header_message_ids_json jsonb NOT NULL DEFAULT '[]'::jsonb,
    first_message_at timestamptz,
    last_message_at timestamptz,
    message_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX conversations_user_source_idx
    ON conversations(user_id, source_system, source_account, source_kind);

CREATE INDEX conversations_user_chat_idx
    ON conversations(user_id, source_system, source_account, source_chat_id)
    WHERE source_chat_id <> '';

CREATE INDEX conversations_user_thread_idx
    ON conversations(user_id, source_system, source_account, source_thread_id)
    WHERE source_thread_id <> '';

ALTER TABLE communications
    ADD COLUMN conversation_id uuid REFERENCES conversations(id),
    ADD COLUMN source_kind text,
    ADD COLUMN direction text,
    ADD COLUMN occurred_at timestamptz,
    ADD COLUMN source_occurred_at text NOT NULL DEFAULT '',
    ADD COLUMN source_timezone text NOT NULL DEFAULT '',
    ADD COLUMN timestamp_confidence text,
    ADD COLUMN source_chat_id text NOT NULL DEFAULT '',
    ADD COLUMN participant_handles_json jsonb NOT NULL DEFAULT '[]'::jsonb;

INSERT INTO conversations (
    id,
    user_id,
    organization_id,
    source_system,
    source_account,
    source_kind,
    source_thread_id,
    normalized_subject,
    participant_summary_json,
    header_message_ids_json,
    first_message_at,
    last_message_at,
    message_count,
    created_at,
    updated_at
)
SELECT
    gen_random_uuid(),
    user_id,
    organization_id,
    source_system,
    source_account,
    'email',
    source_thread_id,
    lower(btrim(subject)),
    '[]'::jsonb,
    '[]'::jsonb,
    COALESCE(received_at, sent_at, created_at),
    COALESCE(received_at, sent_at, created_at),
    1,
    created_at,
    updated_at
FROM communications
WHERE conversation_id IS NULL;

UPDATE communications c
SET conversation_id = conv.id,
    source_kind = 'email',
    direction = 'inbound',
    occurred_at = COALESCE(c.received_at, c.sent_at, c.created_at),
    timestamp_confidence = 'server_fallback'
FROM conversations conv
WHERE c.conversation_id IS NULL
  AND conv.user_id = c.user_id
  AND conv.source_system = c.source_system
  AND conv.source_account = c.source_account
  AND conv.first_message_at = COALESCE(c.received_at, c.sent_at, c.created_at)
  AND conv.created_at = c.created_at;

ALTER TABLE communications
    ALTER COLUMN conversation_id SET NOT NULL,
    ALTER COLUMN source_kind SET NOT NULL,
    ALTER COLUMN direction SET NOT NULL,
    ALTER COLUMN occurred_at SET NOT NULL,
    ALTER COLUMN timestamp_confidence SET NOT NULL,
    ADD CONSTRAINT communications_source_kind_check CHECK (source_kind IN ('email', 'imessage')),
    ADD CONSTRAINT communications_direction_check CHECK (direction IN ('inbound', 'outbound')),
    ADD CONSTRAINT communications_timestamp_confidence_check CHECK (timestamp_confidence IN ('exact', 'timezone_inferred', 'server_fallback'));

CREATE INDEX communications_user_conversation_idx
    ON communications(user_id, conversation_id, occurred_at);

CREATE INDEX communications_user_occurred_idx
    ON communications(user_id, occurred_at DESC);
