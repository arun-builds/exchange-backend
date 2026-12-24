package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const messagesQueue = "messages"

// RedisManager is the engine's Redis adapter. It sends API replies, pushes
// persistence messages, publishes WebSocket events, and pops inbound commands.
type RedisManager struct {
	client *goredis.Client
}

// NewRedisManager creates a RedisManager backed by the given go-redis client.
func NewRedisManager(client *goredis.Client) *RedisManager {
	return &RedisManager{client: client}
}

// SendToAPI publishes a reply on the per-request clientId channel.
func (r *RedisManager) SendToAPI(ctx context.Context, clientID string, msg ToAPIMessage) {
	r.publishJSON(ctx, clientID, msg, "sendToAPI")
}

// PushMessage pushes a persistence message onto the db_processor list.
func (r *RedisManager) PushMessage(ctx context.Context, msg DBMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[redis] pushMessage marshal error: %v", err)
		return
	}
	if err := r.client.LPush(ctx, "db_processor", data).Err(); err != nil {
		log.Printf("[redis] pushMessage lPush error: %v", err)
	}
}

// PublishMessage publishes a WebSocket event on a pub/sub channel.
func (r *RedisManager) PublishMessage(ctx context.Context, channel string, msg any) {
	r.publishJSON(ctx, channel, msg, "publishMessage")
}

// PopMessage blocks on the messages list and returns the next raw envelope.
// It returns ("", nil) when the queue is empty.
func (r *RedisManager) PopMessage(ctx context.Context) (string, error) {
	result, err := r.client.BRPop(ctx, time.Second, messagesQueue).Result()
	if err != nil {
		if err == goredis.Nil {
			return "", nil
		}
		return "", fmt.Errorf("BRPop: %w", err)
	}
	if len(result) < 2 {
		return "", nil
	}
	return result[1], nil
}

func (r *RedisManager) publishJSON(ctx context.Context, channel string, msg any, op string) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[redis] %s marshal error: %v", op, err)
		return
	}
	if err := r.client.Publish(ctx, channel, data).Err(); err != nil {
		log.Printf("[redis] %s publish error (channel=%s): %v", op, channel, err)
	}
}
