// Package indicators holds the technical indicators used by the scanners.
// Formulas match the stock-pro-desk prototype so signals stay comparable.
package indicators

import "math"

// Bar is one OHLCV candle.
type Bar struct {
	Time string  `json:"time"` // HH:MM IST for intraday bars, YYYY-MM-DD for daily
	O    float64 `json:"o"`
	H    float64 `json:"h"`
	L    float64 `json:"l"`
	C    float64 `json:"c"`
	V    int64   `json:"v"`
}

// EMA is the exponential moving average seeded with the first value.
// It returns 0 for an empty series.
func EMA(vals []float64, period int) float64 {
	if len(vals) == 0 {
		return 0
	}
	k := 2.0 / float64(period+1)
	v := vals[0]
	for _, x := range vals[1:] {
		v = x*k + v*(1-k)
	}
	return v
}

// SMA averages the last n values (or all of them when fewer exist). Empty gives 0.
func SMA(vals []float64, n int) float64 {
	vals = Last(vals, n)
	if len(vals) == 0 {
		return 0
	}
	s := 0.0
	for _, v := range vals {
		s += v
	}
	return s / float64(len(vals))
}

// Last returns the last n elements (all when fewer).
func Last[T any](vals []T, n int) []T {
	if n < 0 {
		n = 0
	}
	if len(vals) <= n {
		return vals
	}
	return vals[len(vals)-n:]
}

// RSI is Wilder's relative strength index, rounded to one decimal.
// With too little data it returns the neutral 50.
func RSI(vals []float64, period int) float64 {
	if len(vals) <= period {
		return 50
	}
	var gains, losses []float64
	for i := 1; i < len(vals); i++ {
		d := vals[i] - vals[i-1]
		gains = append(gains, math.Max(d, 0))
		losses = append(losses, math.Max(-d, 0))
	}
	avgG, avgL := mean(gains[:period]), mean(losses[:period])
	for i := period; i < len(gains); i++ {
		avgG = (avgG*float64(period-1) + gains[i]) / float64(period)
		avgL = (avgL*float64(period-1) + losses[i]) / float64(period)
	}
	if avgL == 0 {
		return 100
	}
	return Round(100-100/(1+avgG/avgL), 1)
}

// VWAP is the volume-weighted typical price; bars with zero volume weigh 1.
func VWAP(bars []Bar) float64 {
	var pv, vol float64
	for _, b := range bars {
		v := float64(b.V)
		if v == 0 {
			v = 1
		}
		pv += (b.H + b.L + b.C) / 3 * v
		vol += v
	}
	if vol == 0 {
		return 0
	}
	return pv / vol
}

// VWAPSeries returns the running VWAP after each bar (for the chart line).
func VWAPSeries(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	var pv, vol float64
	for i, b := range bars {
		v := float64(b.V)
		if v == 0 {
			v = 1
		}
		pv += (b.H + b.L + b.C) / 3 * v
		vol += v
		out[i] = pv / vol
	}
	return out
}

// TrueRange of bar b given the previous close.
func TrueRange(b Bar, prevClose float64) float64 {
	return math.Max(b.H-b.L, math.Max(math.Abs(b.H-prevClose), math.Abs(b.L-prevClose)))
}

// ATR is the simple average true range over the last period bars.
// It needs period+1 bars and returns 0 otherwise.
func ATR(bars []Bar, period int) float64 {
	if len(bars) < period+1 {
		return 0
	}
	s := 0.0
	for i := len(bars) - period; i < len(bars); i++ {
		s += TrueRange(bars[i], bars[i-1].C)
	}
	return s / float64(period)
}

// ADXResult is Wilder's ADX with directional movement totals.
type ADXResult struct {
	ADX      float64
	PlusDM   float64 // smoothed +DM at the end
	MinusDM  float64 // smoothed -DM at the end
	Computed bool
}

// Bullish reports ADX above 25 with +DM leading.
func (a ADXResult) Bullish() bool { return a.Computed && a.ADX > 25 && a.PlusDM > a.MinusDM }

// ADX computes Wilder's ADX(period). It needs at least period+2 bars;
// otherwise it returns the prototype's neutral 20.
func ADX(bars []Bar, period int) ADXResult {
	res := ADXResult{ADX: 20}
	if len(bars) < period+2 {
		return res
	}
	var trs, pdms, mdms []float64
	for i := 1; i < len(bars); i++ {
		up, dn := bars[i].H-bars[i-1].H, bars[i-1].L-bars[i].L
		trs = append(trs, TrueRange(bars[i], bars[i-1].C))
		pd, md := 0.0, 0.0
		if up > dn && up > 0 {
			pd = up
		}
		if dn > up && dn > 0 {
			md = dn
		}
		pdms = append(pdms, pd)
		mdms = append(mdms, md)
	}
	p := float64(period)
	atr, pdm, mdm := sum(trs[:period]), sum(pdms[:period]), sum(mdms[:period])
	var dxs []float64
	for i := period; i < len(trs); i++ {
		atr = atr - atr/p + trs[i]
		pdm = pdm - pdm/p + pdms[i]
		mdm = mdm - mdm/p + mdms[i]
		var pdi, mdi float64
		if atr != 0 {
			pdi, mdi = 100*pdm/atr, 100*mdm/atr
		}
		dx := 0.0
		if pdi+mdi != 0 {
			dx = 100 * math.Abs(pdi-mdi) / (pdi + mdi)
		}
		dxs = append(dxs, dx)
	}
	first := dxs
	if len(first) > period {
		first = first[:period]
	}
	adx := mean(first)
	for i := len(first); i < len(dxs); i++ {
		adx = (adx*(p-1) + dxs[i]) / p
	}
	return ADXResult{ADX: Round(adx, 1), PlusDM: pdm, MinusDM: mdm, Computed: true}
}

// Round rounds half away from zero to the given decimals.
func Round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

func sum(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	return sum(v) / float64(len(v))
}
