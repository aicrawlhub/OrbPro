package journal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newJ(t *testing.T) (*Journal, string) {
	p := filepath.Join(t.TempDir(), "journal.json")
	fixed := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	return Load(p, func() time.Time { return fixed }), p
}

func TestLifecycle(t *testing.T) {
	j, p := newJ(t)
	a, err := j.Log(Trade{Ticker: "A.NS", Qty: 0, Entry: 100, Stop: 98, Target: 104, Mode: "5x MIS"})
	if err != nil || a.Qty != 1 || a.Status != Open || a.Time != "10:00 AM" {
		t.Fatal(a, err)
	}
	b, _ := j.Log(Trade{Ticker: "B.NS", Qty: 10, Entry: 100, Stop: 98, Target: 104})
	c, _ := j.Log(Trade{Ticker: "C.NS", Qty: 10, Entry: 100, Stop: 98, Target: 104})
	if b.ID != a.ID+1 || c.ID != a.ID+2 || j.List()[0].ID != c.ID {
		t.Fatal("ids / order")
	}
	hit, err := j.Evaluate(map[string]float64{"A.NS": 105, "B.NS": 97, "C.NS": 101, "X": 1})
	if err != nil || len(hit) != 2 {
		t.Fatal(hit, err)
	}
	if none, _ := j.Evaluate(map[string]float64{"C.NS": 101}); none != nil {
		t.Fatal("nothing should close")
	}
	if err := j.Close(c.ID, 103); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(c.ID, 1); err != nil {
		t.Fatal("closing twice is a no-op")
	}
	if j.Close(999, 1) != ErrNotFound || j.Delete(999) != ErrNotFound {
		t.Fatal("not found")
	}
	s := j.Summarize(nil)
	if s.Open != 0 || s.Closed != 3 || s.Wins != 2 || s.WinRatePct != 67 {
		t.Fatalf("%+v", s)
	}
	reload := Load(p, time.Now)
	if len(reload.List()) != 3 {
		t.Fatal("not persisted")
	}
	if err := j.Delete(a.ID); err != nil || len(j.List()) != 2 {
		t.Fatal("delete")
	}
	d, _ := j.Log(Trade{Ticker: "D.NS", Qty: 2, Entry: 50, Stop: 49, Target: 52})
	closedOnly := 0.0
	for _, tr := range j.List() {
		if tr.Status != Open {
			closedOnly += tr.NetPnL
		}
	}
	open := j.Summarize(map[string]float64{})
	if open.Open != 1 || open.NetPnL >= closedOnly {
		t.Fatalf("open marked at entry pays fees: %+v", open)
	}
	if err := j.ClearClosed(); err != nil || len(j.List()) != 1 || j.List()[0].ID != d.ID {
		t.Fatal("clear closed")
	}
	j.Delete(d.ID)
	if err := j.ClearClosed(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "[]" {
		t.Fatalf("empty journal saved as %q", b)
	}
	if s := j.Summarize(nil); s.WinRatePct != 0 {
		t.Fatal("empty summary")
	}
}

func TestNetPnL(t *testing.T) {
	v := NetPnL(Trade{Entry: 100, Qty: 10}, 110)
	if v <= 0 || v >= 100 {
		t.Fatal(v)
	}
}
