package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"syscall"

	"exchange/internal/config"
	"exchange/internal/engine"
	internalRedis "exchange/internal/redis"
)

// main is the entrypoint for the matching engine process:
//   - Optionally restores state from snapshot.json (WITH_SNAPSHOT env var)
//   - Connects to Redis
//   - Loops forever, popping messages off the "messages" list and processing them
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[engine] failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Connect to Redis.
	log.Printf("[engine] connecting to Redis at %s...", cfg.RedisURL)
	rc, err := internalRedis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("[engine] Redis connect failed: %v", err)
	}
	defer func() { _ = rc.Close() }()
	log.Println("[engine] connected to Redis")

	rm := engine.NewRedisManager(rc.Client)

	// Optionally restore from snapshot (WITH_SNAPSHOT env var).
	var eng *engine.Engine
	if os.Getenv("WITH_SNAPSHOT") != "" {
		snap, err := engine.LoadSnapshot()
		if err != nil {
			log.Printf("[engine] snapshot load error (starting fresh): %v", err)
		}
		if snap != nil {
			log.Println("[engine] restoring from snapshot")
			eng = engine.NewFromSnapshot(rm, *snap)
		} else {
			log.Println("[engine] no snapshot found, starting fresh")
			eng = engine.New(rm)
		}
	} else {
		eng = engine.New(rm)
	}

	// Start background snapshot writer (every 3 s).
	engine.StartSnapshotWorker(eng)

	log.Println("[engine] ready — waiting for messages")

	// Main loop: blocking-pop from "messages", dispatch to engine.
	for {
		select {
		case <-ctx.Done():
			log.Println("[engine] shutting down")
			if err := engine.SaveSnapshot(eng); err != nil {
				log.Printf("[engine] final snapshot error: %v", err)
			}
			return
		default:
		}

		raw, err := rm.PopMessage(ctx)
		if err != nil {
			// Context cancelled — exit cleanly.
			if ctx.Err() != nil {
				log.Println("[engine] shutting down")
				_ = engine.SaveSnapshot(eng)
				return
			}
			log.Printf("[engine] PopMessage error: %v", err)
			continue
		}
		if raw == "" {
			continue
		}

		var env engine.Envelope
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			log.Printf("[engine] bad message (skipping): %v — raw: %s", err, raw)
			continue
		}

		eng.Process(ctx, env)
	}
}
