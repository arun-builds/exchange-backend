package engine

import (
	"context"
	"fmt"
)

type createOrderResult struct {
	orderID     string
	executedQty float64
	fills       []FillBrief
}

// createOrder validates and locks funds, matches the order, and publishes the
// resulting balance, persistence and WebSocket events.
func (e *Engine) createOrder(ctx context.Context, market, priceStr, quantityStr, side, userID string) (createOrderResult, error) {
	ob := e.findOrderbook(market)
	if ob == nil {
		return createOrderResult{}, fmt.Errorf("no orderbook for market %s", market)
	}

	baseAsset, quoteAsset := ob.BaseAsset, ob.QuoteAsset

	if side != "buy" && side != "sell" {
		return createOrderResult{}, fmt.Errorf("side must be buy or sell")
	}
	if userID == "" {
		return createOrderResult{}, fmt.Errorf("userId is required")
	}
	price, err := positiveNumber(priceStr)
	if err != nil {
		return createOrderResult{}, fmt.Errorf("bad price: %w", err)
	}
	quantity, err := positiveNumber(quantityStr)
	if err != nil {
		return createOrderResult{}, fmt.Errorf("bad quantity: %w", err)
	}

	if err := e.checkAndLockFunds(baseAsset, quoteAsset, side, userID, price, quantity); err != nil {
		return createOrderResult{}, err
	}

	order := &Order{
		Price:    price,
		Quantity: quantity,
		OrderID:  newOrderID(),
		Side:     side,
		UserID:   userID,
	}

	result := ob.AddOrder(order)
	e.updateBalance(userID, baseAsset, quoteAsset, side, result.Fills, price)
	fillsCreated.Add(float64(len(result.Fills)))
	matchedVolume.WithLabelValues(ob.Ticker()).Add(result.ExecutedQty)
	publishBookSize(ob)
	e.persistTrades(ctx, result.Fills, market, side)
	e.persistOrderUpdates(ctx, order, result.ExecutedQty, result.Fills, market)
	e.publishTradeEvents(ctx, result.Fills, side, market)
	e.publishDepthAfterFill(ctx, result.Fills, floatToStr(price), side, market)

	briefs := make([]FillBrief, len(result.Fills))
	for i, fill := range result.Fills {
		briefs[i] = FillBrief{Price: fill.Price, Qty: fill.Qty, TradeID: fill.TradeID}
	}

	return createOrderResult{
		orderID:     order.OrderID,
		executedQty: result.ExecutedQty,
		fills:       briefs,
	}, nil
}

// cancelOrder removes a resting order, releases locked funds, and replies to
// the API with the cancelled order's execution state.
func (e *Engine) cancelOrder(ctx context.Context, orderID, market, clientID string) error {
	ob := e.findOrderbook(market)
	if ob == nil {
		return fmt.Errorf("no orderbook for market %s", market)
	}

	order, ok := ob.removeOrder(orderID)
	if !ok {
		return fmt.Errorf("order %s not found", orderID)
	}

	remaining := order.Quantity - order.Filled
	asset, reserved := orderReserve(ob.BaseAsset, ob.QuoteAsset, order.Side, order.Price, remaining)
	e.getOrCreateBalance(order.UserID).adjust(asset, reserved, -reserved)
	publishBookSize(ob)
	e.publishDepthAtPrice(ctx, floatToStr(order.Price), market)

	e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
		Type: "ORDER_CANCELLED",
		Payload: OrderCancelledPayload{
			OrderID:      orderID,
			ExecutedQty:  order.Filled,
			RemainingQty: remaining,
		},
	})
	return nil
}
