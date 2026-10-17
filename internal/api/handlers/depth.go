package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"exchange/internal/api/engine"
)

// Route: GET /api/v1/depth?symbol=...

// HandleGetDepth handles GET /api/v1/depth.
func (h *Handler) HandleGetDepth(c *gin.Context) {
	symbol := c.Query("symbol")
	if symbol == "" {
		WriteError(c, http.StatusBadRequest, "symbol query parameter is required")
		return
	}
	if h.Engine == nil || !h.Engine.Available() {
		WriteError(c, http.StatusServiceUnavailable, "order engine unavailable")
		return
	}

	msgType, payload, err := h.Engine.SendAndAwait(c.Request.Context(), engine.MessageToEngine{
		Type: engine.GetDepth,
		Data: engine.GetDepthData{
			Market: symbol,
		},
	})
	if err != nil {
		WriteError(c, http.StatusGatewayTimeout, err.Error())
		return
	}
	if msgType == engine.MsgError {
		writeEngineError(c, payload)
		return
	}

	c.Data(http.StatusOK, "application/json", payloadOrEmpty(payload))
}
