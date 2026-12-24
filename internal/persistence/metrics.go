package persistence

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	tradeWrites = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "exchange_persistence_trade_writes_total",
		Help: "Trade insert attempts by result.",
	}, []string{"result"})
	viewRefreshes = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "exchange_persistence_view_refreshes_total",
		Help: "Kline view refresh attempts by view and result.",
	}, []string{"view", "result"})
)

func resultLabel(err error) string {
	if err != nil {
		return "error"
	}
	return "success"
}
