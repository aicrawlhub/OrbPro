// Package market defines the market-data types and the Provider interface
// every data source implements. Keeping the source behind an interface lets
// tests and local demo mode run without the internet.
package market

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
)

// ErrNoData is returned when a source has nothing for a symbol.
var ErrNoData = errors.New("market: no data")

// Candle is a timestamped OHLCV bar as returned by a data source.
type Candle struct {
	T          time.Time
	O, H, L, C float64
	V          int64
}

// Quote is a live price snapshot.
type Quote struct {
	Price     float64 `json:"price"`
	PrevClose float64 `json:"prevClose"`
	ChgPct    float64 `json:"chg_pct"`
}

// SearchHit is one symbol-search result.
type SearchHit struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

// Fundamentals is the optional company snapshot.
type Fundamentals struct {
	MarketCap     float64 // INR
	ROE           *float64
	RevenueGrowth *float64
	DebtToEquity  *float64
	TrailingPE    *float64
	Sector        string
}

// ScreenerQuery selects the day's top NSE movers.
type ScreenerQuery struct {
	Size      int
	MinVolume int64
	MinPrice  float64
}

// Provider is a market-data source.
type Provider interface {
	// Intraday returns 5-minute candles covering the last `days` calendar days.
	Intraday(ctx context.Context, symbol string, days int) ([]Candle, error)
	// IntradayToday returns today's 5-minute candles (used for the Nifty regime).
	IntradayToday(ctx context.Context, symbol string) ([]Candle, error)
	// Daily returns daily candles for roughly the last year.
	Daily(ctx context.Context, symbol string) ([]Candle, error)
	// Quote returns the latest price and previous close.
	Quote(ctx context.Context, symbol string) (Quote, error)
	// TopMovers returns NSE symbols sorted by % change.
	TopMovers(ctx context.Context, q ScreenerQuery) ([]string, error)
	// Search finds NSE equities by name or symbol.
	Search(ctx context.Context, q string) ([]SearchHit, error)
	// Fundamentals returns the company snapshot.
	Fundamentals(ctx context.Context, symbol string) (Fundamentals, error)
}

// NormalizeSymbol upper-cases and adds the .NS suffix when no exchange suffix is present.
func NormalizeSymbol(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" || strings.HasPrefix(s, "^") {
		return s
	}
	if !strings.HasSuffix(s, ".NS") && !strings.HasSuffix(s, ".BO") {
		s += ".NS"
	}
	return s
}

// CleanSymbol strips the exchange suffix for display.
func CleanSymbol(s string) string {
	return strings.TrimSuffix(strings.TrimSuffix(s, ".NS"), ".BO")
}

// Session is one trading day of 5-minute bars.
type Session struct {
	Date string
	Bars []indicators.Bar
}

// GroupSessions groups candles into weekday sessions within NSE hours
// (09:15 to 15:30 IST), oldest first. Prices are rounded to paise.
func GroupSessions(candles []Candle) []Session {
	byDay := map[string][]indicators.Bar{}
	for _, c := range candles {
		if !clock.InSession(c.T) {
			continue
		}
		d := clock.DateKey(c.T)
		byDay[d] = append(byDay[d], indicators.Bar{
			Time: clock.HHMM(c.T),
			O:    indicators.Round(c.O, 2), H: indicators.Round(c.H, 2),
			L: indicators.Round(c.L, 2), C: indicators.Round(c.C, 2), V: c.V,
		})
	}
	dates := make([]string, 0, len(byDay))
	for d := range byDay {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	out := make([]Session, 0, len(dates))
	for _, d := range dates {
		bars := byDay[d]
		sort.SliceStable(bars, func(i, j int) bool { return bars[i].Time < bars[j].Time })
		out = append(out, Session{Date: d, Bars: bars})
	}
	return out
}

// DailyBars converts candles to bars keyed by date (no session filtering).
func DailyBars(candles []Candle) []indicators.Bar {
	out := make([]indicators.Bar, 0, len(candles))
	for _, c := range candles {
		out = append(out, indicators.Bar{Time: clock.DateKey(c.T), O: c.O, H: c.H, L: c.L, C: c.C, V: c.V})
	}
	return out
}
