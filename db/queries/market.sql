-- name: CreateSymbol :one
INSERT INTO symbols (name, base_currency, quote_currency, is_active)
VALUES ($1, $2, $3, $4)
RETURNING id, name, base_currency, quote_currency, is_active, created_at;

-- name: ListActiveSymbols :many
SELECT id, name, base_currency, quote_currency, is_active, created_at
FROM symbols
WHERE is_active = TRUE
ORDER BY name ASC;

-- name: InsertMarketTick :exec
INSERT INTO market_ticks (time, symbol, price, volume)
VALUES ($1, $2, $3, $4);

-- name: GetLatestTicks :many
SELECT time, symbol, price, volume
FROM market_ticks
WHERE symbol = $1
ORDER BY time DESC
LIMIT $2;
