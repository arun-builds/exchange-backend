package dbprocessor

import "encoding/json"

// Messages the engine pushes onto the "db_processor" Redis list.

const (
	TradeAdded  = "TRADE_ADDED"
	OrderUpdate = "ORDER_UPDATE"
)

// DbMessage is a single item popped off the "db_processor" queue.
type DbMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// TradeAddedData is the TRADE_ADDED payload.
// Price/quantity arrive as strings; timestamp is ms since epoch.
type TradeAddedData struct {
	ID            string `json:"id"`
	IsBuyerMaker  bool   `json:"isBuyerMaker"`
	Price         string `json:"price"`
	Quantity      string `json:"quantity"`
	QuoteQuantity string `json:"quoteQuantity"`
	Timestamp     int64  `json:"timestamp"`
	Market        string `json:"market"`
}

// OrderUpdateData is the ORDER_UPDATE payload.
// (Ignored by the processor; kept for completeness.)
type OrderUpdateData struct {
	OrderID     string `json:"orderId"`
	ExecutedQty int    `json:"executedQty"`
	Market      string `json:"market,omitempty"`
	Price       string `json:"price,omitempty"`
	Quantity    string `json:"quantity,omitempty"`
	Side        string `json:"side,omitempty"`
}
