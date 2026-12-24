package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"exchange/internal/config"
	"exchange/internal/redis"
	"exchange/internal/ws"
)

// The ws service is a WebSocket gateway that forwards Redis pub/sub streams
// (trades, depth) to subscribed browser clients.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[ws] failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rc, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("[ws] redis connect failed: %v", err)
	}
	defer func() { _ = rc.Close() }()

	server := ws.New(":"+cfg.WSPort, rc.Client)

	errCh := make(chan error, 1)
	go func() { errCh <- server.Run() }()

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
