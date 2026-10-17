package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"exchange/internal/config"
	internalRedis "exchange/internal/redis"
	"exchange/internal/ws"
)

// main is the entrypoint for the WebSocket gateway process.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[ws] failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Connect to Redis (used for pub/sub channel forwarding).
	redisURL := cfg.RedisURL
	log.Printf("[ws] connecting to Redis at %s...", redisURL)
	rc, err := internalRedis.Connect(ctx, redisURL)
	if err != nil {
		log.Fatalf("[ws] Redis connect failed: %v", err)
	}
	defer func() { _ = rc.Close() }()
	log.Println("[ws] connected to Redis")

	// Default WS port is 3001; override via WS_PORT env var.
	wsPort := os.Getenv("WS_PORT")
	if wsPort == "" {
		wsPort = "3001"
	}
	addr := ":" + wsPort

	server := ws.New(addr, rc.Client)

	// Run in a goroutine so we can wait for SIGTERM.
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Run()
	}()

	select {
	case <-ctx.Done():
		log.Println("[ws] shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("[ws] shutdown error: %v", err)
		}
	case err := <-errCh:
		if err != nil {
			log.Fatalf("[ws] server error: %v", err)
		}
	}
}
