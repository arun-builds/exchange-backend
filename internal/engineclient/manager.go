// Package engineclient provides the API-side client for the matching engine.
// It enqueues commands on Redis and waits for the engine's reply.
package engineclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const (
	messagesQueue = "messages"
	replyTimeout  = 8 * time.Second
)

// Manager sends commands to the matching engine over Redis and waits for its
// reply on a per-request channel.
type Manager struct {
	client *goredis.Client
}

// New creates a Manager backed by the given go-redis client.
func New(client *goredis.Client) *Manager {
	return &Manager{client: client}
}

// Available reports whether the manager can reach Redis.
func (m *Manager) Available() bool {
	return m != nil && m.client != nil
}

// SendAndAwait enqueues a request and waits for the engine reply. It returns the
// reply type alongside the payload so handlers can map ERROR to HTTP 400.
func (m *Manager) SendAndAwait(ctx context.Context, req Request) (string, json.RawMessage, error) {
	if !m.Available() {
		return "", nil, fmt.Errorf("engine queue unavailable: redis client is not initialized")
	}

	clientID, err := randomClientID()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate client id: %w", err)
	}

	// Subscribe before pushing so the reply cannot be missed.
	pubsub := m.client.Subscribe(ctx, clientID)
	defer func() { _ = pubsub.Close() }()

	if _, err := pubsub.Receive(ctx); err != nil {
		return "", nil, fmt.Errorf("failed to subscribe for engine reply: %w", err)
	}

	payload, err := json.Marshal(Envelope{ClientID: clientID, Message: req})
	if err != nil {
		return "", nil, fmt.Errorf("failed to encode engine message: %w", err)
	}
	if err := m.client.LPush(ctx, messagesQueue, payload).Err(); err != nil {
		return "", nil, fmt.Errorf("failed to enqueue engine message: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()

	select {
	case <-waitCtx.Done():
		if waitCtx.Err() == context.DeadlineExceeded {
			return "", nil, fmt.Errorf("timed out waiting for engine response")
		}
		return "", nil, waitCtx.Err()
	case msg, ok := <-pubsub.Channel():
		if !ok {
			return "", nil, fmt.Errorf("engine reply channel closed")
		}
		var resp Response
		if err := json.Unmarshal([]byte(msg.Payload), &resp); err != nil {
			return "", nil, fmt.Errorf("failed to decode engine response: %w", err)
		}
		if len(resp.Payload) == 0 {
			return resp.Type, json.RawMessage(`{}`), nil
		}
		return resp.Type, resp.Payload, nil
	}
}

func randomClientID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
