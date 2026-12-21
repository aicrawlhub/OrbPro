package orb

import (
	"testing"

	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

func daily(n int, step float64, lastVol int64) []indicators.Bar {
	var out []indicators.Bar
	px := 100.0
	for i := 0; i < n; i++ {
		px += step
		out = append(out, indicators.Bar{O: px - step, H: px + 0.5, L: px - 1, C: px, V: 1000})
	}
	out[n-1].V = lastVol
	return out
}

func TestSwing(t *testing.T) {
	if Swing("X", daily(30, 1, 1), 1e5, 1000) != nil {
		t.Fatal("too short")
	}
	if Swing("X", daily(80, -1, 1), 1e5, 1000) != nil {
		t.Fatal("downtrend")
	}
	s := Swing("x", daily(80, 1, 3000), 1e5, 1000)
	if s == nil || s.Ticker != "X.NS" || s.RVOL != 3 || s.Stop >= s.Entry || s.Target <= s.Entry || s.Qty < 1 || s.DMA20 <= s.DMA50 {
		t.Fatalf("%+v", s)
	}
	zero := daily(80, 1, 0)
	for i := range zero {
		zero[i].V = 0
	}
	if z := Swing("z", zero, 1e5, 1000); z.RVOL != 1 {
		t.Fatal("zero volume rvol")
	}
	v := []*SwingSetup{{Ticker: "A", RVOL: 1, ChgPct: 1}, {Ticker: "B", RVOL: 2}, {Ticker: "C", RVOL: 1, ChgPct: 3}}
	SortSwing(v)
	if v[0].Ticker != "B" || v[1].Ticker != "C" {
		t.Fatal("sort")
	}
}

func TestNiftyRegime(t *testing.T) {
	cases := []struct {
		chg  float64
		want string
	}{{0.5, "BULLISH"}, {-0.5, "BEARISH"}, {0, "CHOPPY"}}
	for _, c := range cases {
		if r := NiftyRegime(market.Quote{Price: 100, ChgPct: c.chg}, nil); r.Regime != c.want {
			t.Errorf("no bars %v -> %s", c.chg, r.Regime)
		}
	}
	bars := []indicators.Bar{{Time: "09:15", H: 101, L: 99}, {Time: "09:20", H: 101, L: 99}, {Time: "09:25", H: 101, L: 99}}
	if NiftyRegime(market.Quote{Price: 102, ChgPct: 0.1}, bars).Regime != "BULLISH" ||
		NiftyRegime(market.Quote{Price: 98, ChgPct: -0.1}, bars).Regime != "BEARISH" ||
		NiftyRegime(market.Quote{Price: 100, ChgPct: 0.1}, bars).Regime != "CHOPPY" {
		t.Fatal("with bars")
	}
}
