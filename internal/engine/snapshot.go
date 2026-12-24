package engine

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
)

const snapshotPath = "./snapshot.json"

// Snapshot is the serialisable engine state.
type Snapshot struct {
	Orderbooks []OrderbookSnapshot    `json:"orderbooks"`
	Balances   map[string]UserBalance `json:"balances"`
}

// OrderbookSnapshot is one orderbook's serialisable state.
type OrderbookSnapshot struct {
	BaseAsset    string  `json:"baseAsset"`
	Bids         []Order `json:"bids"`
	Asks         []Order `json:"asks"`
	LastTradeID  int64   `json:"lastTradeId"`
	CurrentPrice float64 `json:"currentPrice"`
}

// GetSnapshot captures the current engine state.
func (e *Engine) GetSnapshot() Snapshot {
	snap := Snapshot{Balances: make(map[string]UserBalance, len(e.balances))}
	for _, ob := range e.orderbooks {
		snap.Orderbooks = append(snap.Orderbooks, OrderbookSnapshot{
			BaseAsset:    ob.BaseAsset,
			Bids:         slices.Clone(ob.Bids),
			Asks:         slices.Clone(ob.Asks),
			LastTradeID:  ob.LastTradeID,
			CurrentPrice: ob.CurrentPrice,
		})
	}
	for userID, balance := range e.balances {
		snap.Balances[userID] = maps.Clone(balance)
	}
	return snap
}

// SaveSnapshot serialises the engine state to snapshot.json.
func SaveSnapshot(e *Engine) error {
	data, err := json.Marshal(e.GetSnapshot())
	if err != nil {
		return err
	}
	// Write beside the destination so rename replaces it atomically.
	file, err := os.CreateTemp(".", ".snapshot-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), snapshotPath)
}

// LoadSnapshot reads snapshot.json and returns nil when the file is absent.
func LoadSnapshot() (*Snapshot, error) {
	data, err := os.ReadFile(snapshotPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}
