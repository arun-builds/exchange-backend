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

const (
	defaultTickLimit = 50
	tickerTTL        = 24 * time.Hour
	tickerKeyPrefix  = "ticker:"
)

// InsertTickRequest is the payload for POST /api/v1/ticks.
type InsertTickRequest struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Time   *string `json:"time"`
}

// HandleInsertTick persists a tick to TimescaleDB, caches the latest ticker in
// Redis, and publishes it on the market feed.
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

	tickTime := time.Now().UTC()
	if req.Time != nil && *req.Time != "" {
		parsed, err := time.Parse(time.RFC3339, *req.Time)
		if err != nil {
			WriteError(c, http.StatusBadRequest, "invalid time format, expected RFC3339")
			return
		}
		tickTime = parsed
	}

	price, err := numericFromFloat(req.Price)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "invalid price value")
		return
	}
	volume, err := numericFromFloat(req.Volume)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "invalid volume value")
		return
	}

	if err := h.DB.Queries.InsertMarketTick(ctx, sqlcdb.InsertMarketTickParams{
		Time:   pgtype.Timestamptz{Time: tickTime, Valid: true},
		Symbol: req.Symbol,
		Price:  price,
		Volume: volume,
	}); err != nil {
		WriteError(c, http.StatusInternalServerError, fmt.Sprintf("failed to insert market tick: %v", err))
		return
	}

	cached := false
	if h.Redis != nil && h.Redis.Client != nil {
		payload, _ := json.Marshal(gin.H{
			"symbol": req.Symbol,
			"price":  req.Price,
			"volume": req.Volume,
			"time":   tickTime,
		})
		cached = h.Redis.Client.Set(ctx, tickerKeyPrefix+req.Symbol, payload, tickerTTL).Err() == nil
		_ = h.Redis.Client.Publish(ctx, "market:ticks", payload).Err()
	}

	WriteJSON(c, http.StatusCreated, gin.H{
		"message": "tick inserted",
		"symbol":  req.Symbol,
		"time":    tickTime,
		"cached":  cached,
	})
}

// HandleGetTicks returns recent ticks for a symbol.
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

	ticks, err := h.DB.Queries.GetLatestTicks(c.Request.Context(), sqlcdb.GetLatestTicksParams{
		Symbol: symbol,
		Limit:  defaultTickLimit,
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

func numericFromFloat(value float64) (pgtype.Numeric, error) {
	var numeric pgtype.Numeric
	err := numeric.Scan(fmt.Sprintf("%.8f", value))
	return numeric, err
}
