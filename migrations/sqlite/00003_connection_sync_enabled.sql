-- +goose Up
ALTER TABLE provider_connections ADD COLUMN sync_enabled INTEGER NOT NULL DEFAULT 1;

-- +goose Down
SELECT 1;
