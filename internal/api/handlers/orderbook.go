package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"exchange/internal/api/engine"
)

// Order routes: POST /api/v1/order, DELETE /api/v1/order, GET /api/v1/order/open.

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
	if h.Engine == nil || !h.Engine.Available() {
		WriteError(c, http.StatusServiceUnavailable, "order engine unavailable")
		return
	}

	msgType, payload, err := h.Engine.SendAndAwait(c.Request.Context(), engine.MessageToEngine{
		Type: engine.CreateOrder,
		Data: engine.CreateOrderData{
			Market:   req.Market,
			Price:    req.Price,
			Quantity: req.Quantity,
			Side:     req.Side,
			UserID:   req.UserID,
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
	if h.Engine == nil || !h.Engine.Available() {
		WriteError(c, http.StatusServiceUnavailable, "order engine unavailable")
		return
	}

	msgType, payload, err := h.Engine.SendAndAwait(c.Request.Context(), engine.MessageToEngine{
		Type: engine.CancelOrder,
		Data: engine.CancelOrderData{
			OrderID: req.OrderID,
			Market:  req.Market,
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

// HandleGetOpenOrders handles GET /api/v1/order/open?userId=&market=.
func (h *Handler) HandleGetOpenOrders(c *gin.Context) {
	userID := c.Query("userId")
	market := c.Query("market")
	if userID == "" || market == "" {
		WriteError(c, http.StatusBadRequest, "userId and market query parameters are required")
		return
	}
	if h.Engine == nil || !h.Engine.Available() {
		WriteError(c, http.StatusServiceUnavailable, "order engine unavailable")
		return
	}

	msgType, payload, err := h.Engine.SendAndAwait(c.Request.Context(), engine.MessageToEngine{
		Type: engine.GetOpenOrders,
		Data: engine.GetOpenOrdersData{
			UserID: userID,
			Market: market,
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

// writeEngineError maps an engine ERROR payload to HTTP 400.
func writeEngineError(c *gin.Context, payload json.RawMessage) {
	var e engine.ErrorPayload
	if err := json.Unmarshal(payload, &e); err != nil || e.Message == "" {
		WriteError(c, http.StatusBadRequest, "order engine rejected the request")
		return
	}
	WriteError(c, http.StatusBadRequest, e.Message)
}

func payloadOrEmpty(p json.RawMessage) []byte {
	if len(p) == 0 {
		return []byte(`{}`)
	}
	return p
}
