package persistence

import "encoding/json"

// Message types pushed onto the db_processor queue by the matching engine.
const (
	TradeAdded  = "TRADE_ADDED"
	OrderUpdate = "ORDER_UPDATE"
)

// DBMessage is a single item popped off the db_processor queue.
type DBMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// TradeAddedData is the TRADE_ADDED payload.
type TradeAddedData struct {
	ID            string `json:"id"`
	IsBuyerMaker  bool   `json:"isBuyerMaker"`
	Price         string `json:"price"`
	Quantity      string `json:"quantity"`
	QuoteQuantity string `json:"quoteQuantity"`
	Timestamp     int64  `json:"timestamp"`
	Market        string `json:"market"`
}
