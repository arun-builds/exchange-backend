package engine

import (
	"slices"
	"testing"
)

func testEngine() *Engine {
	return &Engine{balances: make(map[string]UserBalance)}
}

// A buy filled below its limit price must refund the improvement from
// locked to available instead of leaving it locked forever.
func TestUpdateBalanceBuyPriceImprovement(t *testing.T) {
	e := testEngine()
	e.balances["1"] = UserBalance{
		"INR":  {Available: 10_000_000 - 2000, Locked: 2000}, // buy 2 @ 1000 locked
		"TATA": {Available: 100, Locked: 0},
	}
	e.balances["2"] = UserBalance{
		"INR":  {Available: 50, Locked: 0},
		"TATA": {Available: 100, Locked: 2}, // sell 2 locked
	}

	fills := []Fill{{Price: "990", Qty: 2, TradeID: 0, OtherUserID: "2"}}
	e.updateBalance("1", "TATA", "INR", "buy", fills, 1000)

	buyer := e.balances["1"]["INR"]
	if buyer.Available != 10_000_000-1980 || buyer.Locked != 0 {
		t.Fatalf("buyer INR = %+v, want available=9998020 locked=0", buyer)
	}
	if got := e.balances["1"]["TATA"].Available; got != 102 {
		t.Fatalf("buyer TATA available = %v, want 102", got)
	}
	seller := e.balances["2"]["INR"]
	if seller.Available != 50+1980 {
		t.Fatalf("seller INR available = %v, want 2030", seller.Available)
	}
	if got := e.balances["2"]["TATA"].Locked; got != 0 {
		t.Fatalf("seller TATA locked = %v, want 0", got)
	}
}

// A fill at the limit price changes nothing vs the old behavior.
func TestUpdateBalanceBuyAtLimit(t *testing.T) {
	e := testEngine()
	e.balances["1"] = UserBalance{"INR": {Available: 9000, Locked: 1000}}
	e.balances["2"] = UserBalance{"INR": {Available: 0, Locked: 0}}

	e.updateBalance("1", "TATA", "INR", "buy",
		[]Fill{{Price: "1000", Qty: 1, OtherUserID: "2"}}, 1000)

	buyer := e.balances["1"]["INR"]
	if buyer.Available != 9000 || buyer.Locked != 0 {
		t.Fatalf("buyer INR = %+v, want available=9000 locked=0", buyer)
	}
}

// Depth levels must come out sorted: bids high→low, asks low→high.
func TestGetDepthSorted(t *testing.T) {
	ob := &Orderbook{
		Bids: []Order{
			{Price: 990, Quantity: 1, OrderID: "b1"},
			{Price: 995, Quantity: 1, OrderID: "b2"},
			{Price: 995, Quantity: 2, OrderID: "b3"},
		},
		Asks: []Order{
			{Price: 1000, Quantity: 1, OrderID: "a1"},
			{Price: 999, Quantity: 1, OrderID: "a2"},
		},
	}
	bids, asks := ob.GetDepth()

	wantBids := [][2]string{{"995", "3"}, {"990", "1"}}
	wantAsks := [][2]string{{"999", "1"}, {"1000", "1"}}
	if len(bids) != len(wantBids) {
		t.Fatalf("bids = %v, want %v", bids, wantBids)
	}
	for i := range wantBids {
		if bids[i] != wantBids[i] {
			t.Fatalf("bids = %v, want %v", bids, wantBids)
		}
	}
	if len(asks) != len(wantAsks) {
		t.Fatalf("asks = %v, want %v", asks, wantAsks)
	}
	for i := range wantAsks {
		if asks[i] != wantAsks[i] {
			t.Fatalf("asks = %v, want %v", asks, wantAsks)
		}
	}
}

func TestRemoveOrderReturnsRestingOrder(t *testing.T) {
	ob := &Orderbook{
		Bids: []Order{
			{Price: 990, Quantity: 2, OrderID: "x", Filled: 1},
			{Price: 991, Quantity: 1, OrderID: "y"},
		},
	}
	order, ok := ob.removeOrder("x")
	if !ok || order.Price != 990 || order.Filled != 1 {
		t.Fatalf("removed order = %+v, found = %v", order, ok)
	}
	if len(ob.Bids) != 1 || ob.Bids[0].OrderID != "y" {
		t.Fatalf("remaining bids = %+v, want only y", ob.Bids)
	}
	if _, ok := ob.removeOrder("missing"); ok {
		t.Fatal("expected ok=false for unknown order")
	}
}

func TestBuyerIsMaker(t *testing.T) {
	// A sell taker hits a resting bid, so the buyer is the maker.
	if !buyerIsMaker("sell") {
		t.Fatal("sell taker should make the buyer the maker")
	}
	// A buy taker lifts a resting ask, so the buyer is the taker.
	if buyerIsMaker("buy") {
		t.Fatal("buy taker should not be the maker")
	}
}

func TestMatchingPriceTimePriority(t *testing.T) {
	for _, side := range []string{"buy", "sell"} {
		t.Run(side, func(t *testing.T) {
			makerSide, bestPrice := "sell", 99.0
			if side == "sell" {
				makerSide, bestPrice = "buy", 101
			}
			ob := NewOrderbook("TATA", nil, nil, 0, 0)
			for _, maker := range []Order{
				{OrderID: "older", Side: makerSide, Price: 100, Quantity: 1},
				{OrderID: "best", Side: makerSide, Price: bestPrice, Quantity: 1},
				{OrderID: "newer", Side: makerSide, Price: 100, Quantity: 2},
			} {
				ob.AddOrder(&maker)
			}
			result := ob.AddOrder(&Order{Side: side, Price: 100, Quantity: 3})
			var makerIDs []string
			for _, fill := range result.Fills {
				makerIDs = append(makerIDs, fill.MakerOrderID)
			}
			if !slices.Equal(makerIDs, []string{"best", "older", "newer"}) || result.ExecutedQty != 3 {
				t.Fatalf("fills = %+v, executed = %v", result.Fills, result.ExecutedQty)
			}
			if order, ok := ob.removeOrder("newer"); !ok || order.Filled != 1 {
				t.Fatalf("partially filled order = %+v, found = %v", order, ok)
			}
		})
	}
}

func TestFilledLevelsIncludeRemovedPrices(t *testing.T) {
	got := filledLevels([][2]string{{"101", "2"}}, []Fill{{Price: "100"}, {Price: "100"}, {Price: "101"}})
	want := [][2]string{{"100", "0"}, {"101", "2"}}
	if !slices.Equal(got, want) {
		t.Fatalf("levels = %v, want %v", got, want)
	}
}

func TestInvalidOrderLeavesStateUnchanged(t *testing.T) {
	e := New(nil)
	for _, price := range []string{"NaN", "Inf", "0", "-1", "1e308"} {
		if _, err := e.createOrder(t.Context(), "TATA_INR", price, "2", "buy", "1"); err == nil {
			t.Fatalf("accepted price %q", price)
		}
	}
	if balance := e.balances["1"]["INR"]; balance.Available != 10_000_000 || balance.Locked != 0 {
		t.Fatalf("balance changed: %+v", balance)
	}
}
