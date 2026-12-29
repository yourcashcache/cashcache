-- +goose Up
ALTER TABLE accounts ADD COLUMN linked_liability_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL;

CREATE TABLE goals (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    target_cents BIGINT NOT NULL DEFAULT 0,
    current_cents BIGINT NOT NULL DEFAULT 0,
    target_date TEXT,
    account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS goals;
ALTER TABLE accounts DROP COLUMN IF EXISTS linked_liability_account_id;
