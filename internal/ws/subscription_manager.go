package ws

import (
	"context"
	"sync"

	goredis "github.com/redis/go-redis/v9"
)

// SubscriptionManager tracks which clients subscribe to which Redis pub/sub
// channels and keeps exactly one Redis subscription per active channel.
//
//	subscriptions[clientID] = channels for that client
//	subscribers[channel]     = clients on that channel
//	pubsubs[channel]         = live Redis subscription for that channel
type SubscriptionManager struct {
	mu      sync.RWMutex
	client  *goredis.Client
	clients *ClientManager

	subscriptions map[string][]string
	subscribers   map[string][]string
	pubsubs       map[string]*goredis.PubSub
}

// NewSubscriptionManager creates a SubscriptionManager.
func NewSubscriptionManager(client *goredis.Client) *SubscriptionManager {
	return &SubscriptionManager{
		client:        client,
		subscriptions: make(map[string][]string),
		subscribers:   make(map[string][]string),
		pubsubs:       make(map[string]*goredis.PubSub),
	}
}

// Subscribe adds clientID to a channel, opening a Redis subscription when the
// channel gets its first subscriber.
func (sm *SubscriptionManager) Subscribe(ctx context.Context, clientID, channel string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	for _, ch := range sm.subscriptions[clientID] {
		if ch == channel {
			return
		}
	}

	sm.subscriptions[clientID] = append(sm.subscriptions[clientID], channel)
	sm.subscribers[channel] = append(sm.subscribers[channel], clientID)

	if len(sm.subscribers[channel]) == 1 {
		sm.startRedisSubscription(ctx, channel)
	}
}

// Unsubscribe removes clientID from a channel.
func (sm *SubscriptionManager) Unsubscribe(clientID, channel string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.unsubscribeLocked(clientID, channel)
}

func (sm *SubscriptionManager) unsubscribeLocked(clientID, channel string) {
	channels := removeString(sm.subscriptions[clientID], channel)
	if len(channels) == 0 {
		delete(sm.subscriptions, clientID)
	} else {
		sm.subscriptions[clientID] = channels
	}
	sm.subscribers[channel] = removeString(sm.subscribers[channel], clientID)

	if len(sm.subscribers[channel]) == 0 {
		delete(sm.subscribers, channel)
		sm.stopRedisSubscription(channel)
	}
}

// ClientLeft removes every subscription belonging to a disconnected client.
func (sm *SubscriptionManager) ClientLeft(clientID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	channels := sm.subscriptions[clientID]
	delete(sm.subscriptions, clientID)
	for _, ch := range channels {
		sm.unsubscribeLocked(clientID, ch)
	}
}

// Subscriptions returns the channel list for a client.
func (sm *SubscriptionManager) Subscriptions(clientID string) []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return append([]string(nil), sm.subscriptions[clientID]...)
}

// startRedisSubscription opens a goroutine-backed Redis SUBSCRIBE for channel.
// Must be called with sm.mu held.
func (sm *SubscriptionManager) startRedisSubscription(ctx context.Context, channel string) {
	if sm.client == nil {
		return
	}
	ps := sm.client.Subscribe(ctx, channel)
	sm.pubsubs[channel] = ps

	go func() {
		for msg := range ps.Channel() {
			sm.dispatch(channel, ps, []byte(msg.Payload))
		}
	}()
}

// stopRedisSubscription closes the Redis subscription for channel.
// Must be called with sm.mu held.
func (sm *SubscriptionManager) stopRedisSubscription(channel string) {
	if ps, ok := sm.pubsubs[channel]; ok {
		_ = ps.Close()
		delete(sm.pubsubs, channel)
	}
}

// dispatch forwards a Redis message to every client subscribed to the channel.
func (sm *SubscriptionManager) dispatch(channel string, subscription *goredis.PubSub, payload []byte) {
	sm.mu.RLock()
	if sm.pubsubs[channel] != subscription {
		sm.mu.RUnlock()
		return
	}
	clientIDs := append([]string(nil), sm.subscribers[channel]...)
	sm.mu.RUnlock()

	for _, id := range clientIDs {
		if c := sm.clients.Get(id); c != nil {
			c.Emit(payload)
		}
	}
}

func removeString(values []string, target string) []string {
	out := values[:0]
	for _, v := range values {
		if v != target {
			out = append(out, v)
		}
	}
	return out
}
