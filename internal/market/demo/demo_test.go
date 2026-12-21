package demo

import (
	"context"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

func at(h, m int) *Provider {
	return &Provider{Clock: clock.Fixed{T: time.Date(2026, 12, 21, h, m, 0, 0, clock.IST)}}
}

func TestIntraday(t *testing.T) {
	ctx := context.Background()
	p := at(11, 0)
	cs, err := p.Intraday(ctx, "tcs", 60)
	if err != nil {
		t.Fatal(err)
	}
	ss := market.GroupSessions(cs)
	if len(ss) < 40 || ss[len(ss)-1].Date != "2026-12-21" || len(ss[len(ss)-1].Bars) != 22 || len(ss[0].Bars) != 75 {
		t.Fatalf("%d sessions, today %d bars", len(ss), len(ss[len(ss)-1].Bars))
	}
	again, _ := at(11, 0).Intraday(ctx, "TCS.NS", 60)
	if again[len(again)-1] != cs[len(cs)-1] {
		t.Fatal("not deterministic")
	}
	today, _ := p.IntradayToday(ctx, "TCS")
	if len(today) != 22 {
		t.Fatal(len(today))
	}
	if _, err := at(8, 0).Intraday(ctx, "TCS", 1); err != market.ErrNoData {
		t.Fatal("before open")
	}
	if New().Clock == nil {
		t.Fatal("new")
	}
	long := p.candles("X", 9999)
	if len(market.GroupSessions(long)) != historyDays {
		t.Fatal("history cap")
	}
}

func TestDailyQuoteAgree(t *testing.T) {
	ctx := context.Background()
	p := at(15, 30)
	d, _ := p.Daily(ctx, "INFY")
	q, err := p.Quote(ctx, "INFY")
	if err != nil || len(d) != 250 {
		t.Fatal(len(d), err)
	}
	last := d[len(d)-1]
	if diff := last.C - q.Price; diff > 0.01 || diff < -0.01 {
		t.Fatalf("daily close %v vs quote %v", last.C, q.Price)
	}
	if diff := q.PrevClose - d[len(d)-2].C; diff > 0.01 || diff < -0.01 {
		t.Fatalf("prev close %v vs %v", q.PrevClose, d[len(d)-2].C)
	}
	if _, err := (&Provider{Clock: clock.Fixed{T: time.Date(2026, 12, 21, 8, 0, 0, 0, clock.IST)}}).Quote(ctx, "X"); err != nil {
		t.Fatal("quote before open still has yesterday")
	}
}

func TestQuoteEmpty(t *testing.T) {
	// Two trading days with the current one before open gives yesterday's candles only.
	q, err := at(9, 0).Quote(context.Background(), "UNKNOWN")
	if err != nil || q.Price <= 0 {
		t.Fatal(q, err)
	}
}

func TestListing(t *testing.T) {
	ctx := context.Background()
	p := at(11, 0)
	m, _ := p.TopMovers(ctx, market.ScreenerQuery{})
	if len(m) != len(Symbols) || m[0] > m[1] {
		t.Fatal(m)
	}
	h, _ := p.Search(ctx, "ta")
	if len(h) == 0 || len(h) > 7 {
		t.Fatal(h)
	}
	if h, _ := p.Search(ctx, "tata power"); len(h) != 1 || h[0].Symbol != "TATAPOWER.NS" {
		t.Fatal(h)
	}
	if h, _ := p.Search(ctx, ""); len(h) != 0 {
		t.Fatal("blank")
	}
	f, _ := p.Fundamentals(ctx, "TCS.NS")
	g, _ := p.Fundamentals(ctx, "ZZZ.NS")
	if f.Sector != "Technology" || g.Sector != "NSE Equity" || f.MarketCap <= 0 {
		t.Fatal(f, g)
	}
	if base("ZZZ.NS") < 100 {
		t.Fatal("base")
	}
}
