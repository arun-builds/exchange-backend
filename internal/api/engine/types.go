package engine

import "encoding/json"

// Message types sent from the API to the engine.
const (
	CreateOrder   = "CREATE_ORDER"
	CancelOrder   = "CANCEL_ORDER"
	OnRamp        = "ON_RAMP"
	GetOpenOrders = "GET_OPEN_ORDERS"
	GetDepth      = "GET_DEPTH"
)

// MsgError is the engine's failure reply. Handlers map it to HTTP 400.
const MsgError = "ERROR"

// ErrorPayload carries the failure reason.
type ErrorPayload struct {
	Message string `json:"message"`
}

// MessageToEngine is the payload pushed onto the "messages" Redis list,
// wrapped in an Envelope that carries the reply channel (clientId).
type MessageToEngine struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Envelope wraps a MessageToEngine with the clientId the engine
// publishes the response to: { clientId, message }.
type Envelope struct {
	ClientID string          `json:"clientId"`
	Message  MessageToEngine `json:"message"`
}

// MessageFromEngine is what the engine publishes back on the clientId
// channel. Only the Payload is forwarded to the HTTP client.
type MessageFromEngine struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// --- Typed request payloads ---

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
