package dbprocessor

import (
	"context"
	"log"
	"time"

	"exchange/internal/database"
)

// Cron refreshes the klines_* materialized views every 10 seconds
// (plus once on startup).
type Cron struct {
	db *database.DB
}

// NewCron creates a Cron backed by the given database.
func NewCron(db *database.DB) *Cron {
	return &Cron{db: db}
}

// RefreshViews refreshes all kline materialized views once.
func (c *Cron) RefreshViews(ctx context.Context) error {
	for _, view := range []string{"klines_1m", "klines_1h", "klines_1w"} {
		if _, err := c.db.Pool.Exec(ctx, "REFRESH MATERIALIZED VIEW "+view); err != nil {
			return err
		}
	}
	log.Println("db cron: materialized views refreshed successfully")
	return nil
}

// Run refreshes immediately, then on every tick until ctx is cancelled.
func (c *Cron) Run(ctx context.Context, interval time.Duration) {
	if err := c.RefreshViews(ctx); err != nil {
		log.Printf("db cron: initial refresh failed: %v", err)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("db cron stopped")
			return
		case <-ticker.C:
			if err := c.RefreshViews(ctx); err != nil {
				log.Printf("db cron: refresh failed: %v", err)
			}
		}
	}
}
