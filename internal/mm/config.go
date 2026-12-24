// Package mm implements a simple market-maker bot that quotes both sides of a
// market through the HTTP API.
package mm

import (
	"os"
	"strconv"
	"time"
)

// Config for the market-maker bot.
// The API listens on :8080, and the engine seeds a TATA_INR book with
// balances for users 1, 2 and 5, hence the defaults below.
type Config struct {
	BaseURL   string
	Market    string
	UserID    string
	TotalBids int
	TotalAsks int
	Interval  time.Duration
}

// LoadConfig reads Config from the environment, falling back to defaults.
func LoadConfig() Config {
	return Config{
		BaseURL:   envOr("MM_BASE_URL", "http://localhost:8080"),
		Market:    envOr("MM_MARKET", "TATA_INR"),
		UserID:    envOr("MM_USER_ID", "5"),
		TotalBids: envIntOr("MM_TOTAL_BIDS", 15),
		TotalAsks: envIntOr("MM_TOTAL_ASKS", 15),
		Interval:  time.Duration(envIntOr("MM_INTERVAL_MS", 1000)) * time.Millisecond,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envIntOr(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
