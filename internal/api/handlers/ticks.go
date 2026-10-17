package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcdb "exchange/internal/database/sqlc"
)

// InsertTickRequest is the payload for POST /api/v1/ticks.
type InsertTickRequest struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Time   *string `json:"time"`
}

// HandleInsertTick handles POST /api/v1/ticks.
// Persists the tick to TimescaleDB, then caches the latest ticker
// and publishes to the market feed via Redis (when available).
func (h *Handler) HandleInsertTick(c *gin.Context) {
	if h.DB == nil {
		WriteError(c, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	var req InsertTickRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx := c.Request.Context()

	var tickTime time.Time
	if req.Time != nil && *req.Time != "" {
		t, err := time.Parse(time.RFC3339, *req.Time)
		if err != nil {
			WriteError(c, http.StatusBadRequest, "invalid time format, expected RFC3339")
			return
		}
		tickTime = t
	} else {
		tickTime = time.Now().UTC()
	}

	var priceNumeric pgtype.Numeric
	if err := priceNumeric.Scan(fmt.Sprintf("%.8f", req.Price)); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid price value")
		return
	}

	var volumeNumeric pgtype.Numeric
	if err := volumeNumeric.Scan(fmt.Sprintf("%.8f", req.Volume)); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid volume value")
		return
	}

	// Persist to TimescaleDB
	err := h.DB.Queries.InsertMarketTick(ctx, sqlcdb.InsertMarketTickParams{
		Time:   pgtype.Timestamptz{Time: tickTime, Valid: true},
		Symbol: req.Symbol,
		Price:  priceNumeric,
		Volume: volumeNumeric,
	})
	if err != nil {
		WriteError(c, http.StatusInternalServerError, fmt.Sprintf("failed to insert market tick: %v", err))
		return
	}

	// Cache latest price and publish to Redis if available
	if h.Redis != nil && h.Redis.Client != nil {
		payload, _ := json.Marshal(gin.H{
			"symbol": req.Symbol,
			"price":  req.Price,
			"volume": req.Volume,
			"time":   tickTime,
		})
		// Cache ticker with 24-hour expiration
		_ = h.Redis.Client.Set(ctx, "ticker:"+req.Symbol, payload, 24*time.Hour).Err()
		// Publish to market tick feed channel
		_ = h.Redis.Client.Publish(ctx, "market:ticks", payload).Err()
	}

	WriteJSON(c, http.StatusCreated, gin.H{
		"message": "tick inserted",
		"symbol":  req.Symbol,
		"time":    tickTime,
		"cached":  h.Redis != nil,
	})
}

// HandleGetTicks handles GET /api/v1/ticks?symbol=BTC-USD.
func (h *Handler) HandleGetTicks(c *gin.Context) {
	if h.DB == nil {
		WriteError(c, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	symbol := c.Query("symbol")
	if symbol == "" {
		WriteError(c, http.StatusBadRequest, "symbol query parameter is required")
		return
	}

	limit := int32(50)
	ticks, err := h.DB.Queries.GetLatestTicks(c.Request.Context(), sqlcdb.GetLatestTicksParams{
		Symbol: symbol,
		Limit:  limit,
	})
	if err != nil {
		WriteError(c, http.StatusInternalServerError, fmt.Sprintf("failed to get ticks: %v", err))
		return
	}

	WriteJSON(c, http.StatusOK, gin.H{
		"symbol": symbol,
		"count":  len(ticks),
		"ticks":  ticks,
	})
}

// HandleGetCachedTicker handles GET /api/v1/ticker?symbol=BTC-USD.
func (h *Handler) HandleGetCachedTicker(c *gin.Context) {
	if h.Redis == nil || h.Redis.Client == nil {
		WriteError(c, http.StatusServiceUnavailable, "redis cache unavailable")
		return
	}

	symbol := c.Query("symbol")
	if symbol == "" {
		WriteError(c, http.StatusBadRequest, "symbol query parameter is required")
		return
	}

	val, err := h.Redis.Client.Get(c.Request.Context(), "ticker:"+symbol).Result()
	if err != nil {
		WriteError(c, http.StatusNotFound, fmt.Sprintf("ticker not found in cache for symbol: %s", symbol))
		return
	}

	var data map[string]any
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		WriteError(c, http.StatusInternalServerError, "failed to decode cached ticker")
		return
	}

	WriteJSON(c, http.StatusOK, data)
}
