package engine

import (
	"context"
	"strconv"
	"time"
)

// persistTrades pushes one TRADE_ADDED message per fill to the persistence queue.
// takerSide determines isBuyerMaker: a sell taker matches a resting buy, so the
// buyer is the maker.
func (e *Engine) persistTrades(ctx context.Context, fills []Fill, market, takerSide string) {
	for _, fill := range fills {
		price := mustFloat(fill.Price)
		e.redis.PushMessage(ctx, DBMessage{
			Type: MsgTradeAdded,
			Data: TradeAddedData{
				Market:        market,
				ID:            strconv.FormatInt(fill.TradeID, 10),
				IsBuyerMaker:  buyerIsMaker(takerSide),
				Price:         fill.Price,
				Quantity:      floatToStr(fill.Qty),
				QuoteQuantity: floatToStr(fill.Qty * price),
				Timestamp:     time.Now().UnixMilli(),
			},
		})
	}
}

// persistOrderUpdates pushes the taker order update and one update per maker fill.
func (e *Engine) persistOrderUpdates(ctx context.Context, order *Order, executedQty float64, fills []Fill, market string) {
	e.redis.PushMessage(ctx, DBMessage{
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
		e.redis.PushMessage(ctx, DBMessage{
			Type: MsgOrderUpdate,
			Data: OrderUpdateData{
				OrderID:     fill.MakerOrderID,
				ExecutedQty: fill.Qty,
			},
		})
	}
}

// publishTradeEvents broadcasts one trade event per fill on "trade@market".
func (e *Engine) publishTradeEvents(ctx context.Context, fills []Fill, takerSide, market string) {
	for _, fill := range fills {
		e.redis.PublishMessage(ctx, "trade@"+market, WSTradeMessage{
			Stream: "trade@" + market,
			Data: WSTradeData{
				E: "trade",
				T: fill.TradeID,
				M: buyerIsMaker(takerSide),
				P: fill.Price,
				Q: floatToStr(fill.Qty),
				S: market,
			},
		})
	}
}

// publishDepthAtPrice broadcasts the updated depth for a single price level.
func (e *Engine) publishDepthAtPrice(ctx context.Context, price, market string) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return
	}
	bids, asks := ob.GetDepth()

	updatedBids := levelsAtPrice(bids, price)
	updatedAsks := levelsAtPrice(asks, price)

	e.redis.PublishMessage(ctx, "depth@"+market, WSDepthMessage{
		Stream: "depth@" + market,
		Data:   WSDepthData{A: updatedAsks, B: updatedBids, E: "depth"},
	})
}

// publishDepthAfterFill broadcasts incremental depth changes caused by a fill.
func (e *Engine) publishDepthAfterFill(ctx context.Context, fills []Fill, price, side, market string) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return
	}
	bids, asks := ob.GetDepth()

	data := WSDepthData{E: "depth"}
	if side == "buy" {
		data.A = filledLevels(asks, fills)
		data.B = firstLevelOrEmpty(bids, price)
	} else {
		data.B = filledLevels(bids, fills)
		data.A = firstLevelOrEmpty(asks, price)
	}

	e.redis.PublishMessage(ctx, "depth@"+market, WSDepthMessage{
		Stream: "depth@" + market,
		Data:   data,
	})
}

// levelsAtPrice returns the level matching price, or a zero-quantity level when
// the price no longer exists in the book.
func levelsAtPrice(levels [][2]string, price string) [][2]string {
	if level := firstLevel(levels, price); level != nil {
		return level
	}
	return [][2]string{{price, "0"}}
}

func firstLevelOrEmpty(levels [][2]string, price string) [][2]string {
	if level := firstLevel(levels, price); level != nil {
		return level
	}
	return [][2]string{}
}

func firstLevel(levels [][2]string, price string) [][2]string {
	for _, level := range levels {
		if level[0] == price {
			return [][2]string{level}
		}
	}
	return nil
}

func filledLevels(levels [][2]string, fills []Fill) [][2]string {
	quantities := make(map[string]string, len(levels))
	for _, level := range levels {
		quantities[level[0]] = level[1]
	}
	changed := make([][2]string, 0, len(fills))
	seen := make(map[string]bool, len(fills))
	for _, fill := range fills {
		if seen[fill.Price] {
			continue
		}
		seen[fill.Price] = true
		quantity, exists := quantities[fill.Price]
		if !exists {
			// Zero quantity tells clients to remove a cleared price level.
			quantity = "0"
		}
		changed = append(changed, [2]string{fill.Price, quantity})
	}
	return changed
}

// buyerIsMaker reports whether the buyer was the resting party. A sell taker
// hits a resting bid, so the buyer is the maker; a buy taker lifts an ask, so
// the seller is the maker.
func buyerIsMaker(takerSide string) bool {
	return takerSide == "sell"
}
