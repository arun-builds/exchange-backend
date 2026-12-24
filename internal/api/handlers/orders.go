package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"exchange/internal/engineclient"
)

// CreateOrderRequest is the payload for POST /api/v1/order.
type CreateOrderRequest struct {
	Market   string `json:"market"`
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
	Side     string `json:"side"` // "buy" | "sell"
	UserID   string `json:"userId"`
}

// HandleCreateOrder handles POST /api/v1/order.
func (h *Handler) HandleCreateOrder(c *gin.Context) {
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Market == "" || req.Price == "" || req.Quantity == "" || req.Side == "" || req.UserID == "" {
		WriteError(c, http.StatusBadRequest, "market, price, quantity, side and userId are required")
		return
	}
	if req.Side != "buy" && req.Side != "sell" {
		WriteError(c, http.StatusBadRequest, `side must be "buy" or "sell"`)
		return
	}
	h.forwardEngineRequest(c, engineclient.Request{
		Type: engineclient.CreateOrder,
		Data: engineclient.CreateOrderData{
			Market:   req.Market,
			Price:    req.Price,
			Quantity: req.Quantity,
			Side:     req.Side,
			UserID:   req.UserID,
		},
	})
}

// CancelOrderRequest is the payload for DELETE /api/v1/order.
type CancelOrderRequest struct {
	OrderID string `json:"orderId"`
	Market  string `json:"market"`
}

// HandleCancelOrder handles DELETE /api/v1/order.
func (h *Handler) HandleCancelOrder(c *gin.Context) {
	var req CancelOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.OrderID == "" || req.Market == "" {
		WriteError(c, http.StatusBadRequest, "orderId and market are required")
		return
	}
	h.forwardEngineRequest(c, engineclient.Request{
		Type: engineclient.CancelOrder,
		Data: engineclient.CancelOrderData{
			OrderID: req.OrderID,
			Market:  req.Market,
		},
	})
}

// HandleGetOpenOrders handles GET /api/v1/order/open?userId=&market=.
func (h *Handler) HandleGetOpenOrders(c *gin.Context) {
	userID := c.Query("userId")
	market := c.Query("market")
	if userID == "" || market == "" {
		WriteError(c, http.StatusBadRequest, "userId and market query parameters are required")
		return
	}
	h.forwardEngineRequest(c, engineclient.Request{
		Type: engineclient.GetOpenOrders,
		Data: engineclient.GetOpenOrdersData{
			UserID: userID,
			Market: market,
		},
	})
}

func (h *Handler) forwardEngineRequest(c *gin.Context, request engineclient.Request) {
	if !h.Engine.Available() {
		WriteError(c, http.StatusServiceUnavailable, "order engine unavailable")
		return
	}

	msgType, payload, err := h.Engine.SendAndAwait(c.Request.Context(), request)
	if err != nil {
		WriteError(c, http.StatusGatewayTimeout, err.Error())
		return
	}
	if msgType == engineclient.MsgError {
		writeEngineError(c, payload)
		return
	}
	c.Data(http.StatusOK, "application/json", payload)
}

// writeEngineError maps an engine ERROR payload to HTTP 400.
func writeEngineError(c *gin.Context, payload json.RawMessage) {
	var e engineclient.ErrorPayload
	if err := json.Unmarshal(payload, &e); err != nil || e.Message == "" {
		WriteError(c, http.StatusBadRequest, "order engine rejected the request")
		return
	}
	WriteError(c, http.StatusBadRequest, e.Message)
}
