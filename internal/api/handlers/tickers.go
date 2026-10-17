package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Route: GET /api/v1/tickers
// Currently a stub returning {}.
func (h *Handler) HandleGetTickers(c *gin.Context) {
	WriteJSON(c, http.StatusOK, gin.H{})
}
