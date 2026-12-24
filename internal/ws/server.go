// Package ws implements the WebSocket gateway that fans Redis pub/sub streams
// out to subscribed clients.
package ws

import (
	"context"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	goredis "github.com/redis/go-redis/v9"
)

// upgrader promotes HTTP connections to WebSocket. Origin checks are left to
// the deployment's reverse proxy.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// Server is the WebSocket gateway. It fans out Redis pub/sub messages to
// subscribed clients.
type Server struct {
	clientMgr  *ClientManager
	httpServer *http.Server
}

// New constructs a fully-wired WebSocket server backed by the given Redis client.
func New(addr string, redisClient *goredis.Client) *Server {
	s := &Server{clientMgr: NewClientManager(NewSubscriptionManager(redisClient))}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleWS)
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/health", handleHealth)
	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "exchange_ws_connections",
		Help: "Currently connected WebSocket clients.",
	}, func() float64 { return float64(s.clientMgr.Count()) }))
	mux.Handle("/metrics", promhttp.HandlerFor(prometheus.Gatherers{prometheus.DefaultGatherer, registry}, promhttp.HandlerOpts{}))
	s.httpServer = &http.Server{Addr: addr, Handler: mux}
	return s
}

// Run starts the HTTP server and blocks until it stops.
func (s *Server) Run() error {
	log.Printf("[ws] listening on %s", s.httpServer.Addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown gracefully shuts down the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.clientMgr.closeAll()
	return s.httpServer.Shutdown(ctx)
}

// handleWS upgrades an HTTP connection and registers the client.
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/ws" {
		http.NotFound(w, r)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade error: %v", err)
		return
	}

	c := s.clientMgr.Add(conn)
	if c == nil {
		_ = conn.Close()
		return
	}
	log.Printf("[ws] client connected: %s (total=%d)", c.ID(), s.clientMgr.Count())
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
