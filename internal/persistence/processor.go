// Package persistence consumes matching-engine trade events and writes them to
// TimescaleDB, and keeps the kline materialized views fresh.
package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	goredis "github.com/redis/go-redis/v9"

	"exchange/internal/database"
	sqlcdb "exchange/internal/database/sqlc"
	"exchange/internal/redis"
)

const (
	queueName  = "db_processor"
	popTimeout = 5 * time.Second
)

// Processor consumes trade events from the db_processor Redis queue and
// persists them to TimescaleDB.
type Processor struct {
	db    *database.DB
	redis *redis.RedisClient
}

// NewProcessor creates a Processor backed by the given connections.
func NewProcessor(db *database.DB, redisClient *redis.RedisClient) *Processor {
	return &Processor{db: db, redis: redisClient}
}

// Run consumes queue items until ctx is cancelled.
func (p *Processor) Run(ctx context.Context) {
	log.Printf("[db] processor listening on queue: %s", queueName)

	for ctx.Err() == nil {
		if err := p.consumeOne(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("[db] processor: %v", err)
		}
	}
}

func (p *Processor) consumeOne(ctx context.Context) error {
	result, err := p.redis.Client.BRPop(ctx, popTimeout, queueName).Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil // queue empty; BRPOP timed out
		}
		return err
	}
	if len(result) != 2 {
		return nil
	}

	var msg DBMessage
	if err := json.Unmarshal([]byte(result[1]), &msg); err != nil {
		log.Printf("[db] processor: skipping malformed message: %v", err)
		return nil
	}

	switch msg.Type {
	case TradeAdded:
		return p.handleTradeAdded(ctx, msg.Data)
	case OrderUpdate:
		return nil // not persisted by this processor
	default:
		log.Printf("[db] processor: unknown message type %q, skipping", msg.Type)
		return nil
	}
}

func (p *Processor) handleTradeAdded(ctx context.Context, raw json.RawMessage) error {
	var data TradeAddedData
	if err := json.Unmarshal(raw, &data); err != nil {
		log.Printf("[db] processor: skipping malformed TRADE_ADDED: %v", err)
		return nil
	}

	price, err := strconv.ParseFloat(data.Price, 64)
	if err != nil {
		log.Printf("[db] processor: skipping TRADE_ADDED with bad price %q: %v", data.Price, err)
		return nil
	}
	quantity, err := strconv.ParseFloat(data.Quantity, 64)
	if err != nil {
		log.Printf("[db] processor: skipping TRADE_ADDED with bad quantity %q: %v", data.Quantity, err)
		return nil
	}

	err = p.db.Queries.InsertTradePrice(ctx, sqlcdb.InsertTradePriceParams{
		Time:   pgtype.Timestamptz{Time: time.UnixMilli(data.Timestamp).UTC(), Valid: true},
		Price:  pgtype.Float8{Float64: price, Valid: true},
		Volume: pgtype.Float8{Float64: quantity, Valid: true},
		Market: pgtype.Text{String: data.Market, Valid: data.Market != ""},
	})
	tradeWrites.WithLabelValues(resultLabel(err)).Inc()
	return err
}
