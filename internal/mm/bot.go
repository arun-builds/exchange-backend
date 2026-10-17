package mm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

// OpenOrder is one resting order as returned by
// GET /api/v1/order/open (price is numeric).
type OpenOrder struct {
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
	OrderID  string  `json:"orderId"`
	Filled   float64 `json:"filled"`
	Side     string  `json:"side"` // "buy" | "sell"
	UserID   string  `json:"userId"`
}

// Bot is a simple market-maker: every tick it pulls its open orders,
// cancels stale quotes and tops the book back up to the target depth.
type Bot struct {
	cfg    Config
	client *http.Client
	rng    *rand.Rand
}

// New creates a Bot with the given config.
func New(cfg Config) *Bot {
	return &Bot{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Run loops until ctx is cancelled, quoting every cfg.Interval.
// A failed tick is logged and retried on the next interval.
func (b *Bot) Run(ctx context.Context) {
	log.Printf("[mm] quoting %s as user %s (target %dx%d) via %s every %s",
		b.cfg.Market, b.cfg.UserID, b.cfg.TotalBids, b.cfg.TotalAsks,
		b.cfg.BaseURL, b.cfg.Interval)

	ticker := time.NewTicker(b.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("[mm] stopped")
			return
		case <-ticker.C:
			if err := b.quoteOnce(ctx); err != nil {
				log.Printf("[mm] tick failed (retrying): %v", err)
			}
		}
	}
}

// quoteOnce performs a single market-making iteration.
func (b *Bot) quoteOnce(ctx context.Context) error {
	refPrice := 1000 + b.rng.Float64()*10

	orders, err := b.fetchOpenOrders(ctx)
	if err != nil {
		return fmt.Errorf("fetch open orders: %w", err)
	}

	totalBids, totalAsks := countSides(orders)

	cancelledBids := b.cancelBidsAbove(ctx, orders, refPrice)
	cancelledAsks := b.cancelAsksBelow(ctx, orders, refPrice)

	// Top up to the target depth. Cancelled orders are already gone from
	// the book, so top up against the remaining count.
	bidsToAdd := b.cfg.TotalBids - (totalBids - cancelledBids)
	asksToAdd := b.cfg.TotalAsks - (totalAsks - cancelledAsks)

	for bidsToAdd > 0 || asksToAdd > 0 {
		if bidsToAdd > 0 {
			if err := b.placeOrder(ctx, "buy", refPrice-b.rng.Float64()*1); err != nil {
				return fmt.Errorf("place bid: %w", err)
			}
			bidsToAdd--
		}
		if asksToAdd > 0 {
			if err := b.placeOrder(ctx, "sell", refPrice+b.rng.Float64()*1); err != nil {
				return fmt.Errorf("place ask: %w", err)
			}
			asksToAdd--
		}
	}
	return nil
}

// fetchOpenOrders returns resting orders: GET /api/v1/order/open?userId=&market=.
func (b *Bot) fetchOpenOrders(ctx context.Context) ([]OpenOrder, error) {
	url := fmt.Sprintf("%s/api/v1/order/open?userId=%s&market=%s",
		b.cfg.BaseURL, b.cfg.UserID, b.cfg.Market)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open orders: unexpected status %s", resp.Status)
	}
	var orders []OpenOrder
	if err := json.NewDecoder(resp.Body).Decode(&orders); err != nil {
		return nil, fmt.Errorf("open orders: decode: %w", err)
	}
	return orders, nil
}

// placeOrder posts an order: POST /api/v1/order {market, price, quantity, side, userId}.
func (b *Bot) placeOrder(ctx context.Context, side string, price float64) error {
	body, _ := json.Marshal(map[string]string{
		"market":   b.cfg.Market,
		"price":    fmt.Sprintf("%.1f", price), // one decimal place
		"quantity": "1",
		"side":     side,
		"userId":   b.cfg.UserID,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		b.cfg.BaseURL+"/api/v1/order", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("place %s order: unexpected status %s", side, resp.Status)
	}
	return nil
}

// cancelOrder deletes an order: DELETE /api/v1/order {orderId, market}.
func (b *Bot) cancelOrder(ctx context.Context, orderID string) error {
	body, _ := json.Marshal(map[string]string{
		"orderId": orderID,
		"market":  b.cfg.Market,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		b.cfg.BaseURL+"/api/v1/order", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cancel order %s: unexpected status %s", orderID, resp.Status)
	}
	return nil
}

// cancelBidsAbove cancels bids priced above ref (plus 10% random churn),
// concurrently. Returns the number of cancel requests issued.
func (b *Bot) cancelBidsAbove(ctx context.Context, orders []OpenOrder, ref float64) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	for _, o := range orders {
		if o.Side == "buy" && (o.Price > ref || b.rng.Float64() < 0.1) {
			wg.Add(1)
			go func(orderID string) {
				defer wg.Done()
				if err := b.cancelOrder(ctx, orderID); err != nil {
					log.Printf("[mm] cancel bid %s failed: %v", orderID, err)
					return
				}
				mu.Lock()
				count++
				mu.Unlock()
			}(o.OrderID)
		}
	}
	wg.Wait()
	return count
}

// cancelAsksBelow cancels asks priced below ref (plus 50% random churn),
// concurrently. Returns the number of cancel requests issued.
func (b *Bot) cancelAsksBelow(ctx context.Context, orders []OpenOrder, ref float64) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	for _, o := range orders {
		if o.Side == "sell" && (o.Price < ref || b.rng.Float64() < 0.5) {
			wg.Add(1)
			go func(orderID string) {
				defer wg.Done()
				if err := b.cancelOrder(ctx, orderID); err != nil {
					log.Printf("[mm] cancel ask %s failed: %v", orderID, err)
					return
				}
				mu.Lock()
				count++
				mu.Unlock()
			}(o.OrderID)
		}
	}
	wg.Wait()
	return count
}

// countSides tallies resting bids and asks.
func countSides(orders []OpenOrder) (bids, asks int) {
	for _, o := range orders {
		switch o.Side {
		case "buy":
			bids++
		case "sell":
			asks++
		}
	}
	return bids, asks
}
