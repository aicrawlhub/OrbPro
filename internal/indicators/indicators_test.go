package indicators

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestAverages(t *testing.T) {
	if EMA(nil, 9) != 0 || SMA(nil, 3) != 0 {
		t.Fatal("empty")
	}
	if !near(EMA([]float64{10, 20}, 1), 20) {
		t.Fatal("ema k=1")
	}
	if !near(EMA([]float64{10, 20}, 3), 15) {
		t.Fatal("ema k=0.5")
	}
	if SMA([]float64{1, 2, 3, 4}, 2) != 3.5 || SMA([]float64{1, 2}, 10) != 1.5 {
		t.Fatal("sma")
	}
	if len(Last([]int{1, 2, 3}, -1)) != 0 || len(Last([]int{1, 2, 3}, 5)) != 3 || Last([]int{1, 2, 3}, 1)[0] != 3 {
		t.Fatal("last")
	}
}

func TestRSI(t *testing.T) {
	if RSI([]float64{1, 2}, 14) != 50 {
		t.Fatal("short series must be neutral")
	}
	up := []float64{}
	for i := 0; i < 20; i++ {
		up = append(up, float64(i))
	}
	if RSI(up, 14) != 100 {
		t.Fatal("all gains")
	}
	mix := []float64{10, 11, 10, 11, 10, 11, 10, 11, 10, 11, 10, 11, 10, 11, 10, 11, 12}
	if r := RSI(mix, 14); r <= 50 || r >= 100 {
		t.Fatalf("mixed rsi %v", r)
	}
}

func TestVWAP(t *testing.T) {
	if VWAP(nil) != 0 {
		t.Fatal("empty")
	}
	bars := []Bar{{H: 12, L: 9, C: 9, V: 0}, {H: 21, L: 18, C: 21, V: 3}}
	// typical prices 10 (weight 1) and 20 (weight 3)
	if !near(VWAP(bars), 17.5) {
		t.Fatalf("vwap %v", VWAP(bars))
	}
	s := VWAPSeries(bars)
	if !near(s[0], 10) || !near(s[1], 17.5) {
		t.Fatalf("series %v", s)
	}
}

func TestATR(t *testing.T) {
	bars := []Bar{{C: 10}, {H: 12, L: 9, C: 11}, {H: 11, L: 8, C: 9}}
	if TrueRange(bars[1], 10) != 3 || TrueRange(Bar{H: 15, L: 14}, 10) != 5 {
		t.Fatal("tr")
	}
	if ATR(bars, 5) != 0 || !near(ATR(bars, 2), 3) {
		t.Fatal("atr")
	}
}

func TestADX(t *testing.T) {
	if r := ADX(make([]Bar, 5), 14); r.ADX != 20 || r.Computed || r.Bullish() {
		t.Fatal("short adx")
	}
	var up []Bar
	for i := 0; i < 60; i++ {
		f := float64(i)
		up = append(up, Bar{H: 101 + f, L: 99 + f, C: 100.5 + f})
	}
	r := ADX(up, 14)
	if !r.Computed || !r.Bullish() || r.ADX < 25 {
		t.Fatalf("trend adx %+v", r)
	}
	var dn []Bar
	for i := 0; i < 60; i++ {
		f := float64(i)
		dn = append(dn, Bar{H: 201 - f, L: 199 - f, C: 199.5 - f})
	}
	if ADX(dn, 14).Bullish() {
		t.Fatal("downtrend bullish")
	}
	flat := make([]Bar, 20)
	if r := ADX(flat, 14); r.ADX != 0 {
		t.Fatalf("flat adx %v", r.ADX)
	}
}

func TestRound(t *testing.T) {
	if Round(1.005, 1) != 1 || Round(2.25, 1) != 2.3 || mean(nil) != 0 {
		t.Fatal("round")
	}
}
