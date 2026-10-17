package dbprocessor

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

// Processor pops messages off the "db_processor" Redis list and persists
// TRADE_ADDED prints into trade_prices.
//
// It uses blocking BRPOP with a timeout instead of a hot spin loop, and
// skips malformed messages with a log line instead of crashing.
type Processor struct {
	db    *database.DB
	redis *redis.RedisClient
}

// NewProcessor creates a Processor backed by the given connections.
func NewProcessor(db *database.DB, redisClient *redis.RedisClient) *Processor {
	return &Processor{db: db, redis: redisClient}
}

// Run loops until ctx is cancelled, processing one queue item at a time.
func (p *Processor) Run(ctx context.Context) {
	log.Println("db processor listening on queue: db_processor")
	for {
		select {
		case <-ctx.Done():
			log.Println("db processor stopped")
			return
		default:
		}

		if err := p.popAndProcess(ctx); err != nil {
			// BRPOP timeouts (empty queue) are normal; anything else is logged.
			if ctx.Err() != nil {
				log.Println("db processor stopped")
				return
			}
			log.Printf("db processor: %v", err)
		}
	}
}

func (p *Processor) popAndProcess(ctx context.Context) error {
	res, err := p.redis.Client.BRPop(ctx, 5*time.Second, "db_processor").Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil // empty queue, timed out waiting
		}
		return err
	}
	if len(res) != 2 {
		return nil
	}

	var msg DbMessage
	if err := json.Unmarshal([]byte(res[1]), &msg); err != nil {
		log.Printf("db processor: skipping malformed message: %v", err)
		return nil
	}

	switch msg.Type {
	case TradeAdded:
		return p.handleTradeAdded(ctx, msg.Data)
	case OrderUpdate:
		// ORDER_UPDATE is ignored by the processor.
		return nil
	default:
		log.Printf("db processor: unknown message type %q, skipping", msg.Type)
		return nil
	}
}

func (p *Processor) handleTradeAdded(ctx context.Context, raw json.RawMessage) error {
	var data TradeAddedData
	if err := json.Unmarshal(raw, &data); err != nil {
		log.Printf("db processor: skipping malformed TRADE_ADDED: %v", err)
		return nil
	}

	price, err := strconv.ParseFloat(data.Price, 64)
	if err != nil {
		log.Printf("db processor: skipping TRADE_ADDED with bad price %q: %v", data.Price, err)
		return nil
	}
	quantity, err := strconv.ParseFloat(data.Quantity, 64)
	if err != nil {
		log.Printf("db processor: skipping TRADE_ADDED with bad quantity %q: %v", data.Quantity, err)
		return nil
	}

	log.Printf("db processor: adding trade %s price=%s market=%s", data.ID, data.Price, data.Market)
	return p.db.Queries.InsertTradePrice(ctx, sqlcdb.InsertTradePriceParams{
		Time:   pgtype.Timestamptz{Time: time.UnixMilli(data.Timestamp).UTC(), Valid: true},
		Price:  pgtype.Float8{Float64: price, Valid: true},
		Volume: pgtype.Float8{Float64: quantity, Valid: true},
		Market: pgtype.Text{String: data.Market, Valid: data.Market != ""},
	})
}
