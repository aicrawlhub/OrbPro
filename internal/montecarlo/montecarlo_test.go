package montecarlo

import "testing"

func TestSimulate(t *testing.T) {
	if r := Simulate(Params{}); r.OpenPct != 100 {
		t.Fatal("no paths")
	}
	up := Simulate(Params{Entry: 100, Stop: 99, Target: 102, Returns: []float64{0.01}, Paths: 100, Steps: 10, Seed: 1})
	if up.TargetPct != 100 || !up.Edge() {
		t.Fatalf("up %+v", up)
	}
	dn := Simulate(Params{Entry: 100, Stop: 99, Target: 102, Returns: []float64{-0.02}, Paths: 100, Steps: 10, Seed: 1})
	if dn.StopPct != 100 || dn.Edge() {
		t.Fatalf("down %+v", dn)
	}
	open := Simulate(Params{Entry: 100, Stop: 50, Target: 150, Paths: 50, Steps: 3, Seed: 1})
	if open.OpenPct != 100 {
		t.Fatalf("open %+v", open)
	}
	a := Simulate(Params{Entry: 100, Stop: 99, Target: 102, Returns: []float64{0.004, -0.004, 0.001}, Paths: 500, Steps: 50, Seed: 19})
	b := Simulate(Params{Entry: 100, Stop: 99, Target: 102, Returns: []float64{0.004, -0.004, 0.001}, Paths: 500, Steps: 50, Seed: 19})
	if a != b {
		t.Fatal("seeded runs differ")
	}
	if s := a.TargetPct + a.StopPct + a.OpenPct; s < 99.8 || s > 100.2 {
		t.Fatalf("pcts sum %v", s)
	}
}

func TestSimulateRisk(t *testing.T) {
	r := SimulateRisk(RiskParams{WinRate: 0.5, RewardRisk: 2})
	if r.ExpectancyR != 0.5 || r.MedianFinal != 0 {
		t.Fatalf("no paths %+v", r)
	}
	win := SimulateRisk(RiskParams{WinRate: 1, RewardRisk: 2, RiskPerTrade: 100, Capital: 10000, Trades: 10, Paths: 100, RuinFraction: 0.5, Seed: 1})
	if win.MedianFinal != 12000 || win.ProbProfitPct != 100 || win.RiskOfRuinPct != 0 || win.MedianMaxDDPct != 0 {
		t.Fatalf("all wins %+v", win)
	}
	lose := SimulateRisk(RiskParams{WinRate: 0, RewardRisk: 2, RiskPerTrade: 1000, Capital: 10000, Trades: 10, Paths: 100, RuinFraction: 0.5, Seed: 1})
	if lose.RiskOfRuinPct != 100 || lose.ProbProfitPct != 0 || lose.MedianMaxDDPct != 100 || lose.P5Final != 0 {
		t.Fatalf("all losses %+v", lose)
	}
}
