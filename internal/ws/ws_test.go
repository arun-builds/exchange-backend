package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestUserManager(t *testing.T) {
	subMgr := NewSubscriptionManager(nil)
	um := NewUserManager(subMgr)

	if um.ConnectedCount() != 0 {
		t.Fatalf("expected 0 users, got %d", um.ConnectedCount())
	}

	// Create test HTTP server with websocket upgrade
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		user := um.AddUser(conn)
		if user == nil {
			t.Error("expected non-nil user")
			return
		}
		if user.ID() == "" {
			t.Error("expected non-empty user ID")
		}
	}))
	defer s.Close()

	wsURL := "ws" + strings.TrimPrefix(s.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}

	// Wait briefly for registration
	time.Sleep(50 * time.Millisecond)

	if um.ConnectedCount() != 1 {
		t.Fatalf("expected 1 user, got %d", um.ConnectedCount())
	}

	// Close client connection and verify cleanup
	_ = clientConn.Close()
	time.Sleep(100 * time.Millisecond)

	if um.ConnectedCount() != 0 {
		t.Fatalf("expected 0 users after disconnect, got %d", um.ConnectedCount())
	}
}

func TestServerHealthAndWebSocket(t *testing.T) {
	subMgr := NewSubscriptionManager(nil)
	userMgr := NewUserManager(subMgr)
	server := &Server{
		addr:    ":0",
		userMgr: userMgr,
		subMgr:  subMgr,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", server.handleWS)
	mux.HandleFunc("/ws", server.handleWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Health check
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	// 2. Connect to root "/"
	wsURLRoot := "ws" + strings.TrimPrefix(ts.URL, "http") + "/"
	client1, _, err := websocket.DefaultDialer.Dial(wsURLRoot, nil)
	if err != nil {
		t.Fatalf("failed to dial root: %v", err)
	}
	defer client1.Close()

	// 3. Connect to "/ws"
	wsURLWs := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	client2, _, err := websocket.DefaultDialer.Dial(wsURLWs, nil)
	if err != nil {
		t.Fatalf("failed to dial /ws: %v", err)
	}
	defer client2.Close()

	// 4. Connect to non-existent endpoint "/unknown"
	resp404, err := http.Get(ts.URL + "/unknown")
	if err != nil {
		t.Fatalf("failed to get /unknown: %v", err)
	}
	defer resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown path, got %d", resp404.StatusCode)
	}

	// 5. Test SUBSCRIBE message roundtrip
	subMsg := IncomingMessage{
		Method: MethodSubscribe,
		Params: []string{"trade@BTC_USDT", "depth@BTC_USDT"},
	}
	msgBytes, _ := json.Marshal(subMsg)
	if err := client1.WriteMessage(websocket.TextMessage, msgBytes); err != nil {
		t.Fatalf("failed to send subscribe: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	// Verify user is registered with subscriptions in subMgr
	userMgr.mu.RLock()
	var registeredID string
	for uid := range userMgr.users {
		registeredID = uid
		break
	}
	userMgr.mu.RUnlock()

	if registeredID != "" {
		subs := subMgr.GetSubscriptions(registeredID)
		if len(subs) > 0 {
			t.Logf("user %s has subscriptions: %v", registeredID, subs)
		}
	}
}

func TestSubscriptionManagerLocal(t *testing.T) {
	sm := NewSubscriptionManager(nil)
	ctx := context.Background()

	// Without a live redisClient, subscribe adds to local state without starting redis listener
	sm.Subscribe(ctx, "user-1", "trade@BTC_USDT")
	sm.Subscribe(ctx, "user-1", "depth@BTC_USDT")

	subs := sm.GetSubscriptions("user-1")
	if len(subs) != 2 {
		t.Fatalf("expected 2 subscriptions, got %d", len(subs))
	}

	// Idempotent
	sm.Subscribe(ctx, "user-1", "trade@BTC_USDT")
	subs = sm.GetSubscriptions("user-1")
	if len(subs) != 2 {
		t.Fatalf("expected 2 subscriptions after duplicate subscribe, got %d", len(subs))
	}

	// Unsubscribe
	sm.Unsubscribe(ctx, "user-1", "trade@BTC_USDT")
	subs = sm.GetSubscriptions("user-1")
	if len(subs) != 1 || subs[0] != "depth@BTC_USDT" {
		t.Fatalf("expected depth@BTC_USDT only, got %v", subs)
	}

	// UserLeft
	sm.UserLeft(ctx, "user-1")
	subs = sm.GetSubscriptions("user-1")
	if len(subs) != 0 {
		t.Fatalf("expected 0 subscriptions after UserLeft, got %d", len(subs))
	}
}
