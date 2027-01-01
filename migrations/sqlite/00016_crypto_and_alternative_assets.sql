-- +goose NO TRANSACTION
-- +goose Up
PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

CREATE TABLE securities_new (
    id TEXT PRIMARY KEY,
    ticker TEXT,
    name TEXT NOT NULL,
    cusip TEXT,
    isin TEXT,
    security_type TEXT NOT NULL DEFAULT 'other' CHECK (security_type IN ('equity', 'etf', 'mutual_fund', 'bond', 'cash', 'crypto', 'commodity', 'other')),
    asset_class TEXT NOT NULL DEFAULT 'unclassified' CHECK (asset_class IN ('us_equity', 'intl_equity', 'fixed_income', 'cash', 'crypto', 'alternatives', 'unclassified')),
    currency TEXT NOT NULL DEFAULT 'USD',
    latest_price_micros INTEGER,
    price_as_of TEXT
);

INSERT INTO securities_new (id, ticker, name, cusip, isin, security_type, asset_class, currency, latest_price_micros, price_as_of)
SELECT id, ticker, name, cusip, isin, security_type, asset_class, currency, latest_price_micros, price_as_of
FROM securities;

DROP TABLE securities;
ALTER TABLE securities_new RENAME TO securities;

CREATE INDEX IF NOT EXISTS idx_securities_ticker ON securities(ticker) WHERE ticker IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_securities_name ON securities(name);

UPDATE securities
SET asset_class = 'crypto'
WHERE security_type = 'crypto'
   OR UPPER(TRIM(COALESCE(ticker, ''))) IN (
       'IBIT', 'FBTC', 'BITB', 'ARKB', 'GBTC', 'ETHA', 'FETH', 'ETHE',
       'BTC', 'BTC-USD', 'ETH', 'ETH-USD', 'SOL', 'SOL-USD'
   );

COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

UPDATE securities SET asset_class = 'alternatives' WHERE asset_class = 'crypto';
UPDATE securities SET security_type = 'other' WHERE security_type = 'commodity';

CREATE TABLE securities_old (
    id TEXT PRIMARY KEY,
    ticker TEXT,
    name TEXT NOT NULL,
    cusip TEXT,
    isin TEXT,
    security_type TEXT NOT NULL DEFAULT 'other' CHECK (security_type IN ('equity', 'etf', 'mutual_fund', 'bond', 'cash', 'crypto', 'other')),
    asset_class TEXT NOT NULL DEFAULT 'unclassified' CHECK (asset_class IN ('us_equity', 'intl_equity', 'fixed_income', 'cash', 'alternatives', 'unclassified')),
    currency TEXT NOT NULL DEFAULT 'USD',
    latest_price_micros INTEGER,
    price_as_of TEXT
);

INSERT INTO securities_old (id, ticker, name, cusip, isin, security_type, asset_class, currency, latest_price_micros, price_as_of)
SELECT id, ticker, name, cusip, isin, security_type, asset_class, currency, latest_price_micros, price_as_of
FROM securities;

DROP TABLE securities;
ALTER TABLE securities_old RENAME TO securities;

CREATE INDEX IF NOT EXISTS idx_securities_ticker ON securities(ticker) WHERE ticker IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_securities_name ON securities(name);

COMMIT;
PRAGMA foreign_keys = ON;
