package handlers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	sqlcdb "exchange/internal/database/sqlc"
)

// CreateSymbolRequest is the payload for POST /api/v1/symbols.
type CreateSymbolRequest struct {
	Name          string `json:"name"`
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
	IsActive      *bool  `json:"is_active"`
}

// HandleListSymbols handles GET /api/v1/symbols.
func (h *Handler) HandleListSymbols(c *gin.Context) {
	if h.DB == nil {
		WriteError(c, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	symbols, err := h.DB.Queries.ListActiveSymbols(c.Request.Context())
	if err != nil {
		WriteError(c, http.StatusInternalServerError, fmt.Sprintf("failed to list symbols: %v", err))
		return
	}

	WriteJSON(c, http.StatusOK, gin.H{
		"symbols": symbols,
	})
}

// HandleCreateSymbol handles POST /api/v1/symbols.
func (h *Handler) HandleCreateSymbol(c *gin.Context) {
	if h.DB == nil {
		WriteError(c, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	var req CreateSymbolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" || req.BaseCurrency == "" || req.QuoteCurrency == "" {
		WriteError(c, http.StatusBadRequest, "name, base_currency, and quote_currency are required")
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	symbol, err := h.DB.Queries.CreateSymbol(c.Request.Context(), sqlcdb.CreateSymbolParams{
		Name:          req.Name,
		BaseCurrency:  req.BaseCurrency,
		QuoteCurrency: req.QuoteCurrency,
		IsActive:      isActive,
	})
	if err != nil {
		WriteError(c, http.StatusInternalServerError, fmt.Sprintf("failed to create symbol: %v", err))
		return
	}

	WriteJSON(c, http.StatusCreated, symbol)
}
