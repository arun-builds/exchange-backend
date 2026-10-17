package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"strconv"
	"time"
)

// UserBalance tracks available and locked funds per asset.
type UserBalance map[string]AssetBalance

// AssetBalance holds the available and locked amounts for one asset.
type AssetBalance struct {
	Available float64 `json:"available"`
	Locked    float64 `json:"locked"`
}

// Engine is the top-level matching engine.
type Engine struct {
	orderbooks []*Orderbook
	balances   map[string]UserBalance // userId → UserBalance
	redis      *RedisManager
}

// New creates an Engine with no snapshot, the default TATA_INR orderbook,
// and seed balances for demo users 1, 2, 5.
func New(rm *RedisManager) *Engine {
	e := &Engine{
		redis:    rm,
		balances: make(map[string]UserBalance),
	}
	e.orderbooks = []*Orderbook{NewOrderbook("TATA", nil, nil, 0, 0)}
	e.setBaseBalances()
	return e
}

// NewFromSnapshot restores Engine state from a previously saved snapshot.
func NewFromSnapshot(rm *RedisManager, snap Snapshot) *Engine {
	e := &Engine{
		redis:    rm,
		balances: make(map[string]UserBalance),
	}
	for _, s := range snap.Orderbooks {
		ob := NewOrderbook(s.BaseAsset, s.Bids, s.Asks, s.LastTradeID, s.CurrentPrice)
		e.orderbooks = append(e.orderbooks, ob)
	}
	for uid, ub := range snap.Balances {
		e.balances[uid] = ub
	}
	return e
}

// Snapshot is the serialisable form used for persistence.
type Snapshot struct {
	Orderbooks []ObSnapshot           `json:"orderbooks"`
	Balances   map[string]UserBalance `json:"balances"`
}

// ObSnapshot is one orderbook entry inside a Snapshot.
type ObSnapshot struct {
	BaseAsset    string  `json:"baseAsset"`
	Bids         []Order `json:"bids"`
	Asks         []Order `json:"asks"`
	LastTradeID  int64   `json:"lastTradeId"`
	CurrentPrice float64 `json:"currentPrice"`
}

// GetSnapshot returns a serialisable snapshot of the engine's state.
func (e *Engine) GetSnapshot() Snapshot {
	snap := Snapshot{Balances: make(map[string]UserBalance)}
	for _, ob := range e.orderbooks {
		snap.Orderbooks = append(snap.Orderbooks, ObSnapshot{
			BaseAsset:    ob.BaseAsset,
			Bids:         ob.Bids,
			Asks:         ob.Asks,
			LastTradeID:  ob.LastTradeID,
			CurrentPrice: ob.CurrentPrice,
		})
	}
	for uid, ub := range e.balances {
		snap.Balances[uid] = ub
	}
	return snap
}

// Process dispatches an inbound API envelope to the correct handler.
func (e *Engine) Process(ctx context.Context, env Envelope) {
	clientID := env.ClientID
	msg := env.Message

	// The "data" field comes in as map[string]any after JSON decode.
	// Re-encode then decode into the concrete type we need.
	reEncode := func(target any) error {
		b, err := json.Marshal(msg.Data)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, target)
	}

	switch msg.Type {
	case MsgCreateOrder:
		var data CreateOrderData
		if err := reEncode(&data); err != nil {
			log.Printf("[engine] CREATE_ORDER decode error: %v", err)
			e.replyError(ctx, clientID, "invalid order request")
			return
		}
		result, err := e.createOrder(ctx, data.Market, data.Price, data.Quantity, data.Side, data.UserID)
		if err != nil {
			log.Printf("[engine] CREATE_ORDER error: %v", err)
			e.replyError(ctx, clientID, err.Error())
			return
		}
		e.redis.SendToApi(ctx, clientID, ToApiMessage{
			Type: "ORDER_PLACED",
			Payload: OrderPlacedPayload{
				OrderID:     result.orderID,
				ExecutedQty: result.executedQty,
				Fills:       result.fills,
			},
		})

	case MsgCancelOrder:
		var data CancelOrderData
		if err := reEncode(&data); err != nil {
			log.Printf("[engine] CANCEL_ORDER decode error: %v", err)
			e.replyError(ctx, clientID, "invalid cancel request")
			return
		}
		if err := e.cancelOrder(ctx, data.OrderID, data.Market, clientID); err != nil {
			log.Printf("[engine] CANCEL_ORDER error: %v", err)
			e.replyError(ctx, clientID, err.Error())
		}

	case MsgGetOpenOrders:
		var data GetOpenOrdersData
		if err := reEncode(&data); err != nil {
			log.Printf("[engine] GET_OPEN_ORDERS decode error: %v", err)
			e.replyError(ctx, clientID, "invalid open-orders request")
			return
		}
		ob := e.findOrderbook(data.Market)
		if ob == nil {
			log.Printf("[engine] GET_OPEN_ORDERS: no orderbook for %s", data.Market)
			e.replyError(ctx, clientID, fmt.Sprintf("no orderbook for market %s", data.Market))
			return
		}
		orders := ob.GetOpenOrders(data.UserID)
		if orders == nil {
			orders = []Order{} // avoid null in JSON
		}
		e.redis.SendToApi(ctx, clientID, ToApiMessage{
			Type:    "OPEN_ORDERS",
			Payload: orders,
		})

	case MsgOnRamp:
		var data OnRampData
		if err := reEncode(&data); err != nil {
			log.Printf("[engine] ON_RAMP decode error: %v", err)
			e.replyError(ctx, clientID, "invalid on-ramp request")
			return
		}
		amount, err := strconv.ParseFloat(data.Amount, 64)
		if err != nil {
			log.Printf("[engine] ON_RAMP bad amount %q: %v", data.Amount, err)
			e.replyError(ctx, clientID, fmt.Sprintf("bad amount %q", data.Amount))
			return
		}
		e.onRamp(data.UserID, amount)

	case MsgGetDepth:
		var data GetDepthData
		if err := reEncode(&data); err != nil {
			log.Printf("[engine] GET_DEPTH decode error: %v", err)
			e.replyError(ctx, clientID, "invalid depth request")
			return
		}
		ob := e.findOrderbook(data.Market)
		if ob == nil {
			e.redis.SendToApi(ctx, clientID, ToApiMessage{
				Type:    "DEPTH",
				Payload: DepthPayload{Bids: [][2]string{}, Asks: [][2]string{}},
			})
			return
		}
		bids, asks := ob.GetDepth()
		if bids == nil {
			bids = [][2]string{}
		}
		if asks == nil {
			asks = [][2]string{}
		}
		e.redis.SendToApi(ctx, clientID, ToApiMessage{
			Type:    "DEPTH",
			Payload: DepthPayload{Bids: bids, Asks: asks},
		})

	default:
		log.Printf("[engine] unknown message type: %s", msg.Type)
		e.replyError(ctx, clientID, fmt.Sprintf("unknown message type: %s", msg.Type))
	}
}

// ---- createOrder -----------------------------------------------------------

type createOrderResult struct {
	orderID     string
	executedQty float64
	fills       []FillBrief
}

func (e *Engine) createOrder(ctx context.Context, market, priceStr, quantityStr, side, userID string) (createOrderResult, error) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return createOrderResult{}, fmt.Errorf("no orderbook for market %s", market)
	}

	parts := splitMarket(market)
	baseAsset := parts[0]
	quoteAsset := parts[1]

	price, err := strconv.ParseFloat(priceStr, 64)
	if err != nil {
		return createOrderResult{}, fmt.Errorf("bad price: %w", err)
	}
	quantity, err := strconv.ParseFloat(quantityStr, 64)
	if err != nil {
		return createOrderResult{}, fmt.Errorf("bad quantity: %w", err)
	}

	if err := e.checkAndLockFunds(baseAsset, quoteAsset, side, userID, price, quantity); err != nil {
		return createOrderResult{}, err
	}

	orderID := newOrderID()
	order := &Order{
		Price:    price,
		Quantity: quantity,
		OrderID:  orderID,
		Filled:   0,
		Side:     side,
		UserID:   userID,
	}

	res := ob.AddOrder(order)
	e.updateBalance(userID, baseAsset, quoteAsset, side, res.Fills, price)
	e.createDbTrades(ctx, res.Fills, market, userID)
	e.updateDbOrders(ctx, order, res.ExecutedQty, res.Fills, market)
	e.publishWsDepthUpdates(ctx, res.Fills, priceStr, side, market)
	e.publishWsTrades(ctx, res.Fills, userID, market)

	briefs := make([]FillBrief, len(res.Fills))
	for i, f := range res.Fills {
		briefs[i] = FillBrief{Price: f.Price, Qty: f.Qty, TradeID: f.TradeID}
	}

	return createOrderResult{orderID: orderID, executedQty: res.ExecutedQty, fills: briefs}, nil
}

// ---- cancelOrder -----------------------------------------------------------

func (e *Engine) cancelOrder(ctx context.Context, orderID, market, clientID string) error {
	ob := e.findOrderbook(market)
	if ob == nil {
		return fmt.Errorf("no orderbook for market %s", market)
	}

	parts := splitMarket(market)
	quoteAsset := parts[1]
	baseAsset := parts[0]

	// Search bids first, then asks.
	var order *Order
	for i := range ob.Bids {
		if ob.Bids[i].OrderID == orderID {
			order = &ob.Bids[i]
			break
		}
	}
	if order == nil {
		for i := range ob.Asks {
			if ob.Asks[i].OrderID == orderID {
				order = &ob.Asks[i]
				break
			}
		}
	}
	if order == nil {
		return fmt.Errorf("order %s not found", orderID)
	}

	// Snapshot the order fields BEFORE removal: CancelBid/CancelAsk shift
	// the slice in place, so reading through the pointer afterwards would
	// see a different order's values.
	side := order.Side
	price := order.Price
	filled := order.Filled
	remaining := order.Quantity - order.Filled
	userID := order.UserID

	if side == "buy" {
		if _, ok := ob.CancelBid(*order); ok {
			leftQty := remaining * price
			ub := e.getOrCreateBalance(userID)
			ub[quoteAsset] = AssetBalance{
				Available: ub[quoteAsset].Available + leftQty,
				Locked:    ub[quoteAsset].Locked - leftQty,
			}
			e.sendUpdatedDepthAt(ctx, floatToStr(price), market)
		}
	} else {
		if _, ok := ob.CancelAsk(*order); ok {
			ub := e.getOrCreateBalance(userID)
			ub[baseAsset] = AssetBalance{
				Available: ub[baseAsset].Available + remaining,
				Locked:    ub[baseAsset].Locked - remaining,
			}
			e.sendUpdatedDepthAt(ctx, floatToStr(price), market)
		}
	}

	e.redis.SendToApi(ctx, clientID, ToApiMessage{
		Type: "ORDER_CANCELLED",
		Payload: OrderCancelledPayload{
			OrderID:      orderID,
			ExecutedQty:  filled,
			RemainingQty: remaining,
		},
	})
	return nil
}

// ---- balance helpers -------------------------------------------------------

func (e *Engine) checkAndLockFunds(baseAsset, quoteAsset, side, userID string, price, quantity float64) error {
	ub := e.getOrCreateBalance(userID)
	if side == "buy" {
		needed := quantity * price
		if ub[quoteAsset].Available < needed {
			return fmt.Errorf("insufficient funds: need %g %s, have %g", needed, quoteAsset, ub[quoteAsset].Available)
		}
		ub[quoteAsset] = AssetBalance{
			Available: ub[quoteAsset].Available - needed,
			Locked:    ub[quoteAsset].Locked + needed,
		}
	} else {
		if ub[baseAsset].Available < quantity {
			return fmt.Errorf("insufficient funds: need %g %s, have %g", quantity, baseAsset, ub[baseAsset].Available)
		}
		ub[baseAsset] = AssetBalance{
			Available: ub[baseAsset].Available - quantity,
			Locked:    ub[baseAsset].Locked + quantity,
		}
	}
	return nil
}

// updateBalance adjusts balances after fills. orderPrice is the taker's limit
// price: a buy filled below it gets the difference refunded from locked to
// available, so no funds stay locked after the order completes.
func (e *Engine) updateBalance(userID, baseAsset, quoteAsset, side string, fills []Fill, orderPrice float64) {
	if side == "buy" {
		for _, fill := range fills {
			fillValue := fill.Qty * mustFloat(fill.Price)
			// Seller (fill.OtherUserID) receives quote currency.
			sellerUB := e.getOrCreateBalance(fill.OtherUserID)
			sellerUB[quoteAsset] = AssetBalance{
				Available: sellerUB[quoteAsset].Available + fillValue,
				Locked:    sellerUB[quoteAsset].Locked,
			}
			// Seller's base asset locked decreases.
			sellerUB[baseAsset] = AssetBalance{
				Available: sellerUB[baseAsset].Available,
				Locked:    sellerUB[baseAsset].Locked - fill.Qty,
			}

			// Buyer (userID) pays fillValue; the price improvement over the
			// limit price is refunded from locked to available.
			lockedRelease := fill.Qty * orderPrice
			buyerUB := e.getOrCreateBalance(userID)
			buyerUB[quoteAsset] = AssetBalance{
				Available: buyerUB[quoteAsset].Available + (lockedRelease - fillValue),
				Locked:    buyerUB[quoteAsset].Locked - lockedRelease,
			}
			// Buyer receives base asset.
			buyerUB[baseAsset] = AssetBalance{
				Available: buyerUB[baseAsset].Available + fill.Qty,
				Locked:    buyerUB[baseAsset].Locked,
			}
		}
	} else {
		// sell
		for _, fill := range fills {
			// Buyer (fill.OtherUserID) loses quote currency from locked.
			buyerUB := e.getOrCreateBalance(fill.OtherUserID)
			fillValue := fill.Qty * mustFloat(fill.Price)
			buyerUB[quoteAsset] = AssetBalance{
				Available: buyerUB[quoteAsset].Available,
				Locked:    buyerUB[quoteAsset].Locked - fillValue,
			}
			// Buyer receives base asset.
			buyerUB[baseAsset] = AssetBalance{
				Available: buyerUB[baseAsset].Available + fill.Qty,
				Locked:    buyerUB[baseAsset].Locked,
			}

			// Seller (userID) receives quote currency.
			sellerUB := e.getOrCreateBalance(userID)
			sellerUB[quoteAsset] = AssetBalance{
				Available: sellerUB[quoteAsset].Available + fillValue,
				Locked:    sellerUB[quoteAsset].Locked,
			}
			// Seller's base asset locked decreases.
			sellerUB[baseAsset] = AssetBalance{
				Available: sellerUB[baseAsset].Available,
				Locked:    sellerUB[baseAsset].Locked - fill.Qty,
			}
		}
	}
}

// onRamp credits a user's INR balance (for testing / fiat on-ramp).
func (e *Engine) onRamp(userID string, amount float64) {
	ub := e.getOrCreateBalance(userID)
	ub[BaseCurrency] = AssetBalance{
		Available: ub[BaseCurrency].Available + amount,
		Locked:    ub[BaseCurrency].Locked,
	}
}

// setBaseBalances seeds demo balances for users 1, 2, 5.
func (e *Engine) setBaseBalances() {
	for _, uid := range []string{"1", "2", "5"} {
		e.balances[uid] = UserBalance{
			BaseCurrency: {Available: 10_000_000, Locked: 0},
			"TATA":       {Available: 10_000_000, Locked: 0},
		}
	}
}

// ---- DB / WS publishing helpers -------------------------------------------

func (e *Engine) createDbTrades(ctx context.Context, fills []Fill, market, userID string) {
	for _, fill := range fills {
		price := mustFloat(fill.Price)
		e.redis.PushMessage(ctx, DbMessage{
			Type: MsgTradeAdded,
			Data: TradeAddedData{
				Market:        market,
				ID:            strconv.FormatInt(fill.TradeID, 10),
				IsBuyerMaker:  fill.OtherUserID == userID,
				Price:         fill.Price,
				Quantity:      floatToStr(fill.Qty),
				QuoteQuantity: floatToStr(fill.Qty * price),
				Timestamp:     time.Now().UnixMilli(),
			},
		})
	}
}

func (e *Engine) updateDbOrders(ctx context.Context, order *Order, executedQty float64, fills []Fill, market string) {
	e.redis.PushMessage(ctx, DbMessage{
		Type: MsgOrderUpdate,
		Data: OrderUpdateData{
			OrderID:     order.OrderID,
			ExecutedQty: executedQty,
			Market:      market,
			Price:       floatToStr(order.Price),
			Quantity:    floatToStr(order.Quantity),
			Side:        order.Side,
		},
	})
	for _, fill := range fills {
		e.redis.PushMessage(ctx, DbMessage{
			Type: MsgOrderUpdate,
			Data: OrderUpdateData{
				OrderID:     fill.MakerOrderID,
				ExecutedQty: fill.Qty,
			},
		})
	}
}

func (e *Engine) publishWsTrades(ctx context.Context, fills []Fill, userID, market string) {
	for _, fill := range fills {
		e.redis.PublishMessage(ctx, "trade@"+market, WsTradeMessage{
			Stream: "trade@" + market,
			Data: WsTradeData{
				E: "trade",
				T: fill.TradeID,
				M: fill.OtherUserID == userID,
				P: fill.Price,
				Q: floatToStr(fill.Qty),
				S: market,
			},
		})
	}
}

// sendUpdatedDepthAt publishes the updated depth for a single price level,
// used after a cancel.
func (e *Engine) sendUpdatedDepthAt(ctx context.Context, price, market string) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return
	}
	bids, asks := ob.GetDepth()
	var updatedBids [][2]string
	var updatedAsks [][2]string
	for _, b := range bids {
		if b[0] == price {
			updatedBids = append(updatedBids, b)
		}
	}
	for _, a := range asks {
		if a[0] == price {
			updatedAsks = append(updatedAsks, a)
		}
	}
	if len(updatedBids) == 0 {
		updatedBids = [][2]string{{price, "0"}}
	}
	if len(updatedAsks) == 0 {
		updatedAsks = [][2]string{{price, "0"}}
	}
	e.redis.PublishMessage(ctx, "depth@"+market, WsDepthMessage{
		Stream: "depth@" + market,
		Data:   WsDepthData{A: updatedAsks, B: updatedBids, E: "depth"},
	})
}

// publishWsDepthUpdates publishes incremental depth changes after a new order's fills.
func (e *Engine) publishWsDepthUpdates(ctx context.Context, fills []Fill, price, side, market string) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return
	}
	bids, asks := ob.GetDepth()

	filledPrices := map[string]bool{}
	for _, f := range fills {
		filledPrices[f.Price] = true
	}

	if side == "buy" {
		var updatedAsks [][2]string
		for _, a := range asks {
			if filledPrices[a[0]] {
				updatedAsks = append(updatedAsks, a)
			}
		}
		var updatedBid [][2]string
		for _, b := range bids {
			if b[0] == price {
				updatedBid = [][2]string{b}
				break
			}
		}
		if updatedAsks == nil {
			updatedAsks = [][2]string{}
		}
		if updatedBid == nil {
			updatedBid = [][2]string{}
		}
		e.redis.PublishMessage(ctx, "depth@"+market, WsDepthMessage{
			Stream: "depth@" + market,
			Data:   WsDepthData{A: updatedAsks, B: updatedBid, E: "depth"},
		})
	} else {
		var updatedBids [][2]string
		for _, b := range bids {
			if filledPrices[b[0]] {
				updatedBids = append(updatedBids, b)
			}
		}
		var updatedAsk [][2]string
		for _, a := range asks {
			if a[0] == price {
				updatedAsk = [][2]string{a}
				break
			}
		}
		if updatedBids == nil {
			updatedBids = [][2]string{}
		}
		if updatedAsk == nil {
			updatedAsk = [][2]string{}
		}
		e.redis.PublishMessage(ctx, "depth@"+market, WsDepthMessage{
			Stream: "depth@" + market,
			Data:   WsDepthData{A: updatedAsk, B: updatedBids, E: "depth"},
		})
	}
}

// ---- misc helpers ----------------------------------------------------------

func (e *Engine) findOrderbook(market string) *Orderbook {
	for _, ob := range e.orderbooks {
		if ob.Ticker() == market {
			return ob
		}
	}
	return nil
}

func (e *Engine) getOrCreateBalance(userID string) UserBalance {
	if _, ok := e.balances[userID]; !ok {
		e.balances[userID] = UserBalance{
			BaseCurrency: {Available: 0, Locked: 0},
		}
	}
	return e.balances[userID]
}

func (e *Engine) replyError(ctx context.Context, clientID string, msg string) {
	e.redis.SendToApi(ctx, clientID, ToApiMessage{
		Type:    MsgError,
		Payload: ErrorPayload{Message: msg},
	})
}

// splitMarket splits "TATA_INR" → ["TATA", "INR"].
func splitMarket(market string) [2]string {
	for i := 0; i < len(market); i++ {
		if market[i] == '_' {
			return [2]string{market[:i], market[i+1:]}
		}
	}
	return [2]string{market, BaseCurrency}
}

func newOrderID() string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 24)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}

func mustFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
