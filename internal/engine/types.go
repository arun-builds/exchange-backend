package engine

import "encoding/json"

// Message types received from the API.
const (
	MsgCreateOrder   = "CREATE_ORDER"
	MsgCancelOrder   = "CANCEL_ORDER"
	MsgOnRamp        = "ON_RAMP"
	MsgGetDepth      = "GET_DEPTH"
	MsgGetOpenOrders = "GET_OPEN_ORDERS"
)

// MsgError is an error reply sent back to the API.
const MsgError = "ERROR"

// Message types pushed to the persistence service.
const (
	MsgTradeAdded  = "TRADE_ADDED"
	MsgOrderUpdate = "ORDER_UPDATE"
)

// Envelope is the unit popped off the "messages" Redis list.
type Envelope struct {
	ClientID string     `json:"clientId"`
	Message  APIMessage `json:"message"`
}

// APIMessage is the union of API→engine message shapes.
type APIMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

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

// ToAPIMessage is published on the per-request clientId Redis channel.
type ToAPIMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// ErrorPayload is mapped to HTTP 400 by the API.
type ErrorPayload struct {
	Message string `json:"message"`
}

type OrderPlacedPayload struct {
	OrderID     string      `json:"orderId"`
	ExecutedQty float64     `json:"executedQty"`
	Fills       []FillBrief `json:"fills"`
}

// FillBrief is the fill shape returned to the API (counterparty hidden).
type FillBrief struct {
	Price   string  `json:"price"`
	Qty     float64 `json:"qty"`
	TradeID int64   `json:"tradeId"`
}

type OrderCancelledPayload struct {
	OrderID      string  `json:"orderId"`
	ExecutedQty  float64 `json:"executedQty"`
	RemainingQty float64 `json:"remainingQty"`
}

type DepthPayload struct {
	Bids [][2]string `json:"bids"`
	Asks [][2]string `json:"asks"`
}

// DBMessage is pushed onto the "db_processor" Redis list.
type DBMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type TradeAddedData struct {
	Market        string `json:"market"`
	ID            string `json:"id"`
	IsBuyerMaker  bool   `json:"isBuyerMaker"`
	Price         string `json:"price"`
	Quantity      string `json:"quantity"`
	QuoteQuantity string `json:"quoteQuantity"`
	Timestamp     int64  `json:"timestamp"`
}

type OrderUpdateData struct {
	OrderID     string  `json:"orderId"`
	ExecutedQty float64 `json:"executedQty"`
	Market      string  `json:"market,omitempty"`
	Price       string  `json:"price,omitempty"`
	Quantity    string  `json:"quantity,omitempty"`
	Side        string  `json:"side,omitempty"`
}

// WebSocket event payloads published by the engine.
type WSTradeMessage struct {
	Stream string      `json:"stream"`
	Data   WSTradeData `json:"data"`
}

type WSTradeData struct {
	E string `json:"e"` // "trade"
	T int64  `json:"t"` // trade ID
	M bool   `json:"m"` // is buyer maker
	P string `json:"p"` // price
	Q string `json:"q"` // quantity
	S string `json:"s"` // symbol / market
}

type WSDepthMessage struct {
	Stream string      `json:"stream"`
	Data   WSDepthData `json:"data"`
}

type WSDepthData struct {
	A [][2]string `json:"a"` // asks
	B [][2]string `json:"b"` // bids
	E string      `json:"e"` // "depth"
}
