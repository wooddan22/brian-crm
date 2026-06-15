ALTER TABLE users
    ADD COLUMN cognito_sub text NOT NULL DEFAULT '';

CREATE UNIQUE INDEX users_cognito_sub_unique
    ON users(cognito_sub)
    WHERE cognito_sub <> '';
