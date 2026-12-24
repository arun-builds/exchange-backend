package engine

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	commandDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "exchange_engine_command_duration_seconds",
		Help:    "Engine command handling time in seconds, including publication of replies and events.",
		Buckets: []float64{.0001, .0005, .001, .005, .01, .025, .05, .1, .25, .5, 1, 5},
	}, []string{"command"})
	fillsCreated = promauto.NewCounter(prometheus.CounterOpts{
		Name: "exchange_engine_fills_total",
		Help: "Trades matched in memory.",
	})
	orderRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "exchange_engine_order_requests_total",
		Help: "Create and cancel requests handled by the engine, by action and outcome.",
	}, []string{"action", "outcome"})
	restingOrders = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "exchange_engine_resting_orders",
		Help: "Orders currently resting in the book.",
	}, []string{"market", "side"})
	matchedVolume = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "exchange_engine_matched_base_quantity_total",
		Help: "Matched trade volume in units of the market's base asset.",
	}, []string{"market"})
)

func observeCommand(command string, start time.Time) {
	switch command {
	case MsgCreateOrder, MsgCancelOrder, MsgGetOpenOrders, MsgGetDepth, MsgOnRamp:
	default:
		command = "unknown"
	}
	commandDuration.WithLabelValues(command).Observe(time.Since(start).Seconds())
}

func publishBookSize(book *Orderbook) {
	market := book.Ticker()
	restingOrders.WithLabelValues(market, "buy").Set(float64(len(book.Bids)))
	restingOrders.WithLabelValues(market, "sell").Set(float64(len(book.Asks)))
}
