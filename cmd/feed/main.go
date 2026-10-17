package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type Symbol struct {
	Name          string `json:"name"`
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
}

type Tick struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Time   *string `json:"time,omitempty"`
}

type Order struct {
	Market   string `json:"market"`
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
	Side     string `json:"side"` // "buy" | "sell"
	UserID   string `json:"userId"`
}

type Feeder struct {
	baseURL string
	client  *http.Client
	rng     *rand.Rand
}

func newFeeder(baseURL string) *Feeder {
	return &Feeder{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 5 * time.Second},
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (f *Feeder) post(endpoint string, payload any) ([]byte, int, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	resp, err := f.client.Post(f.baseURL+endpoint, "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode, nil
}

func (f *Feeder) get(endpoint string) ([]byte, int, error) {
	resp, err := f.client.Get(f.baseURL + endpoint)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode, nil
}

func (f *Feeder) checkHealth() error {
	body, status, err := f.get("/health")
	if err != nil {
		return fmt.Errorf("cannot connect to %s/health: %w", f.baseURL, err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("health returned status %d: %s", status, string(body))
	}
	log.Printf("[feed] connected to API at %s. Health: %s", f.baseURL, string(body))
	return nil
}

func (f *Feeder) seedSymbols() {
	symbols := []Symbol{
		{Name: "TATA_INR", BaseCurrency: "TATA", QuoteCurrency: "INR"},
		{Name: "BTC-USD", BaseCurrency: "BTC", QuoteCurrency: "USD"},
		{Name: "ETH-USD", BaseCurrency: "ETH", QuoteCurrency: "USD"},
	}

	for _, s := range symbols {
		body, code, err := f.post("/api/v1/symbols", s)
		if err != nil {
			log.Printf("[feed] symbol %s error: %v", s.Name, err)
			continue
		}
		if code == http.StatusCreated {
			log.Printf("[feed] registered symbol %s (201)", s.Name)
		} else {
			log.Printf("[feed] symbol %s exists or returned %d: %s", s.Name, code, string(body))
		}
	}
}

func (f *Feeder) seedTicks(market string, basePrice float64) {
	log.Printf("[feed] inserting historical ticks for %s into TimescaleDB...", market)
	now := time.Now().UTC()

	// Insert 25 ticks distributed over the last hour
	for i := 25; i >= 0; i-- {
		t := now.Add(-time.Duration(i*120) * time.Second)
		tStr := t.Format(time.RFC3339)
		price := basePrice + (f.rng.Float64()-0.48)*6.0
		vol := float64(int(f.rng.Float64()*400+100)) / 100.0

		_, _, _ = f.post("/api/v1/ticks", Tick{
			Symbol: market,
			Price:  price,
			Volume: vol,
			Time:   &tStr,
		})
	}
	log.Printf("[feed] ticks inserted for %s", market)
}

func (f *Feeder) seedOrderbook(market string) {
	log.Printf("[feed] seeding resting orders in orderbook for %s...", market)

	// Resting bids below spread
	bids := []struct {
		price string
		qty   string
		user  string
	}{
		{"1001.30", "3.0", "5"},
		{"1001.00", "5.0", "5"},
		{"1000.70", "4.0", "5"},
		{"1000.50", "8.0", "5"},
		{"1000.00", "15.0", "1"},
		{"999.80", "10.0", "1"},
		{"999.50", "12.0", "1"},
		{"999.00", "20.0", "1"},
	}

	// Resting asks above spread
	asks := []struct {
		price string
		qty   string
		user  string
	}{
		{"1005.50", "4.0", "5"},
		{"1005.80", "6.0", "5"},
		{"1006.00", "10.0", "5"},
		{"1006.50", "8.5", "5"},
		{"1007.00", "14.0", "2"},
		{"1007.50", "20.0", "2"},
		{"1008.00", "25.0", "2"},
	}

	for _, b := range bids {
		_, code, _ := f.post("/api/v1/order", Order{
			Market:   market,
			Price:    b.price,
			Quantity: b.qty,
			Side:     "buy",
			UserID:   b.user,
		})
		if code == http.StatusOK {
			log.Printf("[feed] placed resting bid: %s @ %s (user %s)", b.qty, b.price, b.user)
		}
	}

	for _, a := range asks {
		_, code, _ := f.post("/api/v1/order", Order{
			Market:   market,
			Price:    a.price,
			Quantity: a.qty,
			Side:     "sell",
			UserID:   a.user,
		})
		if code == http.StatusOK {
			log.Printf("[feed] placed resting ask: %s @ %s (user %s)", a.qty, a.price, a.user)
		}
	}
}

// executeCrossingTrades submits orders that cross the spread to trigger
// actual matching engine executions, fills, WS trades, and kline views!
func (f *Feeder) executeCrossingTrades(market string) {
	log.Printf("[feed] executing crossing orders to generate fills & trades for %s...", market)

	crossingOrders := []struct {
		side  string
		price string
		qty   string
		user  string
	}{
		// User 1 buys at 1005.50 (matches lowest ask)
		{"buy", "1005.50", "1.5", "1"},
		// User 2 sells at 1001.30 (matches highest bid)
		{"sell", "1001.30", "1.0", "2"},
		// User 1 buys at 1005.80 (matches ask)
		{"buy", "1005.80", "2.0", "1"},
		// User 2 sells at 1001.00 (matches bid)
		{"sell", "1001.00", "1.5", "2"},
	}

	for _, o := range crossingOrders {
		body, code, err := f.post("/api/v1/order", Order{
			Market:   market,
			Price:    o.price,
			Quantity: o.qty,
			Side:     o.side,
			UserID:   o.user,
		})
		if err == nil && code == http.StatusOK {
			log.Printf("[feed] executed MATCHING %s trade: %s @ %s (user %s) -> %s",
				o.side, o.qty, o.price, o.user, string(body))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (f *Feeder) runContinuous(ctx context.Context, market string) {
	log.Printf("[feed] entering continuous quoting and trade stream mode (Ctrl+C to stop)...")
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()

	basePrice := 1003.50

	for {
		select {
		case <-ctx.Done():
			log.Println("[feed] stopped")
			return
		case <-ticker.C:
			// 1. Insert latest tick
			delta := (f.rng.Float64() - 0.49) * 2.0
			basePrice = basePrice + delta
			vol := float64(int(f.rng.Float64()*300+50)) / 100.0

			_, _, _ = f.post("/api/v1/ticks", Tick{
				Symbol: market,
				Price:  basePrice,
				Volume: vol,
			})

			// 2. Alternate between matching a small trade and placing a quote
			if f.rng.Float64() > 0.5 {
				// Buy fill
				askPrice := fmt.Sprintf("%.2f", basePrice+1.5)
				_, _, _ = f.post("/api/v1/order", Order{
					Market:   market,
					Price:    askPrice,
					Quantity: "0.5",
					Side:     "sell",
					UserID:   "5",
				})
				_, _, _ = f.post("/api/v1/order", Order{
					Market:   market,
					Price:    askPrice,
					Quantity: "0.5",
					Side:     "buy",
					UserID:   "1",
				})
			} else {
				// Bid fill
				bidPrice := fmt.Sprintf("%.2f", basePrice-1.5)
				_, _, _ = f.post("/api/v1/order", Order{
					Market:   market,
					Price:    bidPrice,
					Quantity: "0.5",
					Side:     "buy",
					UserID:   "5",
				})
				_, _, _ = f.post("/api/v1/order", Order{
					Market:   market,
					Price:    bidPrice,
					Quantity: "0.5",
					Side:     "sell",
					UserID:   "2",
				})
			}
		}
	}
}

func main() {
	var (
		baseURL    = flag.String("api", "http://localhost:8080", "Base URL of the Exchange API")
		market     = flag.String("market", "TATA_INR", "Market to feed")
		continuous = flag.Bool("watch", false, "Keep running and feeding continuous live ticks & trades")
	)
	flag.Parse()

	feeder := newFeeder(*baseURL)

	if err := feeder.checkHealth(); err != nil {
		log.Fatalf("[feed] error: %v", err)
	}

	feeder.seedSymbols()
	feeder.seedTicks(*market, 1003.5)
	feeder.seedTicks("BTC-USD", 68500.0)
	feeder.seedOrderbook(*market)
	feeder.executeCrossingTrades(*market)

	log.Println("[feed] initial seed complete! Real orders, ticks & trades populated in engine & TimescaleDB.")

	if *continuous {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		feeder.runContinuous(ctx, *market)
	}
}
