package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"exchange/internal/config"
	"exchange/internal/engine"
	"exchange/internal/metrics"
	"exchange/internal/redis"
)

// The engine service pops commands off the "messages" Redis list, executes them
// against the in-memory orderbooks, and publishes the resulting events.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[engine] failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rc, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("[engine] redis connect failed: %v", err)
	}
	defer func() { _ = rc.Close() }()

	stopMetrics, err := metrics.Listen(":" + cfg.EngineMetricsPort)
	if err != nil {
		log.Fatalf("[engine] metrics listener: %v", err)
	}
	defer stopMetrics()

	rm := engine.NewRedisManager(rc.Client)
	eng := newEngine(rm)
	defer shutdown(eng)
	snapshots := time.NewTicker(3 * time.Second)
	defer snapshots.Stop()

	log.Println("[engine] ready — waiting for messages")
	for ctx.Err() == nil {
		// Snapshot between commands so matching and capture share one state owner.
		select {
		case <-snapshots.C:
			if err := engine.SaveSnapshot(eng); err != nil {
				log.Printf("[engine] snapshot save error: %v", err)
			}
		default:
		}

		raw, err := rm.PopMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("[engine] pop message error: %v", err)
			continue
		}
		if raw == "" {
			continue
		}

		var envelope engine.Envelope
		if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
			log.Printf("[engine] skipping malformed message: %v — raw: %s", err, raw)
			continue
		}
		eng.Process(ctx, envelope)
	}
}

// newEngine restores from snapshot.json when WITH_SNAPSHOT is set.
func newEngine(rm *engine.RedisManager) *engine.Engine {
	if os.Getenv("WITH_SNAPSHOT") == "" {
		return engine.New(rm)
	}

	snap, err := engine.LoadSnapshot()
	if err != nil {
		log.Printf("[engine] snapshot load error (starting fresh): %v", err)
		return engine.New(rm)
	}
	if snap == nil {
		log.Println("[engine] no snapshot found, starting fresh")
		return engine.New(rm)
	}
	log.Println("[engine] restoring from snapshot")
	return engine.NewFromSnapshot(rm, *snap)
}

func shutdown(eng *engine.Engine) {
	log.Println("[engine] shutting down")
	if err := engine.SaveSnapshot(eng); err != nil {
		log.Printf("[engine] final snapshot error: %v", err)
	}
}
