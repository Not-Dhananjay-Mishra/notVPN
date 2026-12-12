package communication

import "sync"

type DataTransfer struct {
	OutBytes uint64 `json:"out_bytes"`
	InBytes  uint64 `json:"in_bytes"`
	mu       sync.Mutex
}

func CountInOutBoundBytes(dt *DataTransfer, cfg *Config) {
	for n := range cfg.DataInBytes {
		dt.mu.Lock()

		switch {
		case n > 0:
			dt.InBytes += uint64(n)

		case n < 0:
			dt.OutBytes += uint64(-n)
		}

		dt.mu.Unlock()
	}
}

func (dt *DataTransfer) Snapshot() (uint64, uint64) {
	dt.mu.Lock()
	defer dt.mu.Unlock()

	return dt.OutBytes, dt.InBytes
}
