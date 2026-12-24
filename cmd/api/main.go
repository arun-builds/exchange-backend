package main

import (
	"context"
	"log"

	"exchange/internal/api"
	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/redis"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The API degrades gracefully when the datastores are unavailable, so a
	// failed connection is logged rather than fatal.
	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Printf("warning: database connection failed: %v", err)
	} else {
		defer db.Close()
		log.Println("connected to TimescaleDB")
	}

	redisClient, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Printf("warning: redis connection failed: %v", err)
	} else {
		defer func() {
			if err := redisClient.Close(); err != nil {
				log.Printf("error closing redis client: %v", err)
			}
		}()
		log.Println("connected to Redis")
	}

	api.New(cfg, db, redisClient).Run()
}
