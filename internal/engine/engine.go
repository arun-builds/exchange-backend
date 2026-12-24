// Package engine implements the in-memory matching engine: orderbooks,
// balances, matching, and the events it publishes to persistence and WebSocket
// subscribers.
package engine

import (
	"context"
	"encoding/json"
	"log"
	"maps"
	"slices"
	"time"
)

// Engine is the in-memory matching engine. It owns all orderbooks and user
// balances and processes commands arriving from the API over Redis.
type Engine struct {
	orderbooks []*Orderbook
	balances   map[string]UserBalance // userID → balances
	redis      *RedisManager
}

// New creates an Engine with the demo TATA_INR orderbook and seed balances.
func New(rm *RedisManager) *Engine {
	e := &Engine{
		redis:    rm,
		balances: make(map[string]UserBalance),
	}
	e.orderbooks = []*Orderbook{NewOrderbook("TATA", nil, nil, 0, 0)}
	e.setBaseBalances()
	publishBookSize(e.orderbooks[0])
	return e
}

// NewFromSnapshot restores an Engine from a previously saved snapshot.
func NewFromSnapshot(rm *RedisManager, snap Snapshot) *Engine {
	e := &Engine{
		redis:    rm,
		balances: make(map[string]UserBalance),
	}
	for _, ob := range snap.Orderbooks {
		book := NewOrderbook(ob.BaseAsset, slices.Clone(ob.Bids), slices.Clone(ob.Asks), ob.LastTradeID, ob.CurrentPrice)
		e.orderbooks = append(e.orderbooks, book)
		publishBookSize(book)
	}
	for userID, balance := range snap.Balances {
		e.balances[userID] = maps.Clone(balance)
	}
	return e
}

// Process decodes and dispatches one inbound API envelope.
func (e *Engine) Process(ctx context.Context, env Envelope) {
	clientID := env.ClientID
	msg := env.Message
	defer observeCommand(msg.Type, time.Now())

	switch msg.Type {
	case MsgCreateOrder:
		var data CreateOrderData
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			orderRequests.WithLabelValues("create", "rejected").Inc()
			log.Printf("[engine] CREATE_ORDER decode error: %v", err)
			e.replyError(ctx, clientID, "invalid order request")
			return
		}
		result, err := e.createOrder(ctx, data.Market, data.Price, data.Quantity, data.Side, data.UserID)
		if err != nil {
			orderRequests.WithLabelValues("create", "rejected").Inc()
			log.Printf("[engine] CREATE_ORDER error: %v", err)
			e.replyError(ctx, clientID, err.Error())
			return
		}
		orderRequests.WithLabelValues("create", "accepted").Inc()
		e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
			Type: "ORDER_PLACED",
			Payload: OrderPlacedPayload{
				OrderID:     result.orderID,
				ExecutedQty: result.executedQty,
				Fills:       result.fills,
			},
		})

	case MsgCancelOrder:
		var data CancelOrderData
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			orderRequests.WithLabelValues("cancel", "rejected").Inc()
			log.Printf("[engine] CANCEL_ORDER decode error: %v", err)
			e.replyError(ctx, clientID, "invalid cancel request")
			return
		}
		if err := e.cancelOrder(ctx, data.OrderID, data.Market, clientID); err != nil {
			orderRequests.WithLabelValues("cancel", "rejected").Inc()
			log.Printf("[engine] CANCEL_ORDER error: %v", err)
			e.replyError(ctx, clientID, err.Error())
			return
		}
		orderRequests.WithLabelValues("cancel", "accepted").Inc()

	case MsgGetOpenOrders:
		var data GetOpenOrdersData
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			log.Printf("[engine] GET_OPEN_ORDERS decode error: %v", err)
			e.replyError(ctx, clientID, "invalid open-orders request")
			return
		}
		ob := e.findOrderbook(data.Market)
		if ob == nil {
			e.replyError(ctx, clientID, "no orderbook for market "+data.Market)
			return
		}
		orders := ob.GetOpenOrders(data.UserID)
		if orders == nil {
			orders = []Order{}
		}
		e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
			Type:    "OPEN_ORDERS",
			Payload: orders,
		})

	case MsgOnRamp:
		var data OnRampData
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			log.Printf("[engine] ON_RAMP decode error: %v", err)
			e.replyError(ctx, clientID, "invalid on-ramp request")
			return
		}
		if err := e.onRamp(data.UserID, data.Amount); err != nil {
			log.Printf("[engine] ON_RAMP error: %v", err)
			e.replyError(ctx, clientID, err.Error())
		}

	case MsgGetDepth:
		var data GetDepthData
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			log.Printf("[engine] GET_DEPTH decode error: %v", err)
			e.replyError(ctx, clientID, "invalid depth request")
			return
		}
		ob := e.findOrderbook(data.Market)
		if ob == nil {
			e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
				Type:    "DEPTH",
				Payload: DepthPayload{Bids: [][2]string{}, Asks: [][2]string{}},
			})
			return
		}
		bids, asks := ob.GetDepth()
		e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
			Type:    "DEPTH",
			Payload: DepthPayload{Bids: bids, Asks: asks},
		})

	default:
		log.Printf("[engine] unknown message type: %s", msg.Type)
		e.replyError(ctx, clientID, "unknown message type: "+msg.Type)
	}
}

func (e *Engine) findOrderbook(market string) *Orderbook {
	for _, ob := range e.orderbooks {
		if ob.Ticker() == market {
			return ob
		}
	}
	return nil
}

func (e *Engine) replyError(ctx context.Context, clientID, message string) {
	e.redis.SendToAPI(ctx, clientID, ToAPIMessage{
		Type:    MsgError,
		Payload: ErrorPayload{Message: message},
	})
}
