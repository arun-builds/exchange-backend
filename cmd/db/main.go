package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/metrics"
	"exchange/internal/persistence"
	"exchange/internal/redis"
)

const viewRefreshInterval = 10 * time.Second

// The db service consumes trade events from Redis, persists them to
// TimescaleDB, and keeps the kline materialized views fresh.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	redisClient, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("error closing redis client: %v", err)
		}
	}()

	stopMetrics, err := metrics.Listen(":" + cfg.DBMetricsPort)
	if err != nil {
		log.Fatalf("[db] metrics listener: %v", err)
	}
	defer stopMetrics()

	processor := persistence.NewProcessor(db, redisClient)
	refresher := persistence.NewViewRefresher(db)

	var workers sync.WaitGroup
	workers.Go(func() { processor.Run(ctx) })
	workers.Go(func() { refresher.Run(ctx, viewRefreshInterval) })

	log.Printf("[db] service running (trade processor + %s view refresh)", viewRefreshInterval)
	<-ctx.Done()
	workers.Wait()
	log.Println("[db] service stopped")
}
