-- +goose Up
ALTER TABLE securities DROP CONSTRAINT IF EXISTS securities_security_type_check;
ALTER TABLE securities ADD CONSTRAINT securities_security_type_check
    CHECK (security_type IN ('equity', 'etf', 'mutual_fund', 'bond', 'cash', 'crypto', 'commodity', 'other'));

ALTER TABLE securities DROP CONSTRAINT IF EXISTS securities_asset_class_check;
ALTER TABLE securities ADD CONSTRAINT securities_asset_class_check
    CHECK (asset_class IN ('us_equity', 'intl_equity', 'fixed_income', 'cash', 'crypto', 'alternatives', 'unclassified'));

UPDATE securities
SET asset_class = 'crypto'
WHERE security_type = 'crypto'
   OR UPPER(TRIM(COALESCE(ticker, ''))) IN (
       'IBIT', 'FBTC', 'BITB', 'ARKB', 'GBTC', 'ETHA', 'FETH', 'ETHE',
       'BTC', 'BTC-USD', 'ETH', 'ETH-USD', 'SOL', 'SOL-USD'
   );

-- +goose Down
UPDATE securities SET asset_class = 'alternatives' WHERE asset_class = 'crypto';
UPDATE securities SET security_type = 'other' WHERE security_type = 'commodity';

ALTER TABLE securities DROP CONSTRAINT IF EXISTS securities_security_type_check;
ALTER TABLE securities ADD CONSTRAINT securities_security_type_check
    CHECK (security_type IN ('equity', 'etf', 'mutual_fund', 'bond', 'cash', 'crypto', 'other'));

ALTER TABLE securities DROP CONSTRAINT IF EXISTS securities_asset_class_check;
ALTER TABLE securities ADD CONSTRAINT securities_asset_class_check
    CHECK (asset_class IN ('us_equity', 'intl_equity', 'fixed_income', 'cash', 'alternatives', 'unclassified'));
