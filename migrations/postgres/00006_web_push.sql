-- +goose Up
CREATE TABLE push_subscriptions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL UNIQUE,
    p256dh_encrypted TEXT NOT NULL,
    auth_encrypted TEXT NOT NULL,
    device_label TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ
);

CREATE INDEX idx_push_subscriptions_user_id ON push_subscriptions(user_id);

CREATE TABLE sent_notifications (
    dedup_key TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_sent_notifications_sent_at ON sent_notifications(sent_at);

-- +goose Down
DROP TABLE IF EXISTS sent_notifications;
DROP TABLE IF EXISTS push_subscriptions;
