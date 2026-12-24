// Package feed seeds a running exchange with demo symbols, ticks, orders, and
// trades. It is intended for local development and live demos.
package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"time"
)

type symbol struct {
	Name          string `json:"name"`
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
}

type tick struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Time   *string `json:"time,omitempty"`
}

type order struct {
	Market   string `json:"market"`
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
	Side     string `json:"side"`
	UserID   string `json:"userId"`
}

type level struct {
	price string
	qty   string
	user  string
}

// Feeder sends HTTP requests to a running exchange API.
type Feeder struct {
	baseURL string
	client  *http.Client
	rng     *rand.Rand
}

// New creates a Feeder targeting baseURL.
func New(baseURL string) *Feeder {
	return &Feeder{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 5 * time.Second},
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// CheckHealth verifies the API is reachable before seeding.
func (f *Feeder) CheckHealth() error {
	body, status, err := f.get("/health")
	if err != nil {
		return fmt.Errorf("cannot connect to %s/health: %w", f.baseURL, err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("health returned status %d: %s", status, body)
	}
	log.Printf("[feed] connected to API at %s", f.baseURL)
	return nil
}

// Seed inserts the demo symbols, historical ticks, resting orders, and a few
// crossing trades that exercise the matching engine.
func (f *Feeder) Seed(market string) {
	f.seedSymbols()
	f.seedTicks(market, 1003.5)
	f.seedTicks("BTC-USD", 68500.0)
	f.seedOrderbook(market)
	f.executeCrossingTrades(market)
	log.Println("[feed] initial seed complete")
}

// Watch streams live ticks and trades until ctx is cancelled.
func (f *Feeder) Watch(ctx context.Context, market string) {
	log.Println("[feed] streaming live ticks and trades (Ctrl+C to stop)")

	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()

	price := 1003.50
	for {
		select {
		case <-ctx.Done():
			log.Println("[feed] stopped")
			return
		case <-ticker.C:
			price += (f.rng.Float64() - 0.49) * 2.0
			volume := float64(int(f.rng.Float64()*300+50)) / 100.0

			f.postTick(tick{Symbol: market, Price: price, Volume: volume})

			if f.rng.Float64() > 0.5 {
				f.crossSpread(market, price+1.5, "sell", "5", "buy", "1")
			} else {
				f.crossSpread(market, price-1.5, "buy", "5", "sell", "2")
			}
		}
	}
}

func (f *Feeder) seedSymbols() {
	symbols := []symbol{
		{Name: "TATA_INR", BaseCurrency: "TATA", QuoteCurrency: "INR"},
		{Name: "BTC-USD", BaseCurrency: "BTC", QuoteCurrency: "USD"},
		{Name: "ETH-USD", BaseCurrency: "ETH", QuoteCurrency: "USD"},
	}

	for _, s := range symbols {
		body, status, err := f.post("/api/v1/symbols", s)
		if err != nil {
			log.Printf("[feed] symbol %s error: %v", s.Name, err)
			continue
		}
		if status == http.StatusCreated {
			log.Printf("[feed] registered symbol %s", s.Name)
		} else {
			log.Printf("[feed] symbol %s already exists or returned %d: %s", s.Name, status, body)
		}
	}
}

func (f *Feeder) seedTicks(market string, basePrice float64) {
	log.Printf("[feed] inserting historical ticks for %s", market)

	now := time.Now().UTC()
	for i := 25; i >= 0; i-- {
		timestamp := now.Add(-time.Duration(i*120) * time.Second).Format(time.RFC3339)
		price := basePrice + (f.rng.Float64()-0.48)*6.0
		volume := float64(int(f.rng.Float64()*400+100)) / 100.0

		f.postTick(tick{
			Symbol: market,
			Price:  price,
			Volume: volume,
			Time:   &timestamp,
		})
	}
}

func (f *Feeder) seedOrderbook(market string) {
	log.Printf("[feed] seeding resting orders for %s", market)

	bids := []level{
		{"1001.30", "3.0", "5"},
		{"1001.00", "5.0", "5"},
		{"1000.70", "4.0", "5"},
		{"1000.50", "8.0", "5"},
		{"1000.00", "15.0", "1"},
		{"999.80", "10.0", "1"},
		{"999.50", "12.0", "1"},
		{"999.00", "20.0", "1"},
	}
	asks := []level{
		{"1005.50", "4.0", "5"},
		{"1005.80", "6.0", "5"},
		{"1006.00", "10.0", "5"},
		{"1006.50", "8.5", "5"},
		{"1007.00", "14.0", "2"},
		{"1007.50", "20.0", "2"},
		{"1008.00", "25.0", "2"},
	}

	for _, b := range bids {
		f.placeResting(market, "buy", b)
	}
	for _, a := range asks {
		f.placeResting(market, "sell", a)
	}
}

func (f *Feeder) postTick(data tick) {
	body, status, err := f.post("/api/v1/ticks", data)
	if err != nil || status != http.StatusCreated {
		log.Printf("[feed] tick for %s failed (status=%d): %v %s", data.Symbol, status, err, body)
	}
}

func (f *Feeder) placeResting(market, side string, l level) {
	if _, ok := f.postOrder(order{Market: market, Price: l.price, Quantity: l.qty, Side: side, UserID: l.user}); ok {
		log.Printf("[feed] placed %s: %s @ %s (user %s)", side, l.qty, l.price, l.user)
	}
}

func (f *Feeder) postOrder(data order) ([]byte, bool) {
	body, status, err := f.post("/api/v1/order", data)
	if err != nil || status != http.StatusOK {
		log.Printf("[feed] %s order for %s failed (status=%d): %v %s", data.Side, data.Market, status, err, body)
		return nil, false
	}
	return body, true
}

// executeCrossingTrades submits orders that cross the spread, producing fills,
// WebSocket trade events, and kline data.
func (f *Feeder) executeCrossingTrades(market string) {
	log.Printf("[feed] executing crossing trades for %s", market)

	crossing := []struct {
		side  string
		price string
		qty   string
		user  string
	}{
		{"buy", "1005.50", "1.5", "1"},
		{"sell", "1001.30", "1.0", "2"},
		{"buy", "1005.80", "2.0", "1"},
		{"sell", "1001.00", "1.5", "2"},
	}

	for _, o := range crossing {
		body, ok := f.postOrder(order{
			Market:   market,
			Price:    o.price,
			Quantity: o.qty,
			Side:     o.side,
			UserID:   o.user,
		})
		if ok {
			log.Printf("[feed] submitted crossing %s: %s @ %s -> %s", o.side, o.qty, o.price, body)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (f *Feeder) crossSpread(market string, price float64, makerSide, makerUser, takerSide, takerUser string) {
	priceStr := fmt.Sprintf("%.2f", price)
	_, ok := f.postOrder(order{Market: market, Price: priceStr, Quantity: "0.5", Side: makerSide, UserID: makerUser})
	if ok {
		f.postOrder(order{Market: market, Price: priceStr, Quantity: "0.5", Side: takerSide, UserID: takerUser})
	}
}

func (f *Feeder) post(endpoint string, payload any) ([]byte, int, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	resp, err := f.client.Post(f.baseURL+endpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return body, resp.StatusCode, err
}

func (f *Feeder) get(endpoint string) ([]byte, int, error) {
	resp, err := f.client.Get(f.baseURL + endpoint)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return body, resp.StatusCode, err
}
