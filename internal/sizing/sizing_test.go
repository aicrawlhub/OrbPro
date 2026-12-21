package sizing

import (
	"strings"
	"testing"

	"github.com/Artificial-Unintellegence/OrbPro/internal/fees"
)

func TestShares(t *testing.T) {
	if Shares(1e5, 1000, 0, 1, 5) != 0 || Shares(1e5, 1000, 100, 0, 5) != 0 {
		t.Fatal("guards")
	}
	if Shares(100000, 1000, 100, 2, 5) != 500 {
		t.Fatal("risk bound")
	}
	if Shares(10000, 1000, 100, 1, 1) != 100 {
		t.Fatal("capital bound")
	}
}

func TestCalculate(t *testing.T) {
	p := Calculate(fees.Zerodha, fees.MIS, 100, 98, 104, 0)
	if p.Qty != 1 {
		t.Fatal("qty floor")
	}
	p = Calculate(fees.Zerodha, fees.MIS, 100, 98, 104, 50)
	if p.Exposure != 5000 || p.Margin != 1000 || p.GrossProfit != 200 || p.MaxLoss != 100 || p.NetProfit >= 200 {
		t.Fatalf("plan %+v", p)
	}
	if c := Calculate(fees.Zerodha, fees.CNC, 100, 98, 104, 50); c.Margin != 5000 {
		t.Fatal("cnc margin")
	}
}

func TestScaleOut(t *testing.T) {
	s := PlanScaleOut(fees.Zerodha, fees.MIS, 100, 98, 11)
	if s.FirstQty != 6 || s.SecondQty != 5 || s.FirstPrice != 103 || s.SecondPrice != 106 || s.FirstGain != 18 || s.SecondGain != 30 {
		t.Fatalf("scale out %+v", s)
	}
	if s.Gross != 48 || s.Net >= s.Gross || s.Charges <= 0 {
		t.Fatalf("totals %+v", s)
	}
	one := PlanScaleOut(fees.Zerodha, fees.MIS, 100, 100, 1)
	if one.SecondQty != 0 || one.FirstPrice != 100.08 {
		t.Fatalf("single share, min risk %+v", one)
	}
}

func TestOrderTicket(t *testing.T) {
	got := OrderTicket("TCS.NS", 10, fees.MIS, 1, 2, 3)
	if got != "TCS | BUY 10 (5x MIS) | Entry ₹1.00 | SL ₹2.00 | Target ₹3.00" {
		t.Fatal(got)
	}
	if !strings.Contains(OrderTicket("TCS", 1, fees.CNC, 1, 1, 1), "1x CNC") {
		t.Fatal("cnc")
	}
}

func TestTrail(t *testing.T) {
	cases := []struct {
		trig  bool
		price float64
		stage string
		stop  float64
	}{
		{false, 120, "INITIAL", 98},
		{true, 99, "INITIAL", 98},
		{true, 101, "ACTIVE", 98},
		{true, 102, "BREAKEVEN", 100},
		{true, 103, "LOCK_1R", 102},
	}
	for _, c := range cases {
		s := Trail(c.trig, c.price, 100, 98)
		if s.Stage != c.stage || s.StopNow != c.stop || s.Label == "" {
			t.Errorf("%+v -> %+v", c, s)
		}
	}
}

func TestProximity(t *testing.T) {
	if p := BreakoutProximity(true, 1, 2); p.State != "ACTIVE" || p.Label != "BREAKOUT ACTIVE" {
		t.Fatal("active")
	}
	if BreakoutProximity(false, 1, 0).State != "FAR" {
		t.Fatal("no level")
	}
	if BreakoutProximity(false, 100, 100).State != "AT" {
		t.Fatal("at")
	}
	if p := BreakoutProximity(false, 99.7, 100); p.State != "NEAR" || p.Label != "0.30% to Trigger" {
		t.Fatalf("near %+v", p)
	}
	if BreakoutProximity(false, 95, 100).State != "FAR" {
		t.Fatal("far")
	}
}
