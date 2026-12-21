// Package scanner runs the market-wide scan and keeps live setup state.
package scanner

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

// Config is the scan configuration taken from settings.
type Config struct {
	Capital, MaxRisk float64
	TopN, PoolSize   int
	MinVolume        int64
	MinPrice         float64
	Filters          orb.Filters
	Universe         []string
	UserScripts      []string
	MCPaths          int
}

// MaxPool caps the analysed universe, as the prototype did (55).
const MaxPool = 55

// Workers bounds parallel requests; modest so low-end laptops stay responsive.
const Workers = 16

// Breakout is a live trigger event.
type Breakout struct {
	Ticker string  `json:"ticker"`
	Price  float64 `json:"price"`
	ORHigh float64 `json:"or_high"`
	Target float64 `json:"target"`
	Time   string  `json:"time"`
}

// Scanner holds the current setups. All methods are safe for concurrent use.
type Scanner struct {
	Data  market.Provider
	Clock clock.Clock

	mu       sync.RWMutex
	setups   map[string]*orb.Setup
	order    []string
	day      string
	topPick  string
	lastScan time.Time
}

// New returns a scanner over a data provider.
func New(p market.Provider, c clock.Clock) *Scanner {
	return &Scanner{Data: p, Clock: c, setups: map[string]*orb.Setup{}}
}

func (s *Scanner) params(c Config) orb.Params {
	p := orb.DefaultParams()
	p.Capital, p.MaxRisk = c.Capital, c.MaxRisk
	if c.MCPaths > 0 {
		p.MCPaths = c.MCPaths
	}
	return p
}

// Universe merges the screener's top movers with the configured list.
func (s *Scanner) Universe(ctx context.Context, c Config) []string {
	var out []string
	seen := map[string]bool{}
	add := func(sym string) {
		sym = market.NormalizeSymbol(sym)
		if sym != "" && !seen[sym] {
			seen[sym] = true
			out = append(out, sym)
		}
	}
	if movers, err := s.Data.TopMovers(ctx, market.ScreenerQuery{Size: c.PoolSize, MinVolume: c.MinVolume, MinPrice: c.MinPrice}); err == nil {
		for _, m := range movers {
			add(m)
		}
	}
	for _, u := range c.Universe {
		add(u)
	}
	limit := c.PoolSize
	if limit <= 0 || limit > MaxPool {
		limit = MaxPool
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// AnalyzeSymbol fetches 60 days of bars and analyses one symbol.
func (s *Scanner) AnalyzeSymbol(ctx context.Context, sym string, c Config) *orb.Setup {
	sym = market.NormalizeSymbol(sym)
	candles, err := s.Data.Intraday(ctx, sym, 60)
	if err != nil {
		return nil
	}
	return orb.Analyze(sym, market.GroupSessions(candles), s.Clock.Now(), s.params(c))
}

func parallel[T any](ctx context.Context, items []string, fn func(context.Context, string) T) []T {
	out := make([]T, len(items))
	sem := make(chan struct{}, Workers)
	var wg sync.WaitGroup
	for i, it := range items {
		wg.Add(1)
		go func(i int, it string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			out[i] = fn(ctx, it)
		}(i, it)
	}
	wg.Wait()
	return out
}

// Scan runs the full market scan and replaces the current state. progress, if
// set, receives the number of symbols analysed so far and the total.
func (s *Scanner) Scan(ctx context.Context, c Config, progress func(done, total int)) []*orb.Setup {
	uni := s.Universe(ctx, c)
	var mu sync.Mutex
	done := 0
	raw := parallel(ctx, uni, func(ctx context.Context, sym string) *orb.Setup {
		r := s.AnalyzeSymbol(ctx, sym, c)
		if progress != nil {
			mu.Lock()
			done++
			progress(done, len(uni))
			mu.Unlock()
		}
		return r
	})
	var all []*orb.Setup
	for _, r := range raw {
		if r != nil {
			all = append(all, r)
		}
	}
	final := orb.Rank(all, c.Filters, c.TopN)
	have := map[string]*orb.Setup{}
	for _, f := range final {
		have[f.Ticker] = f
	}
	var extra []string
	for _, u := range c.UserScripts {
		u = market.NormalizeSymbol(u)
		if f, ok := have[u]; ok {
			f.UserAdded = true
		} else {
			extra = append(extra, u)
		}
	}
	for _, r := range parallel(ctx, extra, func(ctx context.Context, sym string) *orb.Setup { return s.AnalyzeSymbol(ctx, sym, c) }) {
		if r != nil {
			r.UserAdded = true
			final = append(final, r)
		}
	}
	parallel(ctx, tickers(final), func(ctx context.Context, sym string) struct{} {
		fctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		if f, err := s.Data.Fundamentals(fctx, sym); err == nil {
			for _, x := range final {
				if x.Ticker == sym {
					orb.ApplyFundamentals(x, f)
				}
			}
		}
		return struct{}{}
	})
	sort.SliceStable(final, func(i, j int) bool { return final[i].Score > final[j].Score })

	s.mu.Lock()
	s.setups = map[string]*orb.Setup{}
	s.order = nil
	for _, f := range final {
		s.setups[f.Ticker] = f
		s.order = append(s.order, f.Ticker)
	}
	s.day = clock.DateKey(s.Clock.Now())
	s.lastScan = s.Clock.Now()
	s.mu.Unlock()
	return s.Setups()
}

func tickers(v []*orb.Setup) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = x.Ticker
	}
	return out
}

// Setups returns deep-enough copies of the current setups in scan order.
func (s *Scanner) Setups() []*orb.Setup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*orb.Setup, 0, len(s.order))
	for _, t := range s.order {
		if x, ok := s.setups[t]; ok {
			c := *x
			c.Bars = append(c.Bars[:0:0], x.Bars...)
			out = append(out, &c)
		}
	}
	return out
}

// Get returns a copy of one setup.
func (s *Scanner) Get(sym string) (*orb.Setup, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	x, ok := s.setups[market.NormalizeSymbol(sym)]
	if !ok {
		return nil, false
	}
	c := *x
	c.Bars = append(c.Bars[:0:0], x.Bars...)
	return &c, true
}

// LastScan is when the last full scan finished.
func (s *Scanner) LastScan() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastScan
}

// Add analyses a user symbol with fundamentals and adds it to the state.
func (s *Scanner) Add(ctx context.Context, sym string, c Config) *orb.Setup {
	r := s.AnalyzeSymbol(ctx, sym, c)
	if r == nil {
		return nil
	}
	if f, err := s.Data.Fundamentals(ctx, r.Ticker); err == nil {
		orb.ApplyFundamentals(r, f)
	}
	r.UserAdded = true
	s.mu.Lock()
	if _, ok := s.setups[r.Ticker]; !ok {
		s.order = append(s.order, r.Ticker)
	}
	s.setups[r.Ticker] = r
	s.mu.Unlock()
	c2 := *r
	return &c2
}

// Remove drops a symbol from the state.
func (s *Scanner) Remove(sym string) {
	sym = market.NormalizeSymbol(sym)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.setups, sym)
	for i, t := range s.order {
		if t == sym {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
}

// Tick fetches live quotes, updates prices and returns new breakouts.
// On a new IST day it resets trigger state first.
func (s *Scanner) Tick(ctx context.Context) []Breakout {
	now := s.Clock.Now()
	s.mu.RLock()
	syms := append([]string(nil), s.order...)
	s.mu.RUnlock()
	quotes := parallel(ctx, syms, func(ctx context.Context, sym string) *market.Quote {
		q, err := s.Data.Quote(ctx, sym)
		if err != nil {
			return nil
		}
		return &q
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if today := clock.DateKey(now); today != s.day {
		s.day = today
		for _, x := range s.setups {
			orb.ResetDay(x)
		}
	}
	var out []Breakout
	for i, sym := range syms {
		x, ok := s.setups[sym]
		if !ok || quotes[i] == nil {
			continue
		}
		if orb.ApplyTick(x, *quotes[i], now) {
			out = append(out, Breakout{Ticker: sym, Price: x.LastPrice, ORHigh: x.ORHigh, Target: x.Target, Time: x.TriggerTime})
		}
	}
	return out
}

// Prices returns the latest price per symbol.
func (s *Scanner) Prices() map[string]float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]float64, len(s.setups))
	for k, v := range s.setups {
		out[k] = v.LastPrice
	}
	return out
}

// TopPick returns the Top Conviction banner with hysteresis across calls.
func (s *Scanner) TopPick() orb.TopPick {
	setups := s.Setups()
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := orb.PickTop(setups, s.topPick)
	s.topPick = tp.Ticker
	return tp
}

// Regime fetches the Nifty 50 regime.
func (s *Scanner) Regime(ctx context.Context) (*orb.Regime, error) {
	q, err := s.Data.Quote(ctx, "^NSEI")
	if err != nil {
		return nil, err
	}
	var bars []market.Session
	if c, err := s.Data.IntradayToday(ctx, "^NSEI"); err == nil {
		bars = market.GroupSessions(c)
	}
	today := clock.DateKey(s.Clock.Now())
	var tb = []market.Session{}
	for _, b := range bars {
		if b.Date == today {
			tb = append(tb, b)
		}
	}
	var r orb.Regime
	if len(tb) > 0 {
		r = orb.NiftyRegime(q, tb[0].Bars)
	} else {
		r = orb.NiftyRegime(q, nil)
	}
	return &r, nil
}

// Swing scans up to 35 current symbols on daily charts.
func (s *Scanner) Swing(ctx context.Context, c Config) []*orb.SwingSetup {
	s.mu.RLock()
	syms := append([]string(nil), s.order...)
	s.mu.RUnlock()
	if len(syms) > 35 {
		syms = syms[:35]
	}
	res := parallel(ctx, syms, func(ctx context.Context, sym string) *orb.SwingSetup {
		d, err := s.Data.Daily(ctx, sym)
		if err != nil {
			return nil
		}
		return orb.Swing(sym, market.DailyBars(d), c.Capital, c.MaxRisk)
	})
	var out []*orb.SwingSetup
	for _, r := range res {
		if r != nil {
			out = append(out, r)
		}
	}
	orb.SortSwing(out)
	return out
}
