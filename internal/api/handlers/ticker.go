package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
)

// HandleGetCachedTicker returns the latest ticker cached by the tick ingest
// endpoint. GET /api/v1/ticker?symbol=BTC-USD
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

	value, err := h.Redis.Client.Get(c.Request.Context(), tickerKeyPrefix+symbol).Result()
	if errors.Is(err, goredis.Nil) {
		WriteError(c, http.StatusNotFound, fmt.Sprintf("ticker not found in cache for symbol: %s", symbol))
		return
	}

	if err != nil {
		WriteError(c, http.StatusServiceUnavailable, "redis cache unavailable")
		return
	}

	var ticker map[string]any
	if err := json.Unmarshal([]byte(value), &ticker); err != nil {
		WriteError(c, http.StatusInternalServerError, "failed to decode cached ticker")
		return
	}

	WriteJSON(c, http.StatusOK, ticker)
}
