package engine

// Message types received from the API.
const (
	MsgCreateOrder   = "CREATE_ORDER"
	MsgCancelOrder   = "CANCEL_ORDER"
	MsgOnRamp        = "ON_RAMP"
	MsgGetDepth      = "GET_DEPTH"
	MsgGetOpenOrders = "GET_OPEN_ORDERS"
)

// Message types sent back to the API.
const (
	MsgError = "ERROR"
)

// Message types pushed to the DB processor.
const (
	MsgTradeAdded  = "TRADE_ADDED"
	MsgOrderUpdate = "ORDER_UPDATE"
)

// ----- inbound (from API → engine) ----------------------------------------

// Envelope is what the engine pops off the "messages" Redis list.
type Envelope struct {
	ClientID string     `json:"clientId"`
	Message  ApiMessage `json:"message"`
}

// ApiMessage is the union of all API→engine message shapes.
// Only Type + RawData are decoded first; Data is re-decoded per type.
type ApiMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"` // decoded lazily in Engine.Process
}

// CreateOrderData is the CREATE_ORDER payload.
type CreateOrderData struct {
	Market   string `json:"market"`
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
	Side     string `json:"side"` // "buy" | "sell"
	UserID   string `json:"userId"`
}

// CancelOrderData is the CANCEL_ORDER payload.
type CancelOrderData struct {
	OrderID string `json:"orderId"`
	Market  string `json:"market"`
}

// OnRampData is the ON_RAMP payload.
type OnRampData struct {
	Amount string `json:"amount"`
	UserID string `json:"userId"`
	TxnID  string `json:"txnId"`
}

// GetDepthData is the GET_DEPTH payload.
type GetDepthData struct {
	Market string `json:"market"`
}

// GetOpenOrdersData is the GET_OPEN_ORDERS payload.
type GetOpenOrdersData struct {
	UserID string `json:"userId"`
	Market string `json:"market"`
}

// ----- outbound to API (engine → API) -------------------------------------

// ToApiMessage is what the engine publishes on the clientId Redis channel.
type ToApiMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// ErrorPayload is the ERROR payload. The API maps it to HTTP 400.
type ErrorPayload struct {
	Message string `json:"message"`
}

// OrderPlacedPayload is the ORDER_PLACED payload.
type OrderPlacedPayload struct {
	OrderID     string      `json:"orderId"`
	ExecutedQty float64     `json:"executedQty"`
	Fills       []FillBrief `json:"fills"`
}

// FillBrief is the Fill shape returned to the API (no otherUserId exposed).
type FillBrief struct {
	Price   string  `json:"price"`
	Qty     float64 `json:"qty"`
	TradeID int64   `json:"tradeId"`
}

// OrderCancelledPayload is the ORDER_CANCELLED payload.
type OrderCancelledPayload struct {
	OrderID      string  `json:"orderId"`
	ExecutedQty  float64 `json:"executedQty"`
	RemainingQty float64 `json:"remainingQty"`
}

// DepthPayload is the DEPTH payload.
type DepthPayload struct {
	Bids [][2]string `json:"bids"`
	Asks [][2]string `json:"asks"`
}

// ----- outbound to DB processor (engine → db_processor) -------------------

// DbMessage is pushed onto the "db_processor" Redis list.
type DbMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// TradeAddedData is the TRADE_ADDED payload.
type TradeAddedData struct {
	Market        string `json:"market"`
	ID            string `json:"id"`
	IsBuyerMaker  bool   `json:"isBuyerMaker"`
	Price         string `json:"price"`
	Quantity      string `json:"quantity"`
	QuoteQuantity string `json:"quoteQuantity"`
	Timestamp     int64  `json:"timestamp"`
}

// OrderUpdateData is the ORDER_UPDATE payload.
type OrderUpdateData struct {
	OrderID     string  `json:"orderId"`
	ExecutedQty float64 `json:"executedQty"`
	Market      string  `json:"market,omitempty"`
	Price       string  `json:"price,omitempty"`
	Quantity    string  `json:"quantity,omitempty"`
	Side        string  `json:"side,omitempty"`
}

// ----- outbound to WS layer (engine → pub/sub channels) -------------------

// WsTradeMessage is a trade event for WS subscribers.
type WsTradeMessage struct {
	Stream string      `json:"stream"`
	Data   WsTradeData `json:"data"`
}

type WsTradeData struct {
	E string `json:"e"` // "trade"
	T int64  `json:"t"` // tradeId
	M bool   `json:"m"` // isBuyerMaker
	P string `json:"p"` // price
	Q string `json:"q"` // qty
	S string `json:"s"` // symbol / market
}

// WsDepthMessage is a depth event for WS subscribers.
type WsDepthMessage struct {
	Stream string      `json:"stream"`
	Data   WsDepthData `json:"data"`
}

type WsDepthData struct {
	A [][2]string `json:"a"` // asks
	B [][2]string `json:"b"` // bids
	E string      `json:"e"` // "depth"
}
