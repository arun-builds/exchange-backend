package engine

import (
	"sort"
)

// BaseCurrency is the quote / settlement currency used everywhere.
const BaseCurrency = "INR"

// Order represents a single resting order in the book.
type Order struct {
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
	OrderID  string  `json:"orderId"`
	Filled   float64 `json:"filled"`
	Side     string  `json:"side"` // "buy" | "sell"
	UserID   string  `json:"userId"`
}

// Fill is returned for every matched trade.
type Fill struct {
	Price        string  `json:"price"`
	Qty          float64 `json:"qty"`
	TradeID      int64   `json:"tradeId"`
	OtherUserID  string  `json:"otherUserId"`
	MakerOrderID string  `json:"markerOrderId"` // NOTE: protocol field name
}

// AddOrderResult bundles what addOrder returns.
type AddOrderResult struct {
	ExecutedQty float64
	Fills       []Fill
}

// Orderbook holds bids and asks for one market.
type Orderbook struct {
	BaseAsset    string  `json:"baseAsset"`
	QuoteAsset   string  `json:"quoteAsset"`
	Bids         []Order `json:"bids"`
	Asks         []Order `json:"asks"`
	LastTradeID  int64   `json:"lastTradeId"`
	CurrentPrice float64 `json:"currentPrice"`
}

// NewOrderbook constructs an Orderbook, defaulting QuoteAsset to BaseCurrency.
func NewOrderbook(baseAsset string, bids, asks []Order, lastTradeID int64, currentPrice float64) *Orderbook {
	return &Orderbook{
		BaseAsset:    baseAsset,
		QuoteAsset:   BaseCurrency,
		Bids:         bids,
		Asks:         asks,
		LastTradeID:  lastTradeID,
		CurrentPrice: currentPrice,
	}
}

// Ticker returns the canonical market string, e.g. "TATA_INR".
func (ob *Orderbook) Ticker() string {
	return ob.BaseAsset + "_" + ob.QuoteAsset
}

// GetSnapshot returns a snapshot-safe value (used by saveSnapshot).
func (ob *Orderbook) GetSnapshot() map[string]any {
	return map[string]any{
		"baseAsset":    ob.BaseAsset,
		"bids":         ob.Bids,
		"asks":         ob.Asks,
		"lastTradeId":  ob.LastTradeID,
		"currentPrice": ob.CurrentPrice,
	}
}

// AddOrder matches the incoming order against the opposite side and,
// if not fully filled, adds the remainder to the resting book.
//
// TODO: Add self-trade prevention.
func (ob *Orderbook) AddOrder(order *Order) AddOrderResult {
	if order.Side == "buy" {
		res := ob.matchBid(order)
		order.Filled = res.ExecutedQty
		if res.ExecutedQty < order.Quantity {
			ob.Bids = append(ob.Bids, *order)
		}
		return res
	}
	// sell
	res := ob.matchAsk(order)
	order.Filled = res.ExecutedQty
	if res.ExecutedQty < order.Quantity {
		ob.Asks = append(ob.Asks, *order)
	}
	return res
}

// matchBid matches a buy order against the resting asks (lowest price first).
func (ob *Orderbook) matchBid(order *Order) AddOrderResult {
	// Sort asks ascending so cheapest ask matches first.
	sort.Slice(ob.Asks, func(i, j int) bool {
		return ob.Asks[i].Price < ob.Asks[j].Price
	})

	var fills []Fill
	executedQty := 0.0

	for i := range ob.Asks {
		if ob.Asks[i].Price <= order.Price && executedQty < order.Quantity {
			remaining := ob.Asks[i].Quantity - ob.Asks[i].Filled
			fillQty := min64(order.Quantity-executedQty, remaining)
			executedQty += fillQty
			ob.Asks[i].Filled += fillQty
			fills = append(fills, Fill{
				Price:        floatToStr(ob.Asks[i].Price),
				Qty:          fillQty,
				TradeID:      ob.LastTradeID,
				OtherUserID:  ob.Asks[i].UserID,
				MakerOrderID: ob.Asks[i].OrderID,
			})
			ob.LastTradeID++
		}
	}

	// Remove fully-filled asks.
	ob.Asks = filterFilled(ob.Asks)

	return AddOrderResult{ExecutedQty: executedQty, Fills: fills}
}

// matchAsk matches a sell order against the resting bids (highest price first).
func (ob *Orderbook) matchAsk(order *Order) AddOrderResult {
	// Sort bids descending so highest bid matches first.
	sort.Slice(ob.Bids, func(i, j int) bool {
		return ob.Bids[i].Price > ob.Bids[j].Price
	})

	var fills []Fill
	executedQty := 0.0

	for i := range ob.Bids {
		if ob.Bids[i].Price >= order.Price && executedQty < order.Quantity {
			remaining := ob.Bids[i].Quantity - ob.Bids[i].Filled
			fillQty := min64(order.Quantity-executedQty, remaining)
			executedQty += fillQty
			ob.Bids[i].Filled += fillQty
			fills = append(fills, Fill{
				Price:        floatToStr(ob.Bids[i].Price),
				Qty:          fillQty,
				TradeID:      ob.LastTradeID,
				OtherUserID:  ob.Bids[i].UserID,
				MakerOrderID: ob.Bids[i].OrderID,
			})
			ob.LastTradeID++
		}
	}

	// Remove fully-filled bids.
	ob.Bids = filterFilled(ob.Bids)

	return AddOrderResult{ExecutedQty: executedQty, Fills: fills}
}

// GetDepth computes the aggregated depth view of the book,
// bids sorted highest-price first, asks lowest-price first.
func (ob *Orderbook) GetDepth() (bids [][2]string, asks [][2]string) {
	bidsMap := map[float64]float64{}
	asksMap := map[float64]float64{}

	for _, o := range ob.Bids {
		bidsMap[o.Price] += o.Quantity - o.Filled
	}
	for _, o := range ob.Asks {
		asksMap[o.Price] += o.Quantity - o.Filled
	}

	bidPrices := make([]float64, 0, len(bidsMap))
	for price := range bidsMap {
		bidPrices = append(bidPrices, price)
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(bidPrices)))
	for _, price := range bidPrices {
		bids = append(bids, [2]string{floatToStr(price), floatToStr(bidsMap[price])})
	}

	askPrices := make([]float64, 0, len(asksMap))
	for price := range asksMap {
		askPrices = append(askPrices, price)
	}
	sort.Sort(sort.Float64Slice(askPrices))
	for _, price := range askPrices {
		asks = append(asks, [2]string{floatToStr(price), floatToStr(asksMap[price])})
	}
	return bids, asks
}

// GetOpenOrders returns all resting orders for userId.
func (ob *Orderbook) GetOpenOrders(userID string) []Order {
	var orders []Order
	for _, o := range ob.Asks {
		if o.UserID == userID {
			orders = append(orders, o)
		}
	}
	for _, o := range ob.Bids {
		if o.UserID == userID {
			orders = append(orders, o)
		}
	}
	return orders
}

// CancelBid removes a bid by orderId and returns its price (or 0 if not found).
func (ob *Orderbook) CancelBid(order Order) (float64, bool) {
	for i, o := range ob.Bids {
		if o.OrderID == order.OrderID {
			price := ob.Bids[i].Price
			ob.Bids = append(ob.Bids[:i], ob.Bids[i+1:]...)
			return price, true
		}
	}
	return 0, false
}

// CancelAsk removes an ask by orderId and returns its price (or 0 if not found).
func (ob *Orderbook) CancelAsk(order Order) (float64, bool) {
	for i, o := range ob.Asks {
		if o.OrderID == order.OrderID {
			price := ob.Asks[i].Price
			ob.Asks = append(ob.Asks[:i], ob.Asks[i+1:]...)
			return price, true
		}
	}
	return 0, false
}

// ---- helpers ----------------------------------------------------------------

func filterFilled(orders []Order) []Order {
	out := orders[:0]
	for _, o := range orders {
		if o.Filled < o.Quantity {
			out = append(out, o)
		}
	}
	return out
}

func min64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
