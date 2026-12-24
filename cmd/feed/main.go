package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"exchange/internal/feed"
)

// The feed command seeds a running API with demo data, optionally streaming
// live ticks and trades until interrupted.
func main() {
	var (
		baseURL = flag.String("api", "http://localhost:8080", "base URL of the exchange API")
		market  = flag.String("market", "TATA_INR", "market to feed")
		watch   = flag.Bool("watch", false, "keep streaming live ticks and trades")
	)
	flag.Parse()

	feeder := feed.New(*baseURL)
	if err := feeder.CheckHealth(); err != nil {
		log.Fatalf("[feed] %v", err)
	}

	feeder.Seed(*market)

	if !*watch {
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	feeder.Watch(ctx, *market)
}
