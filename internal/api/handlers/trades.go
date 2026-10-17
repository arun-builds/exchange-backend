package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Route: GET /api/v1/trades?market=...
// Currently a stub returning {} until the trades persistence layer lands.

// HandleGetTrades handles GET /api/v1/trades.
func (h *Handler) HandleGetTrades(c *gin.Context) {
	WriteJSON(c, http.StatusOK, gin.H{})
}
