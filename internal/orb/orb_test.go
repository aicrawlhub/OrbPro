package orb

import (
	"fmt"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// session builds n five-minute bars from 09:15, each closing at closes[i] (repeating the last).
func session(date string, base float64, n int, step float64, vol int64) market.Session {
	var bars []indicators.Bar
	px := base
	for i := 0; i < n; i++ {
		m := 9*60 + 15 + 5*i
		o := px
		px += step
		bars = append(bars, indicators.Bar{
			Time: fmt.Sprintf("%02d:%02d", m/60, m%60),
			O:    o, H: max(o, px) + 0.2, L: min(o, px) - 0.2, C: px, V: vol,
		})
	}
	return market.Session{Date: date, Bars: bars}
}

func history(days int, step float64) []market.Session {
	var out []market.Session
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, clock.IST)
	base := 100.0
	for i := 0; len(out) < days; i++ {
		d := start.AddDate(0, 0, i)
		if clock.IsWeekend(d) {
			continue
		}
		s := session(clock.DateKey(d), base, 75, step, 1000)
		base = s.Bars[len(s.Bars)-1].C
		out = append(out, s)
	}
	return out
}

func TestOpeningRange(t *testing.T) {
	if h, l, n := OpeningRange(nil); h != 0 || l != 0 || n != 0 {
		t.Fatal("empty")
	}
	s := session("d", 100, 6, 1, 1)
	if h, l, n := OpeningRange(s.Bars); n != 3 || h != 103.2 || l != 99.8 {
		t.Fatalf("orb %v %v %v", h, l, n)
	}
	other := []indicators.Bar{{Time: "10:00", H: 5, L: 1}, {Time: "10:05", H: 6, L: 2}, {Time: "10:10", H: 9, L: 0}, {Time: "10:15", H: 99, L: -9}}
	if h, l, n := OpeningRange(other); n != 3 || h != 9 || l != 0 {
		t.Fatal("fallback to first three")
	}
	if _, _, n := OpeningRange(other[:2]); n != 2 {
		t.Fatal("fewer than three")
	}
}

func TestRiskPerShare(t *testing.T) {
	if RiskPerShare(110, 110, 90) != 10 {
		t.Fatal("midpoint")
	}
	if RiskPerShare(100, 100, 99.9) != 0.5 {
		t.Fatal("0.5% floor")
	}
	if RiskPerShare(10, 10, 9.99) != 0.25 {
		t.Fatal("25 paise floor")
	}
}

func TestBacktest(t *testing.T) {
	up := session("a", 100, 40, 0.5, 1)
	dn := session("b", 100, 3, 0.5, 1)
	dn.Bars = append(dn.Bars, indicators.Bar{Time: "09:30", O: 101.5, H: 102.5, L: 101.4, C: 102}, indicators.Bar{Time: "09:35", H: 102, L: 90, C: 91})
	flat := session("c", 100, 20, -0.1, 1)
	short := session("d", 100, 3, 1, 1)
	w, l := Backtest([]market.Session{up, dn, flat, short})
	if w != 1 || l != 1 {
		t.Fatalf("wins %d losses %d", w, l)
	}
}

func TestAnalyze(t *testing.T) {
	p := DefaultParams()
	p.MCPaths = 200
	if Analyze("X", nil, time.Now(), p) != nil || Analyze("X", []market.Session{{Date: "x"}}, time.Now(), p) != nil {
		t.Fatal("empty sessions")
	}
	h := history(60, 0.05)
	// Today: Monday 2026-12-21, rising through the day.
	today := session("2026-12-21", h[len(h)-1].Bars[74].C+5, 30, 0.3, 3000)
	ss := append(h, today)
	now := time.Date(2026, 12, 21, 11, 45, 0, 0, clock.IST)
	s := Analyze("abc", ss, now, p)
	if s.Ticker != "ABC.NS" || s.Status != Triggered || s.TriggerTime != "09:30 AM" || s.SessionDate != "2026-12-21" {
		t.Fatalf("trigger %+v", s.Status)
	}
	if s.Stop >= s.Entry || s.Target <= s.Entry || s.Target3R <= s.Target || s.RVOL < 2.9 || s.GapType != "GAP UP" {
		t.Fatalf("levels %+v", s)
	}
	if !s.AboveVWAP || !s.EMABullish || !s.DailyUptrend || s.MTFHits < 3 || s.Shares5x < s.Shares1x || s.HistTrades == 0 {
		t.Fatalf("signals %+v", s)
	}
	// Before 09:30 the same session must not trigger.
	early := Analyze("abc", ss, time.Date(2026, 12, 21, 9, 25, 0, 0, clock.IST), p)
	if early.Status != Waiting || early.TriggerTime != NoTrigger || early.Entry != early.ORHigh {
		t.Fatal("triggered before ORB end")
	}
	// A stale session (viewed the next day) keeps its own date and does not trigger.
	old := Analyze("abc", ss, time.Date(2026, 12, 22, 11, 0, 0, 0, clock.IST), p)
	if old.SessionDate != "2026-12-21" || old.Status != Waiting {
		t.Fatal("stale session")
	}
	// Single short session: fallbacks for RVOL, MTF, ADX and change.
	one := Analyze("one", []market.Session{session("2026-12-21", 100, 4, 0.1, 0)}, now, p)
	if one.RVOL != 1 || one.ADX14 != 20 || one.HistWinPct != 50 || one.PrevChgPct != 0 {
		t.Fatalf("fallbacks %+v", one)
	}
	zero := Analyze("z", []market.Session{{Date: "2026-12-21", Bars: []indicators.Bar{{Time: "09:15"}}}}, now, p)
	if zero.VWAP != 0 || zero.ChgPct != 0 {
		t.Fatalf("zero prices %+v", zero)
	}
}

func TestLabels(t *testing.T) {
	if GapType(1) != "GAP UP" || GapType(-1) != "GAP DOWN" || GapType(0.2) != "FLAT" {
		t.Fatal("gap")
	}
	if MTFLabel(5) != "5/5 BULL" || MTFLabel(3) != "3/5 MIXED" || MTFLabel(1) != "1/5 WEAK" {
		t.Fatal("mtf")
	}
	if ampm("bad") != "bad" || ampm("13:05") != "01:05 PM" {
		t.Fatal("ampm")
	}
	if len(every(nil, 2, 3)) != 0 || len(every([]float64{1}, 2, 3)) != 1 {
		t.Fatal("every")
	}
}

func TestApplyTick(t *testing.T) {
	s := &Setup{ORHigh: 100, Status: Waiting, Bars: []indicators.Bar{{H: 99, L: 98, C: 99}}}
	early := time.Date(2026, 12, 21, 9, 20, 0, 0, clock.IST)
	if ApplyTick(s, market.Quote{Price: 101, ChgPct: 1}, early) || s.Status != Waiting {
		t.Fatal("triggered during ORB")
	}
	if s.Bars[0].H != 101 || s.LastPrice != 101 {
		t.Fatal("bar not updated")
	}
	late := time.Date(2026, 12, 21, 10, 0, 0, 0, clock.IST)
	if ApplyTick(s, market.Quote{Price: 97}, late) || s.Bars[0].L != 97 {
		t.Fatal("low tick")
	}
	if !ApplyTick(s, market.Quote{Price: 102}, late) || s.Status != Triggered || s.TriggerTime != "10:00 AM" {
		t.Fatal("no trigger")
	}
	if ApplyTick(s, market.Quote{Price: 103}, late) {
		t.Fatal("double trigger")
	}
	ResetDay(s)
	if s.Status != Waiting || s.TriggerTime != NoTrigger {
		t.Fatal("reset")
	}
	empty := &Setup{ORHigh: 1}
	ApplyTick(empty, market.Quote{Price: 0.5}, late)
}
