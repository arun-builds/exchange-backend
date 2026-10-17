package ws

import (
	"context"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"
)

// upgrader promotes HTTP connections to WebSocket.
// CheckOrigin accepts all origins.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// Server is the WebSocket gateway.
// It wires UserManager ↔ SubscriptionManager and serves WebSocket connections.
type Server struct {
	addr       string
	userMgr    *UserManager
	subMgr     *SubscriptionManager
	httpServer *http.Server
}

// New constructs a fully-wired WS Server backed by the provided Redis client.
func New(addr string, redisClient *goredis.Client) *Server {
	return NewServer(addr, redisClient)
}

// NewServer constructs a fully-wired WS Server backed by the provided Redis client.
func NewServer(addr string, redisClient *goredis.Client) *Server {
	subMgr := NewSubscriptionManager(redisClient)
	userMgr := NewUserManager(subMgr) // also sets subMgr.userMgr
	return &Server{addr: addr, userMgr: userMgr, subMgr: subMgr}
}

// Run starts the HTTP server and blocks until it exits.
func (s *Server) Run() error {
	mux := http.NewServeMux()
	// Accept WebSocket connections on both "/" and "/ws" (frontend connects to root ws://localhost:3001)
	mux.HandleFunc("/", s.handleWS)
	mux.HandleFunc("/ws", s.handleWS)
	// Expose a health endpoint.
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	s.httpServer = &http.Server{
		Addr:    s.addr,
		Handler: mux,
	}

	log.Printf("[ws] listening on %s", s.addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown gracefully shuts down the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

// handleWS upgrades an HTTP connection to WebSocket and registers the user.
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	// Only handle root or /ws paths; return 404 for any other unrecognized HTTP path.
	if r.URL.Path != "/" && r.URL.Path != "/ws" {
		http.NotFound(w, r)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade error: %v", err)
		return
	}

	u := s.userMgr.AddUser(conn)
	if u == nil {
		_ = conn.Close()
		return
	}
	log.Printf("[ws] new connection: %s (total=%d)", u.ID(), s.userMgr.ConnectedCount())
}
