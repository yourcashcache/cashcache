-- +goose Up
ALTER TABLE users ADD COLUMN encrypted_dek TEXT;
ALTER TABLE users ADD COLUMN dek_version INTEGER NOT NULL DEFAULT 1;

ALTER TABLE provider_connections ADD COLUMN owner_user_id TEXT REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX idx_provider_connections_owner_user_id ON provider_connections(owner_user_id);

-- +goose Down
DROP INDEX IF EXISTS idx_provider_connections_owner_user_id;
ALTER TABLE provider_connections DROP COLUMN IF EXISTS owner_user_id;
ALTER TABLE users DROP COLUMN IF EXISTS dek_version;
ALTER TABLE users DROP COLUMN IF EXISTS encrypted_dek;
