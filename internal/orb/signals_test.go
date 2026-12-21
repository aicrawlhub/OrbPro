package orb

import (
	"testing"

	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/montecarlo"
)

func f(v float64) *float64 { return &v }

func TestApplyFundamentals(t *testing.T) {
	s := &Setup{Sector: "NSE Equity", Score: 1}
	ApplyFundamentals(s, market.Fundamentals{MarketCap: 2.5e12, ROE: f(0.2), RevenueGrowth: f(0.1), DebtToEquity: f(50), TrailingPE: f(22.25), Sector: "Technology"})
	if s.Score != 4 || s.ROEStr != "20.0%" || s.RevGrowthStr != "+10.0%" || s.PEStr != "22.2" || s.Sector != "Technology" || s.MCapStr != "₹2.50L Cr" {
		t.Fatalf("%+v", s)
	}
	s2 := &Setup{Sector: "X"}
	ApplyFundamentals(s2, market.Fundamentals{ROE: f(0.05), RevenueGrowth: f(-0.02), DebtToEquity: f(300), TrailingPE: f(-1)})
	if s2.Score != 0 || s2.Sector != "X" || s2.MCapStr != "N/A" || s2.PEStr != "" {
		t.Fatalf("%+v", s2)
	}
}

func TestFormatMarketCap(t *testing.T) {
	if FormatMarketCap(0) != "N/A" || FormatMarketCap(1.2345e10) != "₹1,235 Cr" || FormatMarketCap(5e8) != "₹50 Cr" {
		t.Fatal(FormatMarketCap(1.2345e10))
	}
	if groupThousands(1234567) != "1,234,567" {
		t.Fatal("group")
	}
}

func TestFiltersAndRank(t *testing.T) {
	f := Filters{RequirePrevDayGreen: true, RequireAboveVWAP: true, RequireEMABullish: true, RequireDailyUptrend: true, RequireRVOL: true, MinRVOL: 1.2, MaxRSI: 75}
	good := &Setup{Ticker: "G", PrevChgPct: 1, AboveVWAP: true, EMABullish: true, DailyUptrend: true, RVOL: 1.5, RSI14: 60, ChgPct: 1, Score: 1}
	bad := &Setup{Ticker: "B", Score: 9, RSI14: 80}
	bad2 := &Setup{Ticker: "C", Score: 5}
	if !f.Match(good) || f.Match(bad) {
		t.Fatal("match")
	}
	r := Rank([]*Setup{bad2, bad, good}, f, 2)
	if len(r) != 2 || r[0] != good || r[1] != bad {
		t.Fatalf("rank %v", r)
	}
	many := Rank([]*Setup{good, good, good}, f, 2)
	if len(many) != 2 {
		t.Fatal("cut to topN")
	}
}

func TestPickTop(t *testing.T) {
	if tp := PickTop(nil, ""); tp.Tier != "NONE" {
		t.Fatal("none")
	}
	if _, _, ok := ConvictionPoints(nil); ok {
		t.Fatal("nil")
	}
	hi := &Setup{Ticker: "HI", ChgPct: 2, Status: Triggered, AboveVWAP: true, EMABullish: true, DailyUptrend: true, RVOL: 2, HistWinPct: 60, MC: montecarlo.Result{TargetPct: 60, StopPct: 30}, LastPrice: 10, Entry: 9}
	mo := &Setup{Ticker: "MO", ChgPct: 2, AboveVWAP: true, EMABullish: true, DailyUptrend: true, RVOL: 2, LastPrice: 8, Entry: 9}
	ca := &Setup{Ticker: "CA", ChgPct: 1, LastPrice: 8, Entry: 9}
	red := &Setup{Ticker: "RED", ChgPct: -1}
	if tp := PickTop([]*Setup{red, mo, hi}, ""); tp.Ticker != "HI" || tp.Tier != "HIGH" || tp.Gates != 7 {
		t.Fatalf("%+v", tp)
	}
	if tp := PickTop([]*Setup{mo}, ""); tp.Tier != "MOMENTUM" {
		t.Fatalf("%+v", tp)
	}
	if tp := PickTop([]*Setup{ca}, ""); tp.Tier != "CAUTION" {
		t.Fatalf("%+v", tp)
	}
	// Hysteresis: a challenger within 1.5 points does not replace the current pick.
	a := &Setup{Ticker: "A", ChgPct: 1, LastPrice: 1, Entry: 1}
	b := &Setup{Ticker: "B", ChgPct: 1.1, LastPrice: 1, Entry: 1}
	if PickTop([]*Setup{a, b}, "A").Ticker != "A" {
		t.Fatal("hysteresis kept")
	}
	c := &Setup{Ticker: "C", ChgPct: 3, LastPrice: 1, Entry: 1}
	if PickTop([]*Setup{a, c}, "A").Ticker != "C" {
		t.Fatal("clear leader")
	}
	if PickTop([]*Setup{red, c}, "RED").Ticker != "C" {
		t.Fatal("red current replaced")
	}
}

func TestMTFRadar(t *testing.T) {
	a := &Setup{Ticker: "A", MTFHits: 5, GapPct: 0.5}
	b := &Setup{Ticker: "B", MTFHits: 3, GapPct: 2, RVOL: 2.5, AboveVWAP: true, ADX14: 30}
	c := &Setup{Ticker: "C", MTFHits: 3, GapPct: -3}
	all := []*Setup{b, a, c}
	if r := MTFRadar(all, MTFAll); len(r) != 3 || r[0] != a || r[1] != c {
		t.Fatal("sort")
	}
	if len(MTFRadar(all, MTFBull)) != 1 || len(MTFRadar(all, MTFGap)) != 1 || len(MTFRadar(all, MTFVol)) != 1 || len(MTFRadar(all, MTFADX)) != 1 {
		t.Fatal("filters")
	}
}

func TestSectors(t *testing.T) {
	if SectorName("") != "Broad Market" || SectorName("Financial Services Ltd") != "Financial" || SectorName("Energy") != "Energy" || SectorName("Abcdefghijklmnopqrs") != "Abcdefghijklmnopqrs" {
		t.Fatal("names")
	}
	h := SectorHeatmap([]*Setup{{Sector: "IT", ChgPct: 1, Status: Triggered}, {Sector: "IT", ChgPct: 3}, {Sector: "Energy", ChgPct: -1}})
	if len(h) != 2 || h[0].Sector != "IT" || h[0].AvgChg != 2 || h[0].Triggered != 1 || h[0].Count != 2 {
		t.Fatalf("%+v", h)
	}
}
