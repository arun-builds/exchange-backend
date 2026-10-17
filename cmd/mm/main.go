package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"exchange/internal/mm"
)

// mm service: market-maker bot quoting against the matching engine.
func main() {
	cfg := mm.LoadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mm.New(cfg).Run(ctx)
}
