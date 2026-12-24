package ws

import (
	"context"
	"encoding/json"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	outboundBuffer = 64
	writeTimeout   = 5 * time.Second
	maxCommandSize = 64 << 10
)

var slowClientDisconnects = promauto.NewCounter(prometheus.CounterOpts{
	Name: "exchange_ws_slow_client_disconnects_total",
	Help: "Connections closed after their outbound queues filled.",
})

type Client struct {
	id        string
	conn      *websocket.Conn
	outbound  chan []byte
	done      chan struct{}
	subMgr    *SubscriptionManager
	onClose   func()
	slowClose sync.Once
}

func (c *Client) ID() string {
	return c.id
}

func (c *Client) Emit(payload []byte) {
	select {
	case <-c.done:
	case c.outbound <- payload:
	default:
		// A client that falls behind must reconnect and reload its depth snapshot.
		c.slowClose.Do(func() {
			slowClientDisconnects.Inc()
			_ = c.conn.Close()
		})
	}
}

func (c *Client) writeLoop() {
	defer c.conn.Close()
	for {
		select {
		case <-c.done:
			return
		case payload := <-c.outbound:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		}
	}
}

func (c *Client) readLoop() {
	defer func() {
		close(c.done)
		_ = c.conn.Close()
		c.onClose()
		c.subMgr.ClientLeft(c.id)
	}()
	c.conn.SetReadLimit(maxCommandSize)
	ctx := context.Background()

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			if !websocket.IsCloseError(err,
				websocket.CloseNormalClosure,
				websocket.CloseGoingAway,
				websocket.CloseNoStatusReceived,
			) {
				log.Printf("[ws] read error (client=%s): %v", c.id, err)
			}
			return
		}

		var msg IncomingMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			log.Printf("[ws] bad message (client=%s): %v", c.id, err)
			continue
		}

		switch msg.Method {
		case MethodSubscribe:
			for _, channel := range msg.Params {
				c.subMgr.Subscribe(ctx, c.id, channel)
			}
		case MethodUnsubscribe:
			for _, channel := range msg.Params {
				c.subMgr.Unsubscribe(c.id, channel)
			}
		default:
			log.Printf("[ws] unknown method %q (client=%s)", msg.Method, c.id)
		}
	}
}
