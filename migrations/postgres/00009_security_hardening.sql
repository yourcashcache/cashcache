-- +goose Up
ALTER TABLE users ADD COLUMN last_totp_step BIGINT NOT NULL DEFAULT 0;

ALTER TABLE sessions ADD COLUMN last_seen_at TIMESTAMPTZ;
ALTER TABLE sessions ADD COLUMN locked_at TIMESTAMPTZ;
ALTER TABLE sessions ADD COLUMN auth_at TIMESTAMPTZ;

CREATE TABLE passkey_credentials (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id TEXT NOT NULL UNIQUE,
    public_key TEXT NOT NULL,
    alg INTEGER NOT NULL,
    label TEXT NOT NULL,
    sign_count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ
);
CREATE INDEX idx_passkey_credentials_user_id ON passkey_credentials(user_id);

-- +goose Down
DROP TABLE IF EXISTS passkey_credentials;
ALTER TABLE sessions DROP COLUMN IF EXISTS auth_at;
ALTER TABLE sessions DROP COLUMN IF EXISTS locked_at;
ALTER TABLE sessions DROP COLUMN IF EXISTS last_seen_at;
ALTER TABLE users DROP COLUMN IF EXISTS last_totp_step;
