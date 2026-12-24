package engineclient

import "encoding/json"

// Command types sent from the API to the matching engine.
const (
	CreateOrder   = "CREATE_ORDER"
	CancelOrder   = "CANCEL_ORDER"
	OnRamp        = "ON_RAMP"
	GetOpenOrders = "GET_OPEN_ORDERS"
	GetDepth      = "GET_DEPTH"
)

// MsgError is the engine's failure reply type.
const MsgError = "ERROR"

// ErrorPayload carries the failure reason.
type ErrorPayload struct {
	Message string `json:"message"`
}

// Request is the command payload pushed onto the "messages" Redis list.
type Request struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Envelope wraps a Request with the clientId channel used for the reply.
type Envelope struct {
	ClientID string  `json:"clientId"`
	Message  Request `json:"message"`
}

// Response is what the engine publishes on the clientId channel.
type Response struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Typed request payloads.

type CreateOrderData struct {
	Market   string `json:"market"`
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
	Side     string `json:"side"` // "buy" | "sell"
	UserID   string `json:"userId"`
}

type CancelOrderData struct {
	OrderID string `json:"orderId"`
	Market  string `json:"market"`
}

type OnRampData struct {
	Amount string `json:"amount"`
	UserID string `json:"userId"`
	TxnID  string `json:"txnId"`
}

type GetDepthData struct {
	Market string `json:"market"`
}

type GetOpenOrdersData struct {
	UserID string `json:"userId"`
	Market string `json:"market"`
}
