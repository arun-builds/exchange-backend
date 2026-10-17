package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/dbprocessor"
	"exchange/internal/redis"
)

// db service: trade persistence + kline view refresher.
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
	log.Println("db service: connected to TimescaleDB")

	redisClient, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("error closing redis client: %v", err)
		}
	}()
	log.Println("db service: connected to Redis")

	processor := dbprocessor.NewProcessor(db, redisClient)
	cron := dbprocessor.NewCron(db)

	go processor.Run(ctx)
	go cron.Run(ctx, 10*time.Second)

	log.Println("db service running (processor + 10s view refresh)")
	<-ctx.Done()
	log.Println("db service stopped")
}
