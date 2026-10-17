package ws

import (
	"context"
	"log"
	"sync"

	goredis "github.com/redis/go-redis/v9"
)

// SubscriptionManager tracks which users are subscribed to which Redis pub/sub
// channels and ensures each channel has exactly one Redis subscription.
//
// subscriptions[userId] = channels for that user;
// reverseSubscriptions[channel] = users on that channel.
//
// When the first user subscribes to a channel, we SUBSCRIBE on Redis.
// When the last user leaves a channel, we UNSUBSCRIBE from Redis.
type SubscriptionManager struct {
	mu      sync.RWMutex
	client  *goredis.Client
	userMgr *UserManager

	// subscriptions[userId] = list of channel names this user is subscribed to.
	subscriptions map[string][]string
	// reverseSubscriptions[channel] = list of userIds subscribed to this channel.
	reverseSubscriptions map[string][]string
	// pubsubs[channel] = live Redis PubSub for that channel.
	pubsubs map[string]*goredis.PubSub
}

// NewSubscriptionManager creates a SubscriptionManager.
// userMgr is wired in after construction to avoid a circular reference.
func NewSubscriptionManager(client *goredis.Client) *SubscriptionManager {
	return &SubscriptionManager{
		client:               client,
		subscriptions:        make(map[string][]string),
		reverseSubscriptions: make(map[string][]string),
		pubsubs:              make(map[string]*goredis.PubSub),
	}
}

// SetUserManager wires in the UserManager (avoids circular constructor dep).
func (sm *SubscriptionManager) SetUserManager(um *UserManager) {
	sm.userMgr = um
}

// Subscribe adds userId to the given channel, subscribing to Redis if this is
// the first subscriber.
func (sm *SubscriptionManager) Subscribe(ctx context.Context, userID, channel string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Idempotency: skip if already subscribed.
	for _, ch := range sm.subscriptions[userID] {
		if ch == channel {
			return
		}
	}

	sm.subscriptions[userID] = append(sm.subscriptions[userID], channel)
	sm.reverseSubscriptions[channel] = append(sm.reverseSubscriptions[channel], userID)

	// First subscriber for this channel → open a Redis subscription.
	if len(sm.reverseSubscriptions[channel]) == 1 {
		sm.startRedisSubscription(ctx, channel)
	}
}

// Unsubscribe removes userId from the given channel.
func (sm *SubscriptionManager) Unsubscribe(ctx context.Context, userID, channel string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.unsubscribeLocked(ctx, userID, channel)
}

func (sm *SubscriptionManager) unsubscribeLocked(ctx context.Context, userID, channel string) {
	// Remove channel from user's list.
	subs := sm.subscriptions[userID]
	filtered := subs[:0]
	for _, ch := range subs {
		if ch != channel {
			filtered = append(filtered, ch)
		}
	}
	sm.subscriptions[userID] = filtered

	// Remove user from channel's list.
	rev := sm.reverseSubscriptions[channel]
	revFiltered := rev[:0]
	for _, uid := range rev {
		if uid != userID {
			revFiltered = append(revFiltered, uid)
		}
	}
	sm.reverseSubscriptions[channel] = revFiltered

	// Last subscriber left → close the Redis subscription.
	if len(sm.reverseSubscriptions[channel]) == 0 {
		delete(sm.reverseSubscriptions, channel)
		sm.stopRedisSubscription(ctx, channel)
	}
}

// UserLeft cleans up all subscriptions for a disconnected user.
func (sm *SubscriptionManager) UserLeft(ctx context.Context, userID string) {
	log.Printf("[ws] user left: %s", userID)
	sm.mu.Lock()
	defer sm.mu.Unlock()

	channels := make([]string, len(sm.subscriptions[userID]))
	copy(channels, sm.subscriptions[userID])
	for _, ch := range channels {
		sm.unsubscribeLocked(ctx, userID, ch)
	}
	delete(sm.subscriptions, userID)
}

// GetSubscriptions returns the channel list for a user (for testing/debug).
func (sm *SubscriptionManager) GetSubscriptions(userID string) []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return append([]string{}, sm.subscriptions[userID]...)
}

// ---- Redis pub/sub ---------------------------------------------------------

// startRedisSubscription opens a goroutine-backed Redis SUBSCRIBE for channel.
// Must be called with sm.mu held.
func (sm *SubscriptionManager) startRedisSubscription(ctx context.Context, channel string) {
	if sm.client == nil {
		return
	}
	ps := sm.client.Subscribe(ctx, channel)
	sm.pubsubs[channel] = ps

	go func() {
		ch := ps.Channel()
		for msg := range ch {
			sm.dispatch(channel, []byte(msg.Payload))
		}
	}()
}

// stopRedisSubscription closes the Redis subscription for channel.
// Must be called with sm.mu held.
func (sm *SubscriptionManager) stopRedisSubscription(_ context.Context, channel string) {
	if sm.client == nil {
		return
	}
	if ps, ok := sm.pubsubs[channel]; ok {
		_ = ps.Close()
		delete(sm.pubsubs, channel)
	}
}

// dispatch fans a Redis message out to every subscribed user.
func (sm *SubscriptionManager) dispatch(channel string, payload []byte) {
	sm.mu.RLock()
	userIDs := append([]string{}, sm.reverseSubscriptions[channel]...)
	sm.mu.RUnlock()

	for _, uid := range userIDs {
		if u := sm.userMgr.GetUser(uid); u != nil {
			u.Emit(payload)
		}
	}
}
