package ws

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"sync"

	"github.com/gorilla/websocket"
)

// UserManager owns all connected WebSocket users.
type UserManager struct {
	mu     sync.RWMutex
	users  map[string]*User
	subMgr *SubscriptionManager
}

// NewUserManager creates a UserManager wired to the given SubscriptionManager.
func NewUserManager(subMgr *SubscriptionManager) *UserManager {
	um := &UserManager{
		users:  make(map[string]*User),
		subMgr: subMgr,
	}
	// Wire the reverse reference so SubscriptionManager can look up users.
	subMgr.SetUserManager(um)
	return um
}

// AddUser registers a new WebSocket connection, starts its read-pump, and
// registers a remove callback so the map is cleaned up on disconnect.
// Called by Server.handleWS.
func (um *UserManager) AddUser(conn *websocket.Conn) *User {
	return um.addUserConn(conn)
}

func (um *UserManager) addUserConn(conn *websocket.Conn) *User {
	id, err := randomID()
	if err != nil {
		log.Printf("[ws] failed to generate user id: %v", err)
		return nil
	}

	// Build user with a removeUser callback so the read-pump can clean up.
	onClose := func() {
		um.mu.Lock()
		delete(um.users, id)
		um.mu.Unlock()
	}
	u := newUser(id, conn, um.subMgr, onClose)

	um.mu.Lock()
	um.users[id] = u
	um.mu.Unlock()

	return u
}

// GetUser looks up a connected user by id.
func (um *UserManager) GetUser(id string) *User {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return um.users[id]
}

// ConnectedCount returns the number of live connections (for metrics/debug).
func (um *UserManager) ConnectedCount() int {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return len(um.users)
}

func randomID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
