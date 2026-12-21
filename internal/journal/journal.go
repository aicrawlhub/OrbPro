// Package journal is the local paper-trade journal.
package journal

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"sync"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/fees"
)

// Trade statuses.
const (
	Open      = "OPEN"
	Closed    = "CLOSED"
	TargetHit = "TARGET HIT"
	StopHit   = "SL HIT"
)

// Trade is one simulated position.
type Trade struct {
	ID     int64   `json:"id"`
	Time   string  `json:"time"`
	Ticker string  `json:"ticker"`
	Qty    int     `json:"qty"`
	Mode   string  `json:"mode"` // "5x MIS" or "1x CNC"
	Entry  float64 `json:"entry"`
	Stop   float64 `json:"stop"`
	Target float64 `json:"target"`
	Exit   float64 `json:"exit"`
	Status string  `json:"status"`
	NetPnL float64 `json:"net_pnl"`
}

// Summary totals the journal with open trades marked to market.
type Summary struct {
	Open       int     `json:"open"`
	Closed     int     `json:"closed"`
	Wins       int     `json:"wins"`
	WinRatePct int     `json:"win_rate_pct"`
	NetPnL     float64 `json:"net_pnl"`
}

// ErrNotFound is returned for an unknown trade id.
var ErrNotFound = errors.New("journal: trade not found")

// Journal persists trades in a JSON file.
type Journal struct {
	Path   string
	Now    func() time.Time
	mu     sync.Mutex
	trades []Trade
	lastID int64
}

// Load opens the journal at path; a missing or corrupt file starts empty.
func Load(path string, now func() time.Time) *Journal {
	j := &Journal{Path: path, Now: now}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &j.trades)
	}
	return j
}

// NetPnL is the trade's P&L at exit price after the quick fee estimate.
func NetPnL(t Trade, exit float64) float64 {
	gross := (exit - t.Entry) * float64(t.Qty)
	return math.Round((gross-fees.QuickEstimate(t.Entry, exit, t.Qty))*100) / 100
}

// List returns a copy of all trades, newest first.
func (j *Journal) List() []Trade {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]Trade(nil), j.trades...)
}

// Log records a new open trade and saves.
func (j *Journal) Log(t Trade) (Trade, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.Now()
	id := now.UnixMilli()
	if id <= j.lastID {
		id = j.lastID + 1
	}
	j.lastID = id
	t.ID, t.Time, t.Status, t.Exit, t.NetPnL = id, now.Format("03:04 PM"), Open, 0, 0
	if t.Qty < 1 {
		t.Qty = 1
	}
	j.trades = append([]Trade{t}, j.trades...)
	return t, j.save()
}

// Close exits an open trade at price.
func (j *Journal) Close(id int64, price float64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	for i := range j.trades {
		if j.trades[i].ID == id {
			if j.trades[i].Status != Open {
				return nil
			}
			j.trades[i].Exit, j.trades[i].Status = price, Closed
			j.trades[i].NetPnL = NetPnL(j.trades[i], price)
			return j.save()
		}
	}
	return ErrNotFound
}

// Delete removes a trade row (the × button).
func (j *Journal) Delete(id int64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	for i := range j.trades {
		if j.trades[i].ID == id {
			j.trades = append(j.trades[:i], j.trades[i+1:]...)
			return j.save()
		}
	}
	return ErrNotFound
}

// ClearClosed keeps only open trades.
func (j *Journal) ClearClosed() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	var keep []Trade
	for _, t := range j.trades {
		if t.Status == Open {
			keep = append(keep, t)
		}
	}
	j.trades = keep
	return j.save()
}

// Evaluate auto-closes open trades whose live price hit target or stop.
// It returns the trades that closed on this call.
func (j *Journal) Evaluate(prices map[string]float64) ([]Trade, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var hit []Trade
	for i := range j.trades {
		t := &j.trades[i]
		px, ok := prices[t.Ticker]
		if t.Status != Open || !ok {
			continue
		}
		switch {
		case px >= t.Target:
			t.Exit, t.Status = t.Target, TargetHit
		case px <= t.Stop:
			t.Exit, t.Status = t.Stop, StopHit
		default:
			continue
		}
		t.NetPnL = NetPnL(*t, t.Exit)
		hit = append(hit, *t)
	}
	if len(hit) == 0 {
		return nil, nil
	}
	return hit, j.save()
}

// Summarize totals the journal, marking open trades at prices (entry when unknown).
func (j *Journal) Summarize(prices map[string]float64) Summary {
	j.mu.Lock()
	defer j.mu.Unlock()
	var s Summary
	for _, t := range j.trades {
		if t.Status == Open {
			s.Open++
			px, ok := prices[t.Ticker]
			if !ok {
				px = t.Entry
			}
			s.NetPnL += NetPnL(t, px)
			continue
		}
		s.Closed++
		s.NetPnL += t.NetPnL
		if t.NetPnL > 0 {
			s.Wins++
		}
	}
	if s.Closed > 0 {
		s.WinRatePct = int(math.Round(float64(s.Wins) / float64(s.Closed) * 100))
	}
	s.NetPnL = math.Round(s.NetPnL*100) / 100
	return s
}

func (j *Journal) save() error {
	if j.trades == nil {
		j.trades = []Trade{}
	}
	return config.WriteJSON(j.Path, j.trades)
}
