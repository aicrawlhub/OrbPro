package market

import (
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
)

func TestSymbols(t *testing.T) {
	cases := map[string]string{" tcs ": "TCS.NS", "^NSEI": "^NSEI", "": "", "INFY.BO": "INFY.BO", "x.ns": "X.NS"}
	for in, want := range cases {
		if got := NormalizeSymbol(in); got != want {
			t.Errorf("%q -> %q", in, got)
		}
	}
	if CleanSymbol("TCS.NS") != "TCS" || CleanSymbol("INFY.BO") != "INFY" {
		t.Fatal("clean")
	}
}

func TestGroupSessions(t *testing.T) {
	d := func(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, clock.IST) }
	cs := []Candle{
		{T: d(22, 9, 20), O: 1.004, H: 2, L: 1, C: 1.5, V: 5},
		{T: d(22, 9, 15), O: 1, H: 2, L: 1, C: 1, V: 1},
		{T: d(21, 9, 15), O: 1, H: 1, L: 1, C: 1, V: 1},
		{T: d(21, 8, 0), O: 1, H: 1, L: 1, C: 1, V: 1},  // pre-market
		{T: d(20, 10, 0), O: 1, H: 1, L: 1, C: 1, V: 1}, // Sunday
	}
	ss := GroupSessions(cs)
	if len(ss) != 2 || ss[0].Date != "2026-12-21" || len(ss[1].Bars) != 2 || ss[1].Bars[0].Time != "09:15" || ss[1].Bars[1].O != 1 {
		t.Fatalf("%+v", ss)
	}
	db := DailyBars(cs[:1])
	if len(db) != 1 || db[0].Time != "2026-12-22" || db[0].V != 5 {
		t.Fatalf("%+v", db)
	}
}
