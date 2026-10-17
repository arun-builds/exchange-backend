package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Manager pushes a message onto the "messages" list and awaits the engine's
// reply published on a per-request channel (clientId).
type Manager struct {
	client *goredis.Client
}

// New creates a Manager backed by the given go-redis client.
// The client may be shared; pub/sub uses a dedicated connection internally.
func New(client *goredis.Client) *Manager {
	return &Manager{client: client}
}

// Available reports whether the manager can talk to Redis.
func (m *Manager) Available() bool {
	return m != nil && m.client != nil
}

// SendAndAwait pushes { clientId, message } onto the "messages" list and
// waits for the engine to publish a response on the clientId channel.
// It returns the reply type alongside the payload so handlers can map
// ERROR replies to HTTP 400 instead of 504 timeouts.
func (m *Manager) SendAndAwait(ctx context.Context, msg MessageToEngine) (string, json.RawMessage, error) {
	if !m.Available() {
		return "", nil, fmt.Errorf("engine queue unavailable: redis client is not initialized")
	}

	clientID, err := randomClientID()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate client id: %w", err)
	}

	// Subscribe BEFORE pushing so we don't miss the reply.
	pubsub := m.client.Subscribe(ctx, clientID)
	defer func() { _ = pubsub.Close() }()

	if _, err := pubsub.Receive(ctx); err != nil {
		return "", nil, fmt.Errorf("failed to subscribe for engine reply: %w", err)
	}

	payload, err := json.Marshal(Envelope{ClientID: clientID, Message: msg})
	if err != nil {
		return "", nil, fmt.Errorf("failed to encode engine message: %w", err)
	}

	if err := m.client.LPush(ctx, "messages", payload).Err(); err != nil {
		return "", nil, fmt.Errorf("failed to enqueue engine message: %w", err)
	}

	// Bound the wait so HTTP handlers never hang.
	// Kept under the server's 10s write timeout so the 504 flushes in time.
	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	ch := pubsub.Channel()
	select {
	case <-waitCtx.Done():
		if waitCtx.Err() == context.DeadlineExceeded {
			return "", nil, fmt.Errorf("timed out waiting for engine response")
		}
		return "", nil, waitCtx.Err()
	case msg, ok := <-ch:
		if !ok {
			return "", nil, fmt.Errorf("engine reply channel closed")
		}
		var resp MessageFromEngine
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
