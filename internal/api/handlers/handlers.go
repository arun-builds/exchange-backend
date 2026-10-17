package handlers

import (
	"exchange/internal/api/engine"
	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/redis"
)

// Handler holds shared dependencies for all HTTP handlers (controllers).
// Methods are split by domain across files in this package:
//   - health.go  : GET /health
//   - symbols.go : symbol endpoints
//   - ticks.go   : tick ingest/query + cached ticker endpoints
//   - orderbook.go : order placement/cancellation/open-orders via engine queue
//   - depth.go   : orderbook depth via engine queue
//   - trades.go  : recent trades (stub)
//   - klines.go  : candlestick data from TimescaleDB
//   - tickers.go : ticker list (stub)
type Handler struct {
	Cfg   *config.Config
	DB    *database.DB
	Redis *redis.RedisClient
	// Engine forwards order/depth requests to the matching engine
	// over Redis (LPUSH messages + await reply on clientId channel).
	Engine *engine.Manager
}

// New creates a Handler with the given dependencies.
func New(cfg *config.Config, db *database.DB, redisClient *redis.RedisClient) *Handler {
	h := &Handler{
		Cfg:   cfg,
		DB:    db,
		Redis: redisClient,
	}
	if redisClient != nil && redisClient.Client != nil {
		h.Engine = engine.New(redisClient.Client)
	}
	return h
}
