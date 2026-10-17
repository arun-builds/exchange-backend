-- +goose Up
-- Full schema: trading symbols, raw market ticks, raw trade prints and
-- pre-aggregated 1-minute / 1-hour / 1-week candlestick views.
--
-- Symbols and market ticks back the /symbols and /ticks API endpoints.
-- Trade prints land in trade_prices via the db service, which pops the
-- "db_processor" Redis queue; the klines_* views aggregate them per market
-- and are refreshed by the db cron, then read by GET /api/v1/klines.

CREATE EXTENSION IF NOT EXISTS timescaledb CASCADE;

CREATE TABLE IF NOT EXISTS symbols (
    id SERIAL PRIMARY KEY,
    name VARCHAR(20) NOT NULL UNIQUE,
    base_currency VARCHAR(10) NOT NULL,
    quote_currency VARCHAR(10) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS market_ticks (
    time TIMESTAMPTZ NOT NULL,
    symbol VARCHAR(20) NOT NULL,
    price NUMERIC(18, 8) NOT NULL,
    volume NUMERIC(18, 8) NOT NULL
);

SELECT create_hypertable('market_ticks', 'time', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS idx_market_ticks_symbol_time ON market_ticks (symbol, time DESC);

CREATE TABLE IF NOT EXISTS trade_prices (
    time TIMESTAMPTZ NOT NULL,
    price DOUBLE PRECISION,
    volume DOUBLE PRECISION,
    market VARCHAR(20)
);

SELECT create_hypertable('trade_prices', 'time', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS idx_trade_prices_market_time ON trade_prices (market, time DESC);

CREATE MATERIALIZED VIEW IF NOT EXISTS klines_1m AS
SELECT
    time_bucket('1 minute', time) AS bucket,
    first(price, time) AS open,
    max(price) AS high,
    min(price) AS low,
    last(price, time) AS close,
    sum(volume) AS volume,
    market
FROM trade_prices
GROUP BY bucket, market;

CREATE MATERIALIZED VIEW IF NOT EXISTS klines_1h AS
SELECT
    time_bucket('1 hour', time) AS bucket,
    first(price, time) AS open,
    max(price) AS high,
    min(price) AS low,
    last(price, time) AS close,
    sum(volume) AS volume,
    market
FROM trade_prices
GROUP BY bucket, market;

CREATE MATERIALIZED VIEW IF NOT EXISTS klines_1w AS
SELECT
    time_bucket('1 week', time) AS bucket,
    first(price, time) AS open,
    max(price) AS high,
    min(price) AS low,
    last(price, time) AS close,
    sum(volume) AS volume,
    market
FROM trade_prices
GROUP BY bucket, market;

-- +goose Down
DROP MATERIALIZED VIEW IF EXISTS klines_1w;
DROP MATERIALIZED VIEW IF EXISTS klines_1h;
DROP MATERIALIZED VIEW IF EXISTS klines_1m;
DROP TABLE IF EXISTS trade_prices;
DROP TABLE IF EXISTS market_ticks;
DROP TABLE IF EXISTS symbols;
