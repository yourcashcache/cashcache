-- +goose Up
ALTER TABLE provider_connections ADD COLUMN sync_enabled BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE provider_connections DROP COLUMN IF EXISTS sync_enabled;
