package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	goredis "github.com/redis/go-redis/v9"
)

// RedisManager is the engine-side Redis client that:
//   - sends responses back to the API (sendToApi → PUBLISH clientId)
//   - pushes DB messages (pushMessage → LPUSH db_processor)
//   - publishes WS events (publishMessage → PUBLISH channel)
type RedisManager struct {
	client *goredis.Client
}

// NewRedisManager creates a RedisManager backed by the provided go-redis client.
func NewRedisManager(client *goredis.Client) *RedisManager {
	return &RedisManager{client: client}
}

// SendToApi publishes a response on the per-request clientId channel so the
// API's Subscribe call unblocks.
func (r *RedisManager) SendToApi(ctx context.Context, clientID string, msg ToApiMessage) {
	b, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[redis] sendToApi marshal error: %v", err)
		return
	}
	if err := r.client.Publish(ctx, clientID, b).Err(); err != nil {
		log.Printf("[redis] sendToApi publish error (channel=%s): %v", clientID, err)
	}
}

// PushMessage pushes a DB message onto the "db_processor" list.
func (r *RedisManager) PushMessage(ctx context.Context, msg DbMessage) {
	b, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[redis] pushMessage marshal error: %v", err)
		return
	}
	if err := r.client.LPush(ctx, "db_processor", b).Err(); err != nil {
		log.Printf("[redis] pushMessage lPush error: %v", err)
	}
}

// PublishMessage publishes a WS event on the given channel.
func (r *RedisManager) PublishMessage(ctx context.Context, channel string, msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[redis] publishMessage marshal error: %v", err)
		return
	}
	if err := r.client.Publish(ctx, channel, b).Err(); err != nil {
		log.Printf("[redis] publishMessage publish error (channel=%s): %v", channel, err)
	}
}

// PopMessage does a right-blocking-pop on the "messages" list with a short
// timeout for the engine's main loop.
// Returns ("", nil) on timeout so the caller can loop.
func (r *RedisManager) PopMessage(ctx context.Context) (string, error) {
	res, err := r.client.BRPop(ctx, 0, "messages").Result()
	if err != nil {
		if err == goredis.Nil {
			return "", nil
		}
		return "", fmt.Errorf("BRPop: %w", err)
	}
	// BRPop returns [key, value]
	if len(res) < 2 {
		return "", nil
	}
	return res[1], nil
}
