package persistence

import (
	"context"
	"log"
	"time"

	"exchange/internal/database"
)

// klineViews lists the materialized views refreshed by the process.
var klineViews = []string{"klines_1m", "klines_1h", "klines_1w"}

// ViewRefresher periodically refreshes the kline materialized views so
// GET /api/v1/klines serves recent aggregates.
type ViewRefresher struct {
	db *database.DB
}

// NewViewRefresher creates a ViewRefresher backed by the given database.
func NewViewRefresher(db *database.DB) *ViewRefresher {
	return &ViewRefresher{db: db}
}

// Refresh runs a REFRESH MATERIALIZED VIEW for every kline view.
func (r *ViewRefresher) Refresh(ctx context.Context) error {
	for _, view := range klineViews {
		_, err := r.db.Pool.Exec(ctx, "REFRESH MATERIALIZED VIEW "+view)
		viewRefreshes.WithLabelValues(view, resultLabel(err)).Inc()
		if err != nil {
			return err
		}
	}
	return nil
}

// Run refreshes once at startup, then on every interval until ctx is cancelled.
func (r *ViewRefresher) Run(ctx context.Context, interval time.Duration) {
	if err := r.Refresh(ctx); err != nil {
		log.Printf("[db] initial view refresh failed: %v", err)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.Refresh(ctx); err != nil {
				log.Printf("[db] view refresh failed: %v", err)
			}
		}
	}
}
