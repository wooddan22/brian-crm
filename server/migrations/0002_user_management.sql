ALTER TABLE users
    ADD COLUMN name text NOT NULL DEFAULT '',
    ADD COLUMN company text NOT NULL DEFAULT '',
    ADD COLUMN phone text NOT NULL DEFAULT '',
    ADD COLUMN notes text NOT NULL DEFAULT '',
    ADD COLUMN role text NOT NULL DEFAULT 'user' CHECK (role IN ('super_admin', 'user')),
    ADD COLUMN active boolean NOT NULL DEFAULT true,
    ADD COLUMN normalized_email text GENERATED ALWAYS AS (lower(btrim(email))) STORED;

UPDATE users
SET name = display_name
WHERE name = '' AND display_name <> '';

CREATE UNIQUE INDEX users_normalized_email_unique
    ON users(normalized_email);

CREATE TABLE user_invitations (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    normalized_email text GENERATED ALWAYS AS (lower(btrim(email))) STORED,
    role text NOT NULL DEFAULT 'user' CHECK (role IN ('super_admin', 'user')),
    token_hash text NOT NULL UNIQUE,
    invited_by_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'revoked')),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    revoked_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX user_invitations_pending_normalized_email_unique
    ON user_invitations(normalized_email)
    WHERE status = 'pending';

CREATE INDEX user_invitations_invited_by_user_idx
    ON user_invitations(invited_by_user_id);
