CREATE TABLE device_pairing_codes (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    consumed_device_id uuid
);

CREATE INDEX device_pairing_codes_user_idx
    ON device_pairing_codes(user_id, created_at DESC);

CREATE TABLE sync_devices (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL DEFAULT '',
    hostname text NOT NULL DEFAULT '',
    platform text NOT NULL DEFAULT '',
    app_version text NOT NULL DEFAULT '',
    token_hash text NOT NULL UNIQUE,
    last_used_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sync_devices_user_idx
    ON sync_devices(user_id, created_at DESC);

CREATE INDEX sync_devices_active_user_idx
    ON sync_devices(user_id, created_at DESC)
    WHERE revoked_at IS NULL;

ALTER TABLE device_pairing_codes
    ADD CONSTRAINT device_pairing_codes_consumed_device_fk
    FOREIGN KEY (consumed_device_id) REFERENCES sync_devices(id) ON DELETE SET NULL;
