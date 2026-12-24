package engine

import (
	"fmt"
	"math"
)

// UserBalance maps an asset symbol to a user's available and locked amounts.
type UserBalance map[string]AssetBalance

// AssetBalance holds the available and locked amount for one asset.
type AssetBalance struct {
	Available float64 `json:"available"`
	Locked    float64 `json:"locked"`
}

func orderReserve(base, quote, side string, price, quantity float64) (string, float64) {
	if side == "buy" {
		return quote, price * quantity
	}
	return base, quantity
}

func (b UserBalance) adjust(asset string, available, locked float64) {
	balance := b[asset]
	balance.Available += available
	balance.Locked += locked
	b[asset] = balance
}

func (e *Engine) checkAndLockFunds(base, quote, side, userID string, price, quantity float64) error {
	asset, required := orderReserve(base, quote, side, price, quantity)
	if product := price * quantity; math.IsInf(product, 0) || product == 0 {
		return fmt.Errorf("order value is out of range")
	}
	available := e.balances[userID][asset].Available
	if available < required {
		return fmt.Errorf("insufficient funds: need %g %s, have %g", required, asset, available)
	}
	e.getOrCreateBalance(userID).adjust(asset, -required, required)
	return nil
}

func (e *Engine) updateBalance(userID, base, quote, side string, fills []Fill, orderPrice float64) {
	for _, fill := range fills {
		price := mustFloat(fill.Price)
		buyerID, sellerID, buyerLimit := fill.OtherUserID, userID, price
		if side == "buy" {
			buyerID, sellerID, buyerLimit = userID, fill.OtherUserID, orderPrice
		}

		value := fill.Qty * price
		reserved := fill.Qty * buyerLimit
		buyer := e.getOrCreateBalance(buyerID)
		// A buy taker reserves at its limit and gets back any price improvement.
		buyer.adjust(quote, reserved-value, -reserved)
		buyer.adjust(base, fill.Qty, 0)

		seller := e.getOrCreateBalance(sellerID)
		seller.adjust(quote, value, 0)
		seller.adjust(base, 0, -fill.Qty)
	}
}

func (e *Engine) onRamp(userID, amountStr string) error {
	if userID == "" {
		return fmt.Errorf("userId is required")
	}
	amount, err := positiveNumber(amountStr)
	if err != nil {
		return fmt.Errorf("bad amount: %w", err)
	}
	if math.IsInf(e.balances[userID][BaseCurrency].Available+amount, 0) {
		return fmt.Errorf("balance is out of range")
	}
	e.getOrCreateBalance(userID).adjust(BaseCurrency, amount, 0)
	return nil
}

// setBaseBalances seeds demo balances for users 1, 2 and 5.
func (e *Engine) setBaseBalances() {
	for _, userID := range []string{"1", "2", "5"} {
		e.balances[userID] = UserBalance{
			BaseCurrency: {Available: 10_000_000},
			"TATA":       {Available: 10_000_000},
		}
	}
}

func (e *Engine) getOrCreateBalance(userID string) UserBalance {
	balance, ok := e.balances[userID]
	if !ok {
		balance = UserBalance{BaseCurrency: AssetBalance{}}
		e.balances[userID] = balance
	}
	return balance
}
