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

func TestClientManager(t *testing.T) {
	subMgr := NewSubscriptionManager(nil)
	cm := NewClientManager(subMgr)

	if cm.Count() != 0 {
		t.Fatalf("expected 0 clients, got %d", cm.Count())
	}

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		client := cm.Add(conn)
		if client == nil {
			t.Error("expected non-nil client")
			return
		}
		if client.ID() == "" {
			t.Error("expected non-empty client ID")
		}
	}))
	defer s.Close()

	wsURL := "ws" + strings.TrimPrefix(s.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}

	waitFor(t, func() bool { return cm.Count() == 1 })

	_ = clientConn.Close()
	waitFor(t, func() bool { return cm.Count() == 0 })
}

func TestServerHealthAndWebSocket(t *testing.T) {
	server := New(":0", nil)
	clientMgr := server.clientMgr
	subMgr := clientMgr.subMgr

	ts := httptest.NewServer(server.httpServer.Handler)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	wsURLRoot := "ws" + strings.TrimPrefix(ts.URL, "http") + "/"
	client1, _, err := websocket.DefaultDialer.Dial(wsURLRoot, nil)
	if err != nil {
		t.Fatalf("failed to dial root: %v", err)
	}
	defer client1.Close()

	wsURLWs := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	client2, _, err := websocket.DefaultDialer.Dial(wsURLWs, nil)
	if err != nil {
		t.Fatalf("failed to dial /ws: %v", err)
	}
	defer client2.Close()

	resp404, err := http.Get(ts.URL + "/unknown")
	if err != nil {
		t.Fatalf("failed to get /unknown: %v", err)
	}
	defer resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown path, got %d", resp404.StatusCode)
	}

	subMsg := IncomingMessage{
		Method: MethodSubscribe,
		Params: []string{"trade@BTC-USD", "depth@BTC-USD"},
	}
	msgBytes, _ := json.Marshal(subMsg)
	if err := client1.WriteMessage(websocket.TextMessage, msgBytes); err != nil {
		t.Fatalf("failed to send subscribe: %v", err)
	}

	waitFor(t, func() bool {
		clientMgr.mu.RLock()
		defer clientMgr.mu.RUnlock()
		for id := range clientMgr.clients {
			if len(subMgr.Subscriptions(id)) == len(subMsg.Params) {
				return true
			}
		}
		return false
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return clientMgr.Count() == 0 })

}

func TestSubscriptionManagerLocal(t *testing.T) {
	sm := NewSubscriptionManager(nil)
	ctx := context.Background()

	sm.Subscribe(ctx, "client-1", "trade@BTC-USD")
	sm.Subscribe(ctx, "client-1", "depth@BTC-USD")

	subs := sm.Subscriptions("client-1")
	if len(subs) != 2 {
		t.Fatalf("expected 2 subscriptions, got %d", len(subs))
	}

	sm.Subscribe(ctx, "client-1", "trade@BTC-USD")
	if subs = sm.Subscriptions("client-1"); len(subs) != 2 {
		t.Fatalf("expected 2 subscriptions after duplicate subscribe, got %d", len(subs))
	}

	sm.Unsubscribe("client-1", "trade@BTC-USD")
	subs = sm.Subscriptions("client-1")
	if len(subs) != 1 || subs[0] != "depth@BTC-USD" {
		t.Fatalf("expected depth@BTC-USD only, got %v", subs)
	}

	sm.ClientLeft("client-1")
	if subs = sm.Subscriptions("client-1"); len(subs) != 0 {
		t.Fatalf("expected 0 subscriptions after ClientLeft, got %d", len(subs))
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition did not become true")
		}
		time.Sleep(time.Millisecond)
	}
}
