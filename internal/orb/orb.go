// Package orb is the 15-minute Opening Range Breakout engine.
//
// It is a Go port of analyze() in the stock-pro-desk prototype. Rules:
//   - Opening range = the 09:15, 09:20 and 09:25 five-minute bars (first 3 bars if missing).
//   - Trigger = first bar after the range that closes above OR High, only once 09:30 IST has passed.
//   - Entry = trigger close (or OR High before a trigger).
//   - Risk/share = max(entry - OR midpoint, 0.5% of entry, ₹0.25). Stop = entry - 1R, target = entry + 2R.
package orb

import (
	"math"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/indicators"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/montecarlo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/sizing"
	"time"
)

// Status values.
const (
	Triggered = "TRIGGERED"
	Waiting   = "WAITING"
	NoTrigger = "00:00 AM"
)

// Params configures an analysis.
type Params struct {
	Capital float64
	MaxRisk float64
	MCPaths int   // Monte Carlo paths
	MCSeed  int64 // fixed seed so the verdict does not flicker between scans
}

// DefaultParams mirror the prototype's defaults with the README's 5,000 paths.
func DefaultParams() Params {
	return Params{Capital: 100000, MaxRisk: 1000, MCPaths: 5000, MCSeed: 19}
}

// Setup is one analysed symbol. JSON names follow the prototype for continuity.
type Setup struct {
	Ticker       string            `json:"ticker"`
	SessionDate  string            `json:"session_date"`
	Status       string            `json:"status"`
	TriggerTime  string            `json:"trigger_time"`
	LastPrice    float64           `json:"last_price"`
	ChgPct       float64           `json:"chg_pct"`
	PrevChgPct   float64           `json:"prev_chg_pct"`
	ORHigh       float64           `json:"or_high"`
	ORLow        float64           `json:"or_low"`
	Entry        float64           `json:"entry"`
	Stop         float64           `json:"stop"`
	Target       float64           `json:"target"`
	Target3R     float64           `json:"target_3r"`
	RiskPerShare float64           `json:"risk_per_share"`
	MC           montecarlo.Result `json:"mc"`
	Shares1x     int               `json:"shares_1x"`
	Shares5x     int               `json:"shares_5x"`
	Bars         []indicators.Bar  `json:"bars"`
	VWAP         float64           `json:"vwap"`
	AboveVWAP    bool              `json:"above_vwap"`
	EMABullish   bool              `json:"ema_bullish"`
	RVOL         float64           `json:"rvol"`
	RSI14        float64           `json:"rsi14"`
	DMA20        float64           `json:"dma20"`
	DMA40        float64           `json:"dma40"`
	DMA44        float64           `json:"dma44"`
	MA44Bull     bool              `json:"ma44_bull"`
	RSIOK        bool              `json:"rsi_ok"`
	ADX14        float64           `json:"adx14"`
	ADXBull      bool              `json:"adx_bull"`
	DailyUptrend bool              `json:"daily_uptrend"`
	HistWinPct   float64           `json:"hist_win_pct"`
	HistTrades   int               `json:"hist_trades"`
	GapPct       float64           `json:"gap_pct"`
	GapType      string            `json:"gap_type"`
	MTF15m       bool              `json:"mtf_15m"`
	MTF1h        bool              `json:"mtf_1h"`
	MTFHits      int               `json:"mtf_hits"`
	MTFLabel     string            `json:"mtf_label"`
	Score        float64           `json:"score"`
	Sector       string            `json:"sector"`
	MCapStr      string            `json:"mcap_str"`
	ROEStr       string            `json:"roe_str"`
	RevGrowthStr string            `json:"rev_growth_str"`
	PEStr        string            `json:"pe_str"`
	UserAdded    bool              `json:"user_added"`
}

func isORBTime(t string) bool { return t == "09:15" || t == "09:20" || t == "09:25" }

// OpeningRange returns OR High/Low from a session's bars.
func OpeningRange(bars []indicators.Bar) (hi, lo float64, n int) {
	var orb []indicators.Bar
	for _, b := range bars {
		if isORBTime(b.Time) {
			orb = append(orb, b)
		}
	}
	if len(orb) == 0 {
		if len(bars) >= 3 {
			orb = bars[:3]
		} else {
			orb = bars
		}
	}
	if len(orb) == 0 {
		return 0, 0, 0
	}
	hi, lo = orb[0].H, orb[0].L
	for _, b := range orb[1:] {
		hi = math.Max(hi, b.H)
		lo = math.Min(lo, b.L)
	}
	return indicators.Round(hi, 2), indicators.Round(lo, 2), len(orb)
}

// RiskPerShare implements the prototype's floor: half the range above the midpoint,
// but never under 0.5% of entry or ₹0.25.
func RiskPerShare(entry, orHigh, orLow float64) float64 {
	return math.Max(indicators.Round(entry-(orHigh+orLow)/2, 2), indicators.Round(math.Max(entry*0.005, 0.25), 2))
}

// Backtest replays the ORB rule on past sessions and counts 2R wins versus 1R losses.
func Backtest(sessions []market.Session) (wins, losses int) {
	for _, s := range sessions {
		db := s.Bars
		hi, lo, n := OpeningRange(db)
		if n < 2 || len(db) <= 3 {
			continue
		}
		trig := -1
		for i := 3; i < len(db); i++ {
			if db[i].C > hi {
				trig = i
				break
			}
		}
		if trig < 0 {
			continue
		}
		ep := db[trig].C
		r := math.Max(ep-(hi+lo)/2, math.Max(ep*0.005, 0.25))
		sp, tp := ep-r, ep+2*r
		for _, b := range db[trig+1:] {
			if b.L <= sp {
				losses++
				break
			}
			if b.H >= tp {
				wins++
				break
			}
		}
	}
	return
}

// Analyze builds a Setup from up to 60 sessions of 5-minute bars (oldest first).
// It returns nil when there is no usable session.
func Analyze(ticker string, sessions []market.Session, now time.Time, p Params) *Setup {
	if len(sessions) == 0 || len(sessions[len(sessions)-1].Bars) == 0 {
		return nil
	}
	ticker = market.NormalizeSymbol(ticker)
	today := sessions[len(sessions)-1]
	tb := today.Bars
	isToday := today.Date == clock.DateKey(now)
	orbReady := isToday && clock.AfterORB(now)

	orh, orl, _ := OpeningRange(tb)
	var trig *indicators.Bar
	if orbReady {
		for i := 3; i < len(tb); i++ {
			if tb[i].C > orh {
				trig = &tb[i]
				break
			}
		}
	}
	ep := orh
	if trig != nil {
		ep = indicators.Round(trig.C, 2)
	}
	rps := RiskPerShare(ep, orh, orl)
	s := &Setup{
		Ticker: ticker, Status: Waiting, TriggerTime: NoTrigger, ORHigh: orh, ORLow: orl,
		Entry: ep, RiskPerShare: rps, Stop: indicators.Round(ep-rps, 2), Target: indicators.Round(ep+2*rps, 2),
		Target3R: indicators.Round(ep+3*rps, 2), Bars: tb, Sector: "NSE Equity",
		MCapStr: "N/A", ROEStr: "N/A", RevGrowthStr: "N/A", PEStr: "N/A",
	}
	if isToday {
		s.SessionDate = clock.DateKey(now)
	} else {
		s.SessionDate = today.Date
	}
	if trig != nil {
		s.Status = Triggered
		s.TriggerTime = ampm(trig.Time)
	}

	closes := make([]float64, len(sessions))
	for i, ss := range sessions {
		closes[i] = ss.Bars[len(ss.Bars)-1].C
	}
	last := tb[len(tb)-1].C
	s.LastPrice = last
	s.DMA20 = indicators.Round(indicators.SMA(closes, 20), 2)
	s.DMA40 = indicators.Round(indicators.SMA(closes, 40), 2)
	s.DailyUptrend = last >= s.DMA20 && s.DMA20 >= s.DMA40*0.995
	s.VWAP = indicators.Round(indicators.VWAP(tb), 2)
	if s.VWAP == 0 {
		s.VWAP = last
	}
	s.AboveVWAP = last > s.VWAP

	var recent []float64
	for _, ss := range indicators.Last(sessions, 2) {
		for _, b := range ss.Bars {
			recent = append(recent, b.C)
		}
	}
	ema9, ema21 := indicators.EMA(indicators.Last(recent, 30), 9), indicators.EMA(indicators.Last(recent, 45), 21)
	s.EMABullish = ema9 > ema21
	s.RSI14 = indicators.RSI(indicators.Last(recent, 50), 14)

	// Time-matched relative volume against up to 10 prior sessions.
	var cumV float64
	for _, b := range tb {
		v := float64(b.V)
		if v == 0 {
			v = 1
		}
		cumV += v
	}
	prior := sessions[:len(sessions)-1]
	var hist []float64
	for _, ss := range indicators.Last(prior, 10) {
		if len(ss.Bars) >= len(tb) {
			var v float64
			for _, b := range ss.Bars[:len(tb)] {
				v += float64(b.V)
			}
			hist = append(hist, v)
		}
	}
	avgVol := cumV
	if len(hist) > 0 {
		avgVol = indicators.SMA(hist, len(hist))
	}
	s.RVOL = 1
	if avgVol > 0 {
		s.RVOL = indicators.Round(cumV/avgVol, 2)
	}

	wins, losses := Backtest(prior)
	s.HistTrades = wins + losses
	s.HistWinPct = 50
	if s.HistTrades > 0 {
		s.HistWinPct = indicators.Round(float64(wins)/float64(s.HistTrades)*100, 1)
	}

	var rets []float64
	for _, ss := range prior {
		for i := 1; i < len(ss.Bars); i++ {
			if pc := ss.Bars[i-1].C; pc != 0 {
				rets = append(rets, (ss.Bars[i].C-pc)/pc)
			}
		}
	}
	steps := 75 - len(tb)
	if steps < 20 {
		steps = 20
	}
	s.MC = montecarlo.Simulate(montecarlo.Params{Entry: ep, Stop: s.Stop, Target: s.Target, Returns: rets, Paths: p.MCPaths, Steps: steps, Seed: p.MCSeed})

	prevClose := tb[0].O
	if len(sessions) > 1 {
		prevClose = closes[len(closes)-2]
	}
	if len(sessions) > 2 && closes[len(closes)-3] != 0 {
		s.PrevChgPct = indicators.Round((closes[len(closes)-2]-closes[len(closes)-3])/closes[len(closes)-3]*100, 2)
	}
	if prevClose != 0 {
		s.ChgPct = indicators.Round((last-prevClose)/prevClose*100, 2)
		s.GapPct = indicators.Round((tb[0].O-prevClose)/prevClose*100, 2)
	}
	s.GapType = GapType(s.GapPct)

	// Multi-timeframe confluence from the last 5 sessions.
	last5 := indicators.Last(sessions, 5)
	var flat []float64
	var b15 []indicators.Bar
	for _, ss := range last5 {
		for i, b := range ss.Bars {
			flat = append(flat, b.C)
			if i%3 == 0 {
				b15 = append(b15, b)
			}
		}
	}
	c15, c60 := every(flat, 2, 3), every(flat, 11, 12)
	if len(c15) >= 5 {
		s.MTF15m = indicators.EMA(c15, 9) > indicators.EMA(c15, 21)
	} else {
		s.MTF15m = s.EMABullish
	}
	if len(c60) >= 3 {
		s.MTF1h = last > indicators.EMA(c60, 12)
	} else {
		s.MTF1h = s.DailyUptrend
	}
	s.DMA44 = indicators.Round(indicators.SMA(closes, 44), 2)
	dma44Prev := s.DMA44
	if len(closes) > 1 {
		dma44Prev = indicators.Round(indicators.SMA(closes[:len(closes)-1], 44), 2)
	}
	s.MA44Bull = last > s.DMA44 && s.DMA44 >= dma44Prev
	s.RSIOK = s.RSI14 >= 55 && s.RSI14 <= 75
	adx := indicators.ADX(b15, 14)
	if len(b15) < 16 {
		adx = indicators.ADXResult{ADX: 20}
	}
	s.ADX14, s.ADXBull = adx.ADX, adx.Bullish()
	s.MTFHits = btoi(s.EMABullish) + btoi(s.MTF15m) + btoi(s.MTF1h) + btoi(s.MA44Bull) + btoi(s.RSIOK)
	s.MTFLabel = MTFLabel(s.MTFHits)

	s.Score = indicators.Round(s.PrevChgPct+s.ChgPct+
		bonus(s.AboveVWAP, 1.5)+bonus(s.EMABullish, 1.5)+bonus(s.DailyUptrend, 1.5)+
		bonus(s.RVOL >= 1.3, 1.5)+bonus(s.RSI14 >= 50 && s.RSI14 <= 75, 1)+bonus(trig != nil, 2), 2)
	s.Shares1x = sizing.Shares(p.Capital, p.MaxRisk, ep, rps, 1)
	s.Shares5x = sizing.Shares(p.Capital, p.MaxRisk, ep, rps, 5)
	return s
}

// GapType classifies the opening gap (±0.75%).
func GapType(pct float64) string {
	switch {
	case pct >= 0.75:
		return "GAP UP"
	case pct <= -0.75:
		return "GAP DOWN"
	}
	return "FLAT"
}

// MTFLabel renders the 5-gate confluence label.
func MTFLabel(hits int) string {
	switch {
	case hits >= 4:
		return itoa(hits) + "/5 BULL"
	case hits == 3:
		return "3/5 MIXED"
	}
	return itoa(hits) + "/5 WEAK"
}

// ApplyTick updates a setup with a live price. It triggers the breakout once
// the opening range is complete and price exceeds OR High, and reports whether
// this tick caused the trigger.
func ApplyTick(s *Setup, q market.Quote, now time.Time) bool {
	s.LastPrice, s.ChgPct = q.Price, q.ChgPct
	if n := len(s.Bars); n > 0 {
		b := &s.Bars[n-1]
		b.C = q.Price
		b.H = math.Max(b.H, q.Price)
		b.L = math.Min(b.L, q.Price)
	}
	if clock.AfterORB(now) && s.Status != Triggered && q.Price > s.ORHigh {
		s.Status = Triggered
		s.TriggerTime = clock.AMPM(now)
		return true
	}
	return false
}

// ResetDay clears trigger state at a new session.
func ResetDay(s *Setup) {
	s.Status = Waiting
	s.TriggerTime = NoTrigger
}

func every(v []float64, start, step int) []float64 {
	var out []float64
	for i := start; i < len(v); i += step {
		out = append(out, v[i])
	}
	if len(out) == 0 {
		return v
	}
	return out
}

func bonus(ok bool, pts float64) float64 {
	if ok {
		return pts
	}
	return 0
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func itoa(n int) string { return string(rune('0' + n)) }

func ampm(hhmm string) string {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return hhmm
	}
	return t.Format("03:04 PM")
}
