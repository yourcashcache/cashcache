-- +goose Up
ALTER TABLE accounts ADD COLUMN ownership_pct DOUBLE PRECISION NOT NULL DEFAULT 100.0;
ALTER TABLE accounts ADD COLUMN property_address TEXT;
ALTER TABLE accounts ADD COLUMN valuation_provider TEXT;
ALTER TABLE accounts ADD COLUMN valuation_low_cents BIGINT;
ALTER TABLE accounts ADD COLUMN valuation_high_cents BIGINT;
ALTER TABLE accounts ADD COLUMN last_valuation_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE accounts DROP COLUMN IF EXISTS last_valuation_at;
ALTER TABLE accounts DROP COLUMN IF EXISTS valuation_high_cents;
ALTER TABLE accounts DROP COLUMN IF EXISTS valuation_low_cents;
ALTER TABLE accounts DROP COLUMN IF EXISTS valuation_provider;
ALTER TABLE accounts DROP COLUMN IF EXISTS property_address;
ALTER TABLE accounts DROP COLUMN IF EXISTS ownership_pct;
