package fees

import (
	"math"
	"testing"
)

func TestLeverage(t *testing.T) {
	if MIS.Leverage() != 5 || CNC.Leverage() != 1 {
		t.Fatal("leverage")
	}
	if len(Brokers) != 7 || Brokers[0].ID != Zerodha {
		t.Fatal("brokers")
	}
}

func TestRoundTrip(t *testing.T) {
	// Zerodha MIS, 100 shares 1000 -> 1020.
	b := RoundTrip(Zerodha, MIS, 1000, 1020, 100)
	if b.Brokerage != 40 {
		t.Fatalf("brokerage capped at 20 per leg, got %v", b.Brokerage)
	}
	if math.Abs(b.STT-102000*0.00025) > 1e-9 || math.Abs(b.Stamp-100000*0.00003) > 1e-9 {
		t.Fatalf("stt/stamp %+v", b)
	}
	sum := b.Brokerage + b.STT + b.Exchange + b.SEBI + b.Stamp + b.GST
	if math.Abs(sum-b.Total) > 1e-9 || math.Abs(b.GST-(b.Brokerage+b.Exchange+b.SEBI)*0.18) > 1e-9 {
		t.Fatal("total/gst")
	}
	small := RoundTrip(Upstox, MIS, 100, 100, 1)
	if math.Abs(small.Brokerage-0.06) > 1e-9 {
		t.Fatalf("percentage brokerage %v", small.Brokerage)
	}
	if g := RoundTrip(Groww, MIS, 100, 100, 1).Brokerage; math.Abs(g-0.2) > 1e-9 {
		t.Fatalf("groww %v", g)
	}
	if RoundTrip(Angel, MIS, 100, 100, 1).Brokerage != 40 || RoundTrip(Angel, CNC, 100, 100, 1).Brokerage != 0 {
		t.Fatal("angel")
	}
	if i := RoundTrip(ICICI, CNC, 100, 100, 10).Brokerage; math.Abs(i-2000*0.000275) > 1e-9 {
		t.Fatalf("icici %v", i)
	}
	if RoundTrip(Kotak, MIS, 100, 100, 1).Brokerage != 0 {
		t.Fatal("kotak")
	}
	cnc := RoundTrip(Dhan, CNC, 100, 110, 10)
	if math.Abs(cnc.STT-2100*0.001) > 1e-9 || math.Abs(cnc.Stamp-1000*0.00015) > 1e-9 {
		t.Fatalf("cnc %+v", cnc)
	}
}

func TestQuickEstimate(t *testing.T) {
	if v := QuickEstimate(100, 100, 10); math.Abs(v-(0.6+2000*0.00028)) > 1e-9 {
		t.Fatalf("small %v", v)
	}
	if v := QuickEstimate(1000, 1000, 1000); math.Abs(v-(40+2e6*0.00028)) > 1e-9 {
		t.Fatalf("capped %v", v)
	}
}
