package orb

import (
	"math"
	"sort"

	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// SwingSetup is a multi-day 1x CNC breakout candidate.
type SwingSetup struct {
	Ticker string  `json:"ticker"`
	Price  float64 `json:"price"`
	ChgPct float64 `json:"chg_pct"`
	DMA20  float64 `json:"dma20"`
	DMA50  float64 `json:"dma50"`
	RVOL   float64 `json:"rvol"`
	Entry  float64 `json:"entry"`
	Stop   float64 `json:"stop"`
	Target float64 `json:"target"`
	Qty    int     `json:"qty"`
}

// Swing evaluates one year of daily bars: price > 20-DMA > 50-DMA and within
// 1.5% of the 20-day high. Stop = max(10-day low, entry - 1.5 x ATR(14)); target 2R.
func Swing(ticker string, d []indicators.Bar, capital, maxRisk float64) *SwingSetup {
	if len(d) < 55 {
		return nil
	}
	c := make([]float64, len(d))
	for i, b := range d {
		c[i] = b.C
	}
	px := c[len(c)-1]
	d20, d50 := indicators.SMA(c, 20), indicators.SMA(c, 50)
	prior20 := d[len(d)-21 : len(d)-1]
	hi20 := prior20[0].H
	for _, b := range prior20 {
		hi20 = math.Max(hi20, b.H)
	}
	lo10 := math.Inf(1)
	for _, b := range d[len(d)-10:] {
		lo10 = math.Min(lo10, b.L)
	}
	if !(px > d20 && d20 > d50 && px >= hi20*0.985) {
		return nil
	}
	atr := indicators.ATR(d, 14)
	var avgV float64
	for _, b := range prior20 {
		avgV += float64(b.V)
	}
	avgV /= 20
	en := indicators.Round(math.Max(px, hi20), 2)
	st := indicators.Round(math.Max(lo10, en-1.5*atr), 2)
	rps := math.Max(0.5, en-st)
	rv := 1.0
	if avgV > 0 {
		rv = indicators.Round(float64(d[len(d)-1].V)/avgV, 2)
	}
	qty := int(math.Max(1, math.Min(math.Floor(maxRisk/rps), math.Floor(capital/en))))
	return &SwingSetup{
		Ticker: market.NormalizeSymbol(ticker), Price: indicators.Round(px, 2),
		ChgPct: indicators.Round((px-c[len(c)-2])/c[len(c)-2]*100, 2),
		DMA20:  indicators.Round(d20, 2), DMA50: indicators.Round(d50, 2), RVOL: rv,
		Entry: en, Stop: st, Target: indicators.Round(en+2*rps, 2), Qty: qty,
	}
}

// SortSwing orders by relative volume then % change, strongest first.
func SortSwing(v []*SwingSetup) {
	sort.SliceStable(v, func(i, j int) bool {
		if v[i].RVOL != v[j].RVOL {
			return v[i].RVOL > v[j].RVOL
		}
		return v[i].ChgPct > v[j].ChgPct
	})
}

// Regime is the Nifty 50 market regime pill.
type Regime struct {
	Price  float64 `json:"price"`
	ChgPct float64 `json:"chg_pct"`
	ORHigh float64 `json:"or_high"`
	ORLow  float64 `json:"or_low"`
	Regime string  `json:"regime"` // BULLISH, CHOPPY, BEARISH
}

// NiftyRegime: BULLISH above the index's opening range on a green day,
// BEARISH below it on a red day, otherwise CHOPPY. Without bars it falls back to
// ±0.15% day change.
func NiftyRegime(q market.Quote, today []indicators.Bar) Regime {
	r := Regime{Price: q.Price, ChgPct: q.ChgPct, ORHigh: q.Price, ORLow: q.Price}
	if len(today) == 0 {
		switch {
		case q.ChgPct > 0.15:
			r.Regime = "BULLISH"
		case q.ChgPct < -0.15:
			r.Regime = "BEARISH"
		default:
			r.Regime = "CHOPPY"
		}
		return r
	}
	r.ORHigh, r.ORLow, _ = OpeningRange(today)
	switch {
	case q.Price > r.ORHigh && q.ChgPct >= 0:
		r.Regime = "BULLISH"
	case q.Price < r.ORLow && q.ChgPct < 0:
		r.Regime = "BEARISH"
	default:
		r.Regime = "CHOPPY"
	}
	return r
}
