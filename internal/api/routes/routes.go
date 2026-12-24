package routes

import (
	"github.com/gin-gonic/gin"

	"exchange/internal/api/handlers"
)

// Register wires all HTTP routes onto the gin engine.
func Register(r *gin.Engine, h *handlers.Handler) {
	r.GET("/health", h.HandleHealth)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/symbols", h.HandleListSymbols)
		v1.POST("/symbols", h.HandleCreateSymbol)

		v1.GET("/ticks", h.HandleGetTicks)
		v1.POST("/ticks", h.HandleInsertTick)
		v1.GET("/ticker", h.HandleGetCachedTicker)

		v1.POST("/order", h.HandleCreateOrder)
		v1.DELETE("/order", h.HandleCancelOrder)
		v1.GET("/order/open", h.HandleGetOpenOrders)

		v1.GET("/depth", h.HandleGetDepth)
		v1.GET("/klines", h.HandleGetKlines)
	}
}
