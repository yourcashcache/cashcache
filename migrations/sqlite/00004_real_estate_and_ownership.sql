-- +goose Up
ALTER TABLE accounts ADD COLUMN ownership_pct REAL NOT NULL DEFAULT 100.0;
ALTER TABLE accounts ADD COLUMN property_address TEXT;
ALTER TABLE accounts ADD COLUMN valuation_provider TEXT;
ALTER TABLE accounts ADD COLUMN valuation_low_cents INTEGER;
ALTER TABLE accounts ADD COLUMN valuation_high_cents INTEGER;
ALTER TABLE accounts ADD COLUMN last_valuation_at TEXT;

-- +goose Down
SELECT 1;
