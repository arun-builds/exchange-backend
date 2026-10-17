-- Raw trade prints backing the klines_* materialized views.
-- Written by the db service, which pops the "db_processor" Redis queue
-- on TRADE_ADDED.

-- name: InsertTradePrice :exec
INSERT INTO trade_prices (time, price, volume, market)
VALUES ($1, $2, $3, $4);

-- name: GetKlines1m :many
SELECT
    bucket::timestamptz AS bucket,
    open::float8 AS open,
    high::float8 AS high,
    low::float8 AS low,
    close::float8 AS close,
    volume::float8 AS volume
FROM klines_1m
WHERE market = $1 AND bucket >= $2 AND bucket <= $3
ORDER BY bucket ASC;

-- name: GetKlines1h :many
SELECT
    bucket::timestamptz AS bucket,
    open::float8 AS open,
    high::float8 AS high,
    low::float8 AS low,
    close::float8 AS close,
    volume::float8 AS volume
FROM klines_1h
WHERE market = $1 AND bucket >= $2 AND bucket <= $3
ORDER BY bucket ASC;

-- name: GetKlines1w :many
SELECT
    bucket::timestamptz AS bucket,
    open::float8 AS open,
    high::float8 AS high,
    low::float8 AS low,
    close::float8 AS close,
    volume::float8 AS volume
FROM klines_1w
WHERE market = $1 AND bucket >= $2 AND bucket <= $3
ORDER BY bucket ASC;
