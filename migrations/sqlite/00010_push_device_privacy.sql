-- +goose Up
ALTER TABLE push_subscriptions ADD COLUMN privacy_mode INTEGER;

-- +goose Down
-- SQLite column drop intentionally omitted for compatibility.
