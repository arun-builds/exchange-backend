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

	// Connect to TimescaleDB
	log.Printf("Connecting to TimescaleDB at %s:%s (db: %s)...", cfg.DBHost, cfg.DBPort, cfg.DBName)
	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Printf("Warning: Database connection failed: %v", err)
		log.Printf("Ensure TimescaleDB is running (e.g. 'docker compose up -d') and migrations applied.")
	} else {
		defer db.Close()
		log.Println("Connected to TimescaleDB successfully!")
	}

	// Connect to Redis
	log.Printf("Connecting to Redis at %s:%s...", cfg.RedisHost, cfg.RedisPort)
	redisClient, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Printf("Warning: Redis connection failed: %v", err)
		log.Printf("Ensure Redis is running (e.g. 'docker compose up -d').")
	} else {
		defer func() {
			if err := redisClient.Close(); err != nil {
				log.Printf("Error closing Redis client: %v", err)
			}
		}()
		log.Println("Connected to Redis successfully!")
	}

	srv := api.New(cfg, db, redisClient)
	srv.Run()
}
