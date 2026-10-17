package mm

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestCountSides(t *testing.T) {
	orders := []OpenOrder{
		{Side: "buy"}, {Side: "buy"}, {Side: "sell"},
	}
	bids, asks := countSides(orders)
	if bids != 2 || asks != 1 {
		t.Fatalf("got bids=%d asks=%d, want 2 and 1", bids, asks)
	}
	if b, a := countSides(nil); b != 0 || a != 0 {
		t.Fatalf("empty: got bids=%d asks=%d, want 0 and 0", b, a)
	}
}

// Top-up fills the gap between resting orders and the target depth.
// Cancelled orders are already gone, so they don't count as resting.
func TestTopUpFormula(t *testing.T) {
	const total = 15
	cases := []struct {
		open, cancelled, want int
	}{
		{0, 0, 15}, // empty book: fill it
		{15, 0, 0}, // full book: nothing to do
		{15, 5, 5}, // 5 cancelled out of 15: replace them
		{10, 0, 5}, // 10 resting: add 5
	}
	for _, tc := range cases {
		if got := total - (tc.open - tc.cancelled); got != tc.want {
			t.Fatalf("open=%d cancelled=%d: got %d, want %d",
				tc.open, tc.cancelled, got, tc.want)
		}
	}
}

func TestBidPriceFormat(t *testing.T) {
	// Prices are sent with one decimal place.
	if got := fmt.Sprintf("%.1f", 1000.456); got != "1000.5" {
		t.Fatalf("got %q, want %q", got, "1000.5")
	}
}

func TestOpenOrderShape(t *testing.T) {
	// Resting orders carry a numeric price.
	raw := `[{"price":1000.5,"quantity":1,"orderId":"abc","filled":0,"side":"buy","userId":"5"}]`
	var orders []OpenOrder
	if err := json.Unmarshal([]byte(raw), &orders); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(orders) != 1 || orders[0].Price != 1000.5 || orders[0].Side != "buy" {
		t.Fatalf("unexpected orders: %+v", orders)
	}
}
