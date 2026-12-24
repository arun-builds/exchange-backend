package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"exchange/internal/engineclient"
)

// HandleGetDepth returns the current orderbook depth for a market.
func (h *Handler) HandleGetDepth(c *gin.Context) {
	symbol := c.Query("symbol")
	if symbol == "" {
		WriteError(c, http.StatusBadRequest, "symbol query parameter is required")
		return
	}
	h.forwardEngineRequest(c, engineclient.Request{
		Type: engineclient.GetDepth,
		Data: engineclient.GetDepthData{
			Market: symbol,
		},
	})
}
