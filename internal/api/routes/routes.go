package routes

import (
	"github.com/gin-gonic/gin"

	"exchange/internal/api/handlers"
)

// Register wires all HTTP routes onto the gin engine.
// Add new endpoints here to keep routing in one place.
func Register(r *gin.Engine, h *handlers.Handler) {
	r.GET("/health", h.HandleHealth)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/symbols", h.HandleListSymbols)
		v1.POST("/symbols", h.HandleCreateSymbol)

		v1.GET("/ticks", h.HandleGetTicks)
		v1.POST("/ticks", h.HandleInsertTick)

		v1.GET("/ticker", h.HandleGetCachedTicker)

		// --- Orderbook API ---
		// POST /api/v1/order, DELETE /api/v1/order, GET /api/v1/order/open
		v1.POST("/order", h.HandleCreateOrder)
		v1.DELETE("/order", h.HandleCancelOrder)
		v1.GET("/order/open", h.HandleGetOpenOrders)

		// GET /api/v1/depth?symbol=
		v1.GET("/depth", h.HandleGetDepth)

		// GET /api/v1/trades?market= (stub)
		v1.GET("/trades", h.HandleGetTrades)

		// GET /api/v1/klines?market=&interval=&startTime=&endTime=
		v1.GET("/klines", h.HandleGetKlines)

		// GET /api/v1/tickers (stub)
		v1.GET("/tickers", h.HandleGetTickers)
	}
}
