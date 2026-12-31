-- +goose Up
CREATE TABLE IF NOT EXISTS investment_lots (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    security_id TEXT NOT NULL REFERENCES securities(id) ON DELETE CASCADE,
    acquired_date TEXT NOT NULL,
    quantity_micros INTEGER NOT NULL,
    remaining_micros INTEGER NOT NULL,
    cost_basis_cents INTEGER NOT NULL,
    source TEXT NOT NULL DEFAULT 'manual',
    notes TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_investment_lots_acc_sec ON investment_lots(account_id, security_id, acquired_date ASC);

CREATE TABLE IF NOT EXISTS documents (
    id TEXT PRIMARY KEY,
    owner_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    sha256_hex TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    notes TEXT,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_documents_entity ON documents(entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_documents_owner ON documents(owner_user_id);

-- +goose Down
DROP INDEX IF EXISTS idx_documents_owner;
DROP INDEX IF EXISTS idx_documents_entity;
DROP TABLE IF EXISTS documents;
DROP INDEX IF EXISTS idx_investment_lots_acc_sec;
DROP TABLE IF EXISTS investment_lots;
