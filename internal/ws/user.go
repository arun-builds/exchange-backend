package ws

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	"github.com/gorilla/websocket"
)

// User represents one connected WebSocket client.
type User struct {
	id      string
	conn    *websocket.Conn
	mu      sync.Mutex // guards conn.WriteMessage
	subMgr  *SubscriptionManager
	onClose func() // called by readPump on exit to clean up UserManager map
}

// newUser creates a User and starts its read-pump in a goroutine.
// onClose is invoked once when the connection is closed.
func newUser(id string, conn *websocket.Conn, subMgr *SubscriptionManager, onClose func()) *User {
	u := &User{id: id, conn: conn, subMgr: subMgr, onClose: onClose}
	go u.readPump()
	return u
}

// ID returns the unique identifier of the User.
func (u *User) ID() string {
	return u.id
}

// Emit sends a raw JSON payload to the client.
func (u *User) Emit(msg []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := u.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
		log.Printf("[ws] emit error (user=%s): %v", u.id, err)
	}
}

// EmitJSON serializes v as JSON and sends it over the websocket.
func (u *User) EmitJSON(v any) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.conn.WriteJSON(v)
}

// readPump drives the receive loop; it blocks until the connection closes.
// On exit it closes the conn, removes the user from the map (via onClose),
// and cleans up all subscriptions.
func (u *User) readPump() {
	defer func() {
		_ = u.conn.Close()
		if u.onClose != nil {
			u.onClose() // remove from UserManager.users
		}
		u.subMgr.UserLeft(context.Background(), u.id)
	}()

	for {
		_, raw, err := u.conn.ReadMessage()
		if err != nil {
			if !websocket.IsCloseError(err,
				websocket.CloseNormalClosure,
				websocket.CloseGoingAway,
				websocket.CloseNoStatusReceived,
			) {
				log.Printf("[ws] read error (user=%s): %v", u.id, err)
			}
			return
		}

		var msg IncomingMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			log.Printf("[ws] bad message (user=%s): %v", u.id, err)
			continue
		}

		switch msg.Method {
		case MethodSubscribe:
			for _, channel := range msg.Params {
				u.subMgr.Subscribe(context.Background(), u.id, channel)
			}
		case MethodUnsubscribe:
			for _, channel := range msg.Params {
				u.subMgr.Unsubscribe(context.Background(), u.id, channel)
			}
		default:
			log.Printf("[ws] unknown method %q (user=%s)", msg.Method, u.id)
		}
	}
}
