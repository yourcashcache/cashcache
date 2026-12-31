-- +goose Up
CREATE TABLE IF NOT EXISTS market_prices (
    symbol TEXT NOT NULL,
    price_date TEXT NOT NULL,
    close_micros BIGINT NOT NULL,
    adj_close_micros BIGINT,
    currency TEXT NOT NULL DEFAULT 'USD',
    source TEXT NOT NULL DEFAULT 'yahoo',
    fetched_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (symbol, price_date)
);
CREATE INDEX IF NOT EXISTS idx_market_prices_symbol_date ON market_prices(symbol, price_date DESC);

-- +goose Down
DROP TABLE IF EXISTS market_prices;
