// Package montecarlo simulates whether a breakout reaches its target or its stop first.
package montecarlo

import (
	"math"
	"math/rand"
	"sort"
)

// Params configures a target-versus-stop simulation.
type Params struct {
	Entry, Stop, Target float64
	Returns             []float64 // historical per-bar returns to bootstrap from
	Paths               int       // number of simulated paths (prototype used 2,000; StockPro uses 5,000)
	Steps               int       // bars simulated per path
	Seed                int64     // fixed seed keeps results stable between refreshes
}

// Result holds the share of paths ending at each outcome, in percent (one decimal).
type Result struct {
	TargetPct float64 `json:"tm_target_pct"`
	StopPct   float64 `json:"tm_stop_pct"`
	OpenPct   float64 `json:"tm_open_pct"`
}

// Edge reports a positive edge: more paths reach the target than the stop.
func (r Result) Edge() bool { return r.TargetPct > r.StopPct }

// Simulate bootstraps random walks from Returns and counts which level each path hits first.
func Simulate(p Params) Result {
	if p.Paths <= 0 {
		return Result{OpenPct: 100}
	}
	rets := p.Returns
	if len(rets) == 0 {
		rets = []float64{0.001, -0.001}
	}
	rng := rand.New(rand.NewSource(p.Seed))
	var tgt, stp, open int
	for i := 0; i < p.Paths; i++ {
		px := p.Entry
		hit := 0
		for s := 0; s < p.Steps; s++ {
			px *= 1 + rets[rng.Intn(len(rets))]
			if px >= p.Target {
				hit = 1
				break
			}
			if px <= p.Stop {
				hit = -1
				break
			}
		}
		switch hit {
		case 1:
			tgt++
		case -1:
			stp++
		default:
			open++
		}
	}
	pct := func(n int) float64 { return math.Round(float64(n)/float64(p.Paths)*1000) / 10 }
	return Result{TargetPct: pct(tgt), StopPct: pct(stp), OpenPct: pct(open)}
}

// RiskParams configures a strategy-level equity simulation.
type RiskParams struct {
	WinRate      float64 // 0..1
	RewardRisk   float64 // average win in R (2 for a 2R target)
	RiskPerTrade float64 // INR risked per trade
	Capital      float64 // starting capital INR
	Trades       int     // trades per simulated path
	Paths        int
	RuinFraction float64 // drawdown fraction counted as ruin, e.g. 0.5
	Seed         int64
}

// RiskResult summarises the strategy simulation.
type RiskResult struct {
	ExpectancyR    float64 `json:"expectancy_r"`      // average R per trade
	MedianFinal    float64 `json:"median_final"`      // median ending capital
	P5Final        float64 `json:"p5_final"`          // 5th percentile ending capital
	MedianMaxDDPct float64 `json:"median_max_dd_pct"` // median worst drawdown, percent
	RiskOfRuinPct  float64 `json:"risk_of_ruin_pct"`  // share of paths breaching RuinFraction
	ProbProfitPct  float64 `json:"prob_profit_pct"`   // share of paths ending above start
}

// SimulateRisk runs win/loss sequences and reports expectancy, drawdown and risk of ruin.
func SimulateRisk(p RiskParams) RiskResult {
	res := RiskResult{ExpectancyR: math.Round((p.WinRate*p.RewardRisk-(1-p.WinRate))*100) / 100}
	if p.Paths <= 0 || p.Trades <= 0 || p.Capital <= 0 {
		return res
	}
	rng := rand.New(rand.NewSource(p.Seed))
	finals := make([]float64, p.Paths)
	dds := make([]float64, p.Paths)
	ruined, profit := 0, 0
	for i := 0; i < p.Paths; i++ {
		eq, peak, maxDD := p.Capital, p.Capital, 0.0
		broke := false
		for t := 0; t < p.Trades; t++ {
			if rng.Float64() < p.WinRate {
				eq += p.RiskPerTrade * p.RewardRisk
			} else {
				eq -= p.RiskPerTrade
			}
			if eq > peak {
				peak = eq
			}
			if dd := (peak - eq) / peak; dd > maxDD {
				maxDD = dd
			}
			if p.RuinFraction > 0 && eq <= p.Capital*(1-p.RuinFraction) {
				broke = true
			}
		}
		if broke {
			ruined++
		}
		if eq > p.Capital {
			profit++
		}
		finals[i], dds[i] = eq, maxDD
	}
	sort.Float64s(finals)
	sort.Float64s(dds)
	res.MedianFinal = math.Round(finals[p.Paths/2])
	res.P5Final = math.Round(finals[p.Paths*5/100])
	res.MedianMaxDDPct = math.Round(dds[p.Paths/2]*1000) / 10
	res.RiskOfRuinPct = math.Round(float64(ruined)/float64(p.Paths)*1000) / 10
	res.ProbProfitPct = math.Round(float64(profit)/float64(p.Paths)*1000) / 10
	return res
}
