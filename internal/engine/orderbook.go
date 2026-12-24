package engine

import (
	"slices"
	"sort"
)

// BaseCurrency is the quote and settlement currency used across the engine.
const BaseCurrency = "INR"

// Order is a single order in the book.
type Order struct {
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
	OrderID  string  `json:"orderId"`
	Filled   float64 `json:"filled"`
	Side     string  `json:"side"` // "buy" | "sell"
	UserID   string  `json:"userId"`
}

// Fill is produced for every matched trade.
type Fill struct {
	Price        string  `json:"price"`
	Qty          float64 `json:"qty"`
	TradeID      int64   `json:"tradeId"`
	OtherUserID  string  `json:"otherUserId"`
	MakerOrderID string  `json:"makerOrderId"`
}

type addOrderResult struct {
	ExecutedQty float64
	Fills       []Fill
}

// Orderbook holds the bids and asks for one market.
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

// AddOrder matches the incoming order against the opposite side and rests any
// unfilled remainder in the book.
func (ob *Orderbook) AddOrder(order *Order) addOrderResult {
	makers, resting := &ob.Asks, &ob.Bids
	if order.Side == "sell" {
		makers, resting = &ob.Bids, &ob.Asks
	}

	// Resting orders are appended in arrival order. Stable sorting preserves FIFO at each price.
	sort.SliceStable(*makers, func(i, j int) bool {
		if order.Side == "buy" {
			return (*makers)[i].Price < (*makers)[j].Price
		}
		return (*makers)[i].Price > (*makers)[j].Price
	})

	var result addOrderResult
	for i := range *makers {
		maker := &(*makers)[i]
		if result.ExecutedQty >= order.Quantity ||
			(order.Side == "buy" && maker.Price > order.Price) ||
			(order.Side == "sell" && maker.Price < order.Price) {
			break
		}

		qty := min(order.Quantity-result.ExecutedQty, maker.Quantity-maker.Filled)
		if qty <= 0 {
			continue
		}
		maker.Filled += qty
		result.ExecutedQty += qty
		result.Fills = append(result.Fills, Fill{
			Price:        floatToStr(maker.Price),
			Qty:          qty,
			TradeID:      ob.LastTradeID,
			OtherUserID:  maker.UserID,
			MakerOrderID: maker.OrderID,
		})
		ob.LastTradeID++
		ob.CurrentPrice = maker.Price
	}

	*makers = slices.DeleteFunc(*makers, func(order Order) bool {
		return order.Filled >= order.Quantity
	})
	order.Filled = result.ExecutedQty
	if order.Filled < order.Quantity {
		*resting = append(*resting, *order)
	}
	return result
}

// GetDepth returns the aggregated depth: bids high→low, asks low→high.
func (ob *Orderbook) GetDepth() (bids [][2]string, asks [][2]string) {
	bidsMap := map[float64]float64{}
	asksMap := map[float64]float64{}

	for _, order := range ob.Bids {
		bidsMap[order.Price] += order.Quantity - order.Filled
	}
	for _, order := range ob.Asks {
		asksMap[order.Price] += order.Quantity - order.Filled
	}

	return sortedLevels(bidsMap, true), sortedLevels(asksMap, false)
}

// GetOpenOrders returns every resting order belonging to userID.
func (ob *Orderbook) GetOpenOrders(userID string) []Order {
	var orders []Order
	for _, order := range ob.Asks {
		if order.UserID == userID {
			orders = append(orders, order)
		}
	}
	for _, order := range ob.Bids {
		if order.UserID == userID {
			orders = append(orders, order)
		}
	}
	return orders
}

func (ob *Orderbook) removeOrder(orderID string) (Order, bool) {
	for _, side := range []*[]Order{&ob.Bids, &ob.Asks} {
		for i, order := range *side {
			if order.OrderID == orderID {
				*side = slices.Delete(*side, i, i+1)
				return order, true
			}
		}
	}
	return Order{}, false
}

func sortedLevels(levels map[float64]float64, descending bool) [][2]string {
	prices := make([]float64, 0, len(levels))
	for price := range levels {
		prices = append(prices, price)
	}
	sort.Slice(prices, func(i, j int) bool {
		if descending {
			return prices[i] > prices[j]
		}
		return prices[i] < prices[j]
	})

	out := make([][2]string, 0, len(prices))
	for _, price := range prices {
		out = append(out, [2]string{floatToStr(price), floatToStr(levels[price])})
	}
	return out
}
