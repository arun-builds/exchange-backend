package api

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "exchange_http_requests_total",
		Help: "Completed API requests by method, route template, and status code.",
	}, []string{"method", "route", "status"})
	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "exchange_http_request_duration_seconds",
		Help:    "API request duration in seconds.",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"method", "route"})
)

func recordHTTPMetrics(c *gin.Context) {
	route := c.FullPath()
	if route == "/metrics" {
		c.Next()
		return
	}
	method := c.Request.Method
	if route == "" {
		// Raw paths and unregistered methods can contain arbitrary client values.
		route, method = "unmatched", "other"
	}
	start := time.Now()
	c.Next()
	httpRequests.WithLabelValues(method, route, strconv.Itoa(c.Writer.Status())).Inc()
	httpDuration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
}
