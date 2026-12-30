-- +goose Up
ALTER TABLE push_subscriptions ADD COLUMN privacy_mode BOOLEAN;

-- +goose Down
ALTER TABLE push_subscriptions DROP COLUMN IF EXISTS privacy_mode;
