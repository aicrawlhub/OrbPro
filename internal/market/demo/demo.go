// Package demo is an offline market.Provider with deterministic synthetic NSE data.
//
// It lets anyone run and test StockPro locally at any hour, with no internet
// and no data-feed account: `make demo` (or STOCKPRO_DATA=demo). Prices follow
// a seeded random walk per symbol; today's session is generated up to the
// clock's current time, so breakouts trigger live while you watch.
package demo

import (
	"context"
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// Symbols the demo knows, with sectors and starting prices.
var Symbols = map[string]struct {
	Name, Sector string
	Base         float64
}{
	"RELIANCE.NS": {"Reliance Industries", "Energy", 1280}, "TCS.NS": {"Tata Consultancy Services", "Technology", 3900},
	"HDFCBANK.NS": {"HDFC Bank", "Financial Services", 1720}, "INFY.NS": {"Infosys", "Technology", 1850},
	"SBIN.NS": {"State Bank of India", "Financial Services", 820}, "TATAMOTORS.NS": {"Tata Motors", "Consumer Cyclical", 760},
	"BEL.NS": {"Bharat Electronics", "Industrials", 310}, "HAL.NS": {"Hindustan Aeronautics", "Industrials", 4400},
	"TRENT.NS": {"Trent", "Consumer Cyclical", 6900}, "SUNPHARMA.NS": {"Sun Pharmaceutical", "Healthcare", 1790},
	"ITC.NS": {"ITC", "Consumer Defensive", 470}, "LT.NS": {"Larsen & Toubro", "Industrials", 3600},
	"SUZLON.NS": {"Suzlon Energy", "Industrials", 62}, "IRCTC.NS": {"IRCTC", "Industrials", 800},
	"DIXON.NS": {"Dixon Technologies", "Technology", 16500}, "TATAPOWER.NS": {"Tata Power", "Utilities", 410},
}

// historyDays is how many trading days of synthetic history exist.
const historyDays = 260

// Provider generates data relative to Clock.
type Provider struct{ Clock clock.Clock }

// New returns a demo provider using the wall clock.
func New() *Provider { return &Provider{Clock: clock.System{}} }

func seed(sym string, day string) int64 {
	h := fnv.New64a()
	h.Write([]byte(sym + "|" + day))
	return int64(h.Sum64() >> 1)
}

func base(sym string) float64 {
	if s, ok := Symbols[sym]; ok {
		return s.Base
	}
	h := fnv.New32a()
	h.Write([]byte(sym))
	return 100 + float64(h.Sum32()%2000)
}

// tradingDays lists weekdays ending at (and including, if a weekday) the clock's date.
func (p *Provider) tradingDays(n int) []time.Time {
	now := p.Clock.Now()
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, clock.IST)
	var out []time.Time
	for len(out) < n {
		if !clock.IsWeekend(d) {
			out = append(out, d)
		}
		d = d.AddDate(0, 0, -1)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// dayOpen chains a daily drift so closes trend realistically.
func (p *Provider) dayOpens(sym string, days []time.Time) []float64 {
	px := base(sym)
	r := rand.New(rand.NewSource(seed(sym, "trend")))
	drift := (r.Float64() - 0.4) * 0.004
	out := make([]float64, len(days))
	for i := range days {
		out[i] = px
		px *= 1 + drift + (r.Float64()-0.5)*0.03
	}
	return out
}

// sessionBars builds one day's 5-minute candles, up to `until` for today.
func sessionBars(sym string, day time.Time, open float64, until time.Time) []market.Candle {
	r := rand.New(rand.NewSource(seed(sym, clock.DateKey(day))))
	bias := (r.Float64() - 0.5) * 0.0012
	var out []market.Candle
	px := open
	start := day.Add(9*time.Hour + 15*time.Minute)
	for i := 0; i < 75; i++ {
		t := start.Add(time.Duration(i) * 5 * time.Minute)
		if !until.IsZero() && t.After(until) {
			break
		}
		o := px
		c := o * (1 + bias + r.NormFloat64()*0.0025)
		h := math.Max(o, c) * (1 + r.Float64()*0.0015)
		l := math.Min(o, c) * (1 - r.Float64()*0.0015)
		v := int64(20000 + r.Intn(80000))
		if i < 3 {
			v *= 3
		}
		out = append(out, market.Candle{T: t, O: o, H: h, L: l, C: c, V: v})
		px = c
	}
	return out
}

func (p *Provider) candles(sym string, nDays int) []market.Candle {
	sym = market.NormalizeSymbol(sym)
	// Opens are chained over a fixed history so every window agrees on prices.
	all := p.tradingDays(historyDays)
	allOpens := p.dayOpens(sym, all)
	if nDays > historyDays {
		nDays = historyDays
	}
	days, opens := all[len(all)-nDays:], allOpens[len(all)-nDays:]
	now := p.Clock.Now()
	var out []market.Candle
	for i, d := range days {
		var until time.Time
		if clock.DateKey(d) == clock.DateKey(now) {
			until = now
		}
		out = append(out, sessionBars(sym, d, opens[i], until)...)
	}
	return out
}

// Intraday returns synthetic 5-minute candles.
func (p *Provider) Intraday(_ context.Context, sym string, days int) ([]market.Candle, error) {
	c := p.candles(sym, days*5/7+1)
	if len(c) == 0 {
		return nil, market.ErrNoData
	}
	return c, nil
}

// IntradayToday returns today's candles so far.
func (p *Provider) IntradayToday(ctx context.Context, sym string) ([]market.Candle, error) {
	all, _ := p.Intraday(ctx, sym, 1)
	today := clock.DateKey(p.Clock.Now())
	var out []market.Candle
	for _, c := range all {
		if clock.DateKey(c.T) == today {
			out = append(out, c)
		}
	}
	return out, nil
}

// Daily aggregates a year of synthetic sessions into daily candles.
func (p *Provider) Daily(_ context.Context, sym string) ([]market.Candle, error) {
	var out []market.Candle
	for _, s := range market.GroupSessions(p.candles(sym, 250)) {
		b := s.Bars
		d, _ := time.ParseInLocation("2006-01-02", s.Date, clock.IST)
		c := market.Candle{T: d, O: b[0].O, H: b[0].H, L: b[0].L, C: b[len(b)-1].C}
		for _, x := range b {
			c.H, c.L, c.V = math.Max(c.H, x.H), math.Min(c.L, x.L), c.V+x.V
		}
		out = append(out, c)
	}
	return out, nil
}

// Quote returns the latest synthetic price.
func (p *Provider) Quote(ctx context.Context, sym string) (market.Quote, error) {
	c := p.candles(sym, 2)
	if len(c) == 0 {
		return market.Quote{}, market.ErrNoData
	}
	last := c[len(c)-1]
	prev := c[0].O
	today := clock.DateKey(last.T)
	for _, x := range c {
		if clock.DateKey(x.T) != today {
			prev = x.C
		}
	}
	return market.Quote{Price: math.Round(last.C*100) / 100, PrevClose: prev, ChgPct: math.Round((last.C-prev)/prev*10000) / 100}, nil
}

// TopMovers returns all demo symbols.
func (p *Provider) TopMovers(context.Context, market.ScreenerQuery) ([]string, error) {
	out := make([]string, 0, len(Symbols))
	for s := range Symbols {
		out = append(out, s)
	}
	sort.Strings(out)
	return out, nil
}

// Search matches demo symbols by symbol or name.
func (p *Provider) Search(_ context.Context, q string) ([]market.SearchHit, error) {
	q = strings.ToUpper(strings.TrimSpace(q))
	var out []market.SearchHit
	for s, info := range Symbols {
		if q != "" && (strings.Contains(s, q) || strings.Contains(strings.ToUpper(info.Name), q)) {
			out = append(out, market.SearchHit{Symbol: s, Name: info.Name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	if len(out) > 7 {
		out = out[:7]
	}
	return out, nil
}

// Fundamentals returns fixed demo fundamentals.
func (p *Provider) Fundamentals(_ context.Context, sym string) (market.Fundamentals, error) {
	roe, rg, de, pe := 0.16, 0.09, 45.0, 28.5
	sector := "NSE Equity"
	if s, ok := Symbols[sym]; ok {
		sector = s.Sector
	}
	return market.Fundamentals{MarketCap: base(sym) * 5e9, ROE: &roe, RevenueGrowth: &rg, DebtToEquity: &de, TrailingPE: &pe, Sector: sector}, nil
}
