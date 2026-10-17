package engine

import (
	"encoding/json"
	"log"
	"os"
	"time"
)

const snapshotPath = "./snapshot.json"

// StartSnapshotWorker saves a snapshot to disk every 3 seconds in the background.
func StartSnapshotWorker(e *Engine) {
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := SaveSnapshot(e); err != nil {
				log.Printf("[snapshot] save error: %v", err)
			}
		}
	}()
}

// SaveSnapshot serialises the engine state and writes it to snapshot.json.
func SaveSnapshot(e *Engine) error {
	snap := e.GetSnapshot()
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return os.WriteFile(snapshotPath, b, 0o644)
}

// LoadSnapshot reads and parses snapshot.json.
// Returns (nil, nil) if the file does not exist.
func LoadSnapshot() (*Snapshot, error) {
	b, err := os.ReadFile(snapshotPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}
