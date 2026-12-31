-- +goose Up
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS reviewed_at TEXT;
CREATE INDEX IF NOT EXISTS idx_transactions_reviewed_at ON transactions(reviewed_at, date DESC);

ALTER TABLE categories ADD COLUMN IF NOT EXISTS budget_cadence TEXT NOT NULL DEFAULT 'monthly';
ALTER TABLE categories ADD COLUMN IF NOT EXISTS sinking_target_cents BIGINT;
ALTER TABLE categories ADD COLUMN IF NOT EXISTS sinking_target_date TEXT;

CREATE TABLE IF NOT EXISTS merchant_aliases (
    id TEXT PRIMARY KEY,
    pattern TEXT NOT NULL UNIQUE,
    canonical_name TEXT NOT NULL,
    category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_merchant_aliases_pattern ON merchant_aliases(pattern);

-- +goose Down
DROP INDEX IF EXISTS idx_merchant_aliases_pattern;
DROP TABLE IF EXISTS merchant_aliases;
DROP INDEX IF EXISTS idx_transactions_reviewed_at;
