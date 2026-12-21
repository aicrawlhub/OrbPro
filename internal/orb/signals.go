package orb

import (
	"fmt"
	"math"
	"sort"

	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// ApplyFundamentals fills the fundamentals strings and adds the fundamentals
// bonus to the score: +1.5 ROE above 12%, +1 revenue growth above 5%, +0.5 D/E under 120.
func ApplyFundamentals(s *Setup, f market.Fundamentals) {
	s.MCapStr = FormatMarketCap(f.MarketCap)
	if f.Sector != "" {
		s.Sector = f.Sector
	}
	var fs float64
	if f.ROE != nil {
		roe := indicators.Round(*f.ROE*100, 1)
		s.ROEStr = fmt.Sprintf("%.1f%%", roe)
		if roe > 12 {
			fs += 1.5
		}
	}
	if f.RevenueGrowth != nil {
		rg := indicators.Round(*f.RevenueGrowth*100, 1)
		s.RevGrowthStr = fmt.Sprintf("%+.1f%%", rg)
		if rg > 5 {
			fs += 1
		}
	}
	if f.DebtToEquity != nil && *f.DebtToEquity < 120 {
		fs += 0.5
	}
	if f.TrailingPE != nil && *f.TrailingPE > 0 {
		s.PEStr = fmt.Sprintf("%.1f", *f.TrailingPE)
	}
	s.Score = indicators.Round(s.Score+fs, 2)
}

// FormatMarketCap renders INR market cap in crore ("₹1,234 Cr" or "₹1.23L Cr").
func FormatMarketCap(v float64) string {
	if v <= 0 {
		return "N/A"
	}
	cr := v / 1e7
	if cr >= 100000 {
		return fmt.Sprintf("₹%.2fL Cr", cr/100000)
	}
	return "₹" + groupThousands(int64(math.Round(cr))) + " Cr"
}

// groupThousands formats n with commas every three digits, as the prototype did.
func groupThousands(n int64) string {
	s := fmt.Sprintf("%d", n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return out
}

// Filters are the screener rules from config.
type Filters struct {
	RequirePrevDayGreen bool    `json:"require_prev_day_green"`
	RequireAboveVWAP    bool    `json:"require_above_vwap"`
	RequireEMABullish   bool    `json:"require_ema_bullish"`
	RequireDailyUptrend bool    `json:"require_daily_uptrend"`
	RequireRVOL         bool    `json:"require_rvol"`
	MinRVOL             float64 `json:"min_rvol"`
	MaxRSI              float64 `json:"max_rsi"`
}

// Match reports whether a setup passes the filters (and is green today).
func (f Filters) Match(s *Setup) bool {
	return (!f.RequirePrevDayGreen || s.PrevChgPct > 0) &&
		(!f.RequireAboveVWAP || s.AboveVWAP) &&
		(!f.RequireEMABullish || s.EMABullish) &&
		(!f.RequireDailyUptrend || s.DailyUptrend) &&
		(!f.RequireRVOL || s.RVOL >= f.MinRVOL) &&
		s.RSI14 <= f.MaxRSI && s.ChgPct >= 0
}

// Rank keeps matches first by score, then tops up with the best non-matching
// setups until topN, as the prototype did.
func Rank(all []*Setup, f Filters, topN int) []*Setup {
	var matched, rest []*Setup
	for _, s := range all {
		if f.Match(s) {
			matched = append(matched, s)
		} else {
			rest = append(rest, s)
		}
	}
	byScore := func(v []*Setup) {
		sort.SliceStable(v, func(i, j int) bool { return v[i].Score > v[j].Score })
	}
	byScore(matched)
	byScore(rest)
	out := matched
	for _, s := range rest {
		if len(out) >= topN {
			break
		}
		out = append(out, s)
	}
	if len(out) > topN {
		out = out[:topN]
	}
	return out
}

// TopPick is the Top Conviction banner.
type TopPick struct {
	Ticker string  `json:"ticker"`
	Points float64 `json:"points"`
	Gates  int     `json:"gates"`
	Tier   string  `json:"tier"` // HIGH, MOMENTUM, CAUTION, NONE
	Label  string  `json:"label"`
}

// ConvictionPoints scores a setup on the 7 gates; ok=false for red setups.
func ConvictionPoints(s *Setup) (pts float64, gates int, ok bool) {
	if s == nil || s.ChgPct <= 0 {
		return 0, 0, false
	}
	if s.Status == Triggered {
		gates++
	}
	if s.AboveVWAP {
		gates++
	}
	if s.EMABullish {
		gates++
	}
	if s.DailyUptrend {
		gates++
	}
	if s.RVOL >= 1.15 {
		gates++
	}
	if s.HistWinPct >= 50 {
		gates++
	}
	if s.MC.TargetPct > s.MC.StopPct {
		gates++
	}
	mom := math.Min(s.ChgPct, 6)*3 + math.Max(s.PrevChgPct, 0)
	win := math.Max(0, s.HistWinPct-45) * 0.18
	mc := math.Max(0, s.MC.TargetPct-s.MC.StopPct) * 0.15
	rv := math.Max(0, s.RVOL-0.8) * 3.5
	pts = bonus(s.Status == Triggered, 20) + mom*2.2 + win + mc + rv + float64(gates)*1.5
	if s.LastPrice >= s.Entry {
		pts += 12
	} else {
		pts -= 8
	}
	return pts, gates, true
}

// Hysteresis is how far a challenger must lead before the banner switches.
const Hysteresis = 1.5

// PickTop chooses the #1 setup, keeping `current` unless it turned red or a
// challenger leads by more than Hysteresis points.
func PickTop(setups []*Setup, current string) TopPick {
	var best *Setup
	var bestPts float64
	var bestGates int
	var cur *Setup
	for _, s := range setups {
		if s.Ticker == current {
			cur = s
		}
		if p, g, ok := ConvictionPoints(s); ok && (best == nil || p > bestPts) {
			best, bestPts, bestGates = s, p, g
		}
	}
	if best != nil && cur != nil && best != cur {
		if p, g, ok := ConvictionPoints(cur); ok && bestPts < p+Hysteresis {
			best, bestPts, bestGates = cur, p, g
		}
	}
	if best == nil {
		return TopPick{Tier: "NONE", Label: "NO BULLISH SETUP"}
	}
	tp := TopPick{Ticker: best.Ticker, Points: indicators.Round(bestPts, 2), Gates: bestGates}
	switch {
	case bestGates >= 5:
		tp.Tier, tp.Label = "HIGH", "#1 HIGH CONVICTION · "+best.Status
	case bestGates == 4:
		tp.Tier, tp.Label = "MOMENTUM", "#1 MOMENTUM LEADER"
	default:
		tp.Tier, tp.Label = "CAUTION", "#1 TOP MOVER · CAUTION"
	}
	return tp
}

// MTFFilter names the Gap & MTF radar tabs.
type MTFFilter string

const (
	MTFAll  MTFFilter = "all"
	MTFBull MTFFilter = "bull"
	MTFGap  MTFFilter = "gap"
	MTFVol  MTFFilter = "vol"
	MTFADX  MTFFilter = "adx"
)

// MTFRadar sorts by confluence then absolute gap and applies a radar filter.
func MTFRadar(setups []*Setup, f MTFFilter) []*Setup {
	var out []*Setup
	for _, s := range setups {
		ok := true
		switch f {
		case MTFBull:
			ok = s.MTFHits >= 5
		case MTFGap:
			ok = s.GapPct >= 1.5
		case MTFVol:
			ok = s.RVOL >= 2
		case MTFADX:
			ok = s.AboveVWAP && s.RVOL >= 1.5 && s.ADX14 > 25
		}
		if ok {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].MTFHits != out[j].MTFHits {
			return out[i].MTFHits > out[j].MTFHits
		}
		return math.Abs(out[i].GapPct) > math.Abs(out[j].GapPct)
	})
	return out
}

// SectorStat is one heatmap pill.
type SectorStat struct {
	Sector    string  `json:"sector"`
	AvgChg    float64 `json:"avg_chg"`
	Triggered int     `json:"triggered"`
	Count     int     `json:"count"`
}

// SectorName shortens a sector for the heatmap ("NSE Equity" becomes "Broad Market").
func SectorName(s string) string {
	if s == "" || s == "NSE Equity" {
		return "Broad Market"
	}
	if len(s) > 16 {
		for i, c := range s {
			if c == ' ' {
				return s[:i]
			}
		}
	}
	return s
}

// SectorHeatmap aggregates average % change and triggered count per sector, best first.
func SectorHeatmap(setups []*Setup) []SectorStat {
	idx := map[string]*SectorStat{}
	var order []string
	for _, s := range setups {
		name := SectorName(s.Sector)
		st, ok := idx[name]
		if !ok {
			st = &SectorStat{Sector: name}
			idx[name] = st
			order = append(order, name)
		}
		st.AvgChg += s.ChgPct
		st.Count++
		if s.Status == Triggered {
			st.Triggered++
		}
	}
	out := make([]SectorStat, 0, len(order))
	for _, n := range order {
		st := *idx[n]
		st.AvgChg = indicators.Round(st.AvgChg/float64(st.Count), 2)
		out = append(out, st)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AvgChg > out[j].AvgChg })
	return out
}
