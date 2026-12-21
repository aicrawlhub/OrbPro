package scanner

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/demo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

type mclock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *mclock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *mclock) Set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

// flaky wraps the demo provider and fails chosen calls.
type flaky struct {
	*demo.Provider
	failMovers, failQuote, failFund, failDaily, failToday bool
	failSym                                               string
}

var errDown = errors.New("down")

func (f *flaky) TopMovers(ctx context.Context, q market.ScreenerQuery) ([]string, error) {
	if f.failMovers {
		return nil, errDown
	}
	return f.Provider.TopMovers(ctx, q)
}
func (f *flaky) Intraday(ctx context.Context, s string, d int) ([]market.Candle, error) {
	if s == f.failSym {
		return nil, errDown
	}
	return f.Provider.Intraday(ctx, s, d)
}
func (f *flaky) Quote(ctx context.Context, s string) (market.Quote, error) {
	if f.failQuote || s == f.failSym {
		return market.Quote{}, errDown
	}
	return f.Provider.Quote(ctx, s)
}
func (f *flaky) Fundamentals(ctx context.Context, s string) (market.Fundamentals, error) {
	if f.failFund {
		return market.Fundamentals{}, errDown
	}
	return f.Provider.Fundamentals(ctx, s)
}
func (f *flaky) Daily(ctx context.Context, s string) ([]market.Candle, error) {
	if f.failDaily {
		return nil, errDown
	}
	return f.Provider.Daily(ctx, s)
}
func (f *flaky) IntradayToday(ctx context.Context, s string) ([]market.Candle, error) {
	if f.failToday {
		return nil, errDown
	}
	return f.Provider.IntradayToday(ctx, s)
}

func setup(h, m int) (*Scanner, *mclock, *flaky, Config) {
	c := &mclock{t: time.Date(2026, 12, 21, h, m, 0, 0, clock.IST)}
	p := &flaky{Provider: &demo.Provider{Clock: c}}
	cfg := Config{Capital: 1e5, MaxRisk: 1000, TopN: 10, PoolSize: 30, Filters: orb.Filters{MaxRSI: 100},
		Universe: []string{"ITC", "EXTRA1"}, UserScripts: []string{"TCS", "ZZZTEST"}, MCPaths: 100}
	return New(p, c), c, p, cfg
}

func TestUniverse(t *testing.T) {
	s, _, p, cfg := setup(11, 0)
	u := s.Universe(context.Background(), cfg)
	if len(u) != len(demo.Symbols)+1 || u[len(u)-1] != "EXTRA1.NS" {
		t.Fatal(u)
	}
	cfg.PoolSize = 3
	if len(s.Universe(context.Background(), cfg)) != 3 {
		t.Fatal("pool limit")
	}
	cfg.PoolSize = 0
	p.failMovers = true
	if u := s.Universe(context.Background(), cfg); len(u) != 2 {
		t.Fatal("fallback universe", u)
	}
}

func TestScanTickAndState(t *testing.T) {
	s, c, p, cfg := setup(9, 40)
	ctx := context.Background()
	var last, total int
	res := s.Scan(ctx, cfg, func(d, n int) { last, total = d, n })
	if last != total || total == 0 || len(res) < 10 {
		t.Fatal(last, total, len(res))
	}
	if s.LastScan().IsZero() {
		t.Fatal("last scan")
	}
	tcs, ok := s.Get("tcs")
	if !ok || !tcs.UserAdded {
		t.Fatal("user script missing")
	}
	z, ok := s.Get("ZZZTEST")
	if !ok || !z.UserAdded {
		t.Fatal("extra user script missing")
	}
	if _, ok := s.Get("NOPE"); ok {
		t.Fatal("unknown")
	}
	// Copies must not alias internal state.
	res[0].Bars[0].C = -1
	if again := s.Setups(); again[0].Bars[0].C == -1 {
		t.Fatal("aliased bars")
	}
	if tp := s.TopPick(); tp.Tier == "" {
		t.Fatal("top pick")
	}
	if len(s.Prices()) != len(s.Setups()) {
		t.Fatal("prices")
	}
	// Ticks later in the day: some symbol should trigger, and none twice.
	seen := map[string]bool{}
	for m := 45; m < 60*6; m += 15 {
		c.Set(time.Date(2026, 12, 21, 9, 0, 0, 0, clock.IST).Add(time.Duration(m) * time.Minute))
		for _, b := range s.Tick(ctx) {
			if seen[b.Ticker] {
				t.Fatal("double breakout", b.Ticker)
			}
			seen[b.Ticker] = true
		}
	}
	// New day resets triggers.
	c.Set(time.Date(2026, 12, 22, 9, 20, 0, 0, clock.IST))
	s.Tick(ctx)
	for _, x := range s.Setups() {
		if x.Status == orb.Triggered {
			t.Fatal("trigger survived a new day")
		}
	}
	p.failQuote = true
	if len(s.Tick(ctx)) != 0 {
		t.Fatal("no quotes, no breakouts")
	}
	p.failQuote = false

	if a := s.Add(ctx, "SUZLON", cfg); a == nil || !a.UserAdded {
		t.Fatal("add")
	}
	n := len(s.Setups())
	s.Add(ctx, "SUZLON", cfg)
	if len(s.Setups()) != n {
		t.Fatal("add twice duplicated")
	}
	s.Remove("SUZLON")
	s.Remove("NOT-THERE")
	if _, ok := s.Get("SUZLON"); ok || len(s.Setups()) != n-1 {
		t.Fatal("remove")
	}
	p.failSym = "BAD.NS"
	if s.Add(ctx, "BAD", cfg) != nil {
		t.Fatal("failed analysis added")
	}
	p.failFund = true
	if s.Add(ctx, "LT", cfg) == nil {
		t.Fatal("add without fundamentals")
	}
}

func TestScanEdge(t *testing.T) {
	s, _, p, cfg := setup(11, 0)
	p.failFund = true
	p.failSym = "ZZZTEST.NS"
	s.Scan(context.Background(), cfg, nil)
	if _, ok := s.Get("ZZZTEST"); ok {
		t.Fatal("failed user script added")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := parallel(ctx, make([]string, 40), func(context.Context, string) int { return 1 })
	if len(out) != 40 {
		t.Fatal("parallel length")
	}
}

func TestRegimeAndSwing(t *testing.T) {
	s, _, p, cfg := setup(11, 0)
	ctx := context.Background()
	r, err := s.Regime(ctx)
	if err != nil || r.Regime == "" || r.ORHigh == r.Price && r.ORLow == r.Price {
		t.Fatal(r, err)
	}
	p.failToday = true
	if r, _ := s.Regime(ctx); r.ORHigh != r.Price {
		t.Fatal("fallback regime")
	}
	p.failQuote = true
	if _, err := s.Regime(ctx); err == nil {
		t.Fatal("quote error")
	}
	p.failQuote = false
	cfg.TopN = 40
	s.Scan(ctx, cfg, nil)
	s.mu.Lock()
	for i := 0; i < 30; i++ {
		s.order = append(s.order, s.order[0])
	}
	s.mu.Unlock()
	sw := s.Swing(ctx, cfg)
	for i := 1; i < len(sw); i++ {
		if sw[i].RVOL > sw[i-1].RVOL {
			t.Fatal("swing order")
		}
	}
	p.failDaily = true
	if len(s.Swing(ctx, cfg)) != 0 {
		t.Fatal("daily failure")
	}
}
