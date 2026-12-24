package ws

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"sync"

	"github.com/gorilla/websocket"
)

// ClientManager owns the set of connected WebSocket clients.
type ClientManager struct {
	mu      sync.RWMutex
	clients map[string]*Client
	subMgr  *SubscriptionManager
	closed  bool
}

// NewClientManager creates a ClientManager wired to the given SubscriptionManager.
func NewClientManager(subMgr *SubscriptionManager) *ClientManager {
	cm := &ClientManager{
		clients: make(map[string]*Client),
		subMgr:  subMgr,
	}
	subMgr.clients = cm
	return cm
}

// Add registers a new WebSocket connection and starts its read loop.
func (cm *ClientManager) Add(conn *websocket.Conn) *Client {
	id, err := randomID()
	if err != nil {
		log.Printf("[ws] failed to generate client id: %v", err)
		return nil
	}

	onClose := func() {
		cm.mu.Lock()
		delete(cm.clients, id)
		cm.mu.Unlock()
	}
	c := &Client{
		id: id, conn: conn, subMgr: cm.subMgr, onClose: onClose,
		outbound: make(chan []byte, outboundBuffer), done: make(chan struct{}),
	}

	cm.mu.Lock()
	if cm.closed {
		cm.mu.Unlock()
		return nil
	}
	cm.clients[id] = c
	cm.mu.Unlock()

	go c.readLoop()
	go c.writeLoop()

	return c
}

// Get looks up a connected client by id.
func (cm *ClientManager) Get(id string) *Client {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.clients[id]
}

// Count returns the number of live connections.
func (cm *ClientManager) Count() int {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return len(cm.clients)
}

// closeAll closes upgraded connections, which net/http does not manage.
func (cm *ClientManager) closeAll() {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	cm.closed = true
	for _, client := range cm.clients {
		_ = client.conn.Close()
	}
}

func randomID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
