// Package sizing turns a setup into share quantities, margin and profit projections.
package sizing

import (
	"fmt"
	"math"

	"github.com/Artificial-Unintellegence/OrbPro/internal/fees"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// Shares caps quantity so a stop-out loses at most maxRisk and the position
// fits capital x leverage. It never returns less than zero.
func Shares(capital, maxRisk, entry, riskPerShare, leverage float64) int {
	if entry <= 0 || riskPerShare <= 0 {
		return 0
	}
	byRisk := math.Floor(maxRisk / riskPerShare)
	byCap := math.Floor(capital * leverage / entry)
	return int(math.Max(0, math.Min(byRisk, byCap)))
}

// Plan is the position calculator's output.
type Plan struct {
	Qty         int            `json:"qty"`
	Product     fees.Product   `json:"product"`
	Exposure    float64        `json:"exposure"`
	Margin      float64        `json:"margin"`
	GrossProfit float64        `json:"gross_profit"`
	MaxLoss     float64        `json:"max_loss"`
	Charges     fees.Breakdown `json:"charges"`
	NetProfit   float64        `json:"net_profit"`
}

// Calculate projects a trade from entry to target with a stop, after charges.
func Calculate(b fees.Broker, p fees.Product, entry, stop, target float64, qty int) Plan {
	if qty < 1 {
		qty = 1
	}
	q := float64(qty)
	exp := q * entry
	ch := fees.RoundTrip(b, p, entry, target, qty)
	gross := q * (target - entry)
	return Plan{
		Qty: qty, Product: p, Exposure: exp, Margin: exp / p.Leverage(),
		GrossProfit: gross, MaxLoss: q * (entry - stop), Charges: ch, NetProfit: gross - ch.Total,
	}
}

// ScaleOut is the PRO partial-exit projection: half at 1.5R, the rest at 3R.
type ScaleOut struct {
	FirstQty    int     `json:"first_qty"`
	FirstPrice  float64 `json:"first_price"`
	FirstGain   float64 `json:"first_gain"`
	SecondQty   int     `json:"second_qty"`
	SecondPrice float64 `json:"second_price"`
	SecondGain  float64 `json:"second_gain"`
	Gross       float64 `json:"gross"`
	Charges     float64 `json:"charges"`
	Net         float64 `json:"net"`
}

// PlanScaleOut splits qty into two exits and nets out charges for each leg.
func PlanScaleOut(b fees.Broker, p fees.Product, entry, stop float64, qty int) ScaleOut {
	r := math.Max(0.05, entry-stop)
	h1 := (qty + 1) / 2
	h2 := qty - h1
	p1, p2 := entry+1.5*r, entry+3*r
	g1, g2 := float64(h1)*1.5*r, float64(h2)*3*r
	ch := fees.RoundTrip(b, p, entry, p1, h1).Total
	if h2 > 0 {
		ch += fees.RoundTrip(b, p, entry, p2, h2).Total
	}
	return ScaleOut{
		FirstQty: h1, FirstPrice: round2(p1), FirstGain: round2(g1),
		SecondQty: h2, SecondPrice: round2(p2), SecondGain: round2(g2),
		Gross: round2(g1 + g2), Charges: round2(ch), Net: round2(g1 + g2 - ch),
	}
}

// OrderTicket is the clipboard text: "SYMBOL | BUY Qty (5x MIS) | Entry | SL | Target".
func OrderTicket(symbol string, qty int, p fees.Product, entry, stop, target float64) string {
	mode := "5x MIS"
	if p == fees.CNC {
		mode = "1x CNC"
	}
	return fmt.Sprintf("%s | BUY %d (%s) | Entry ₹%.2f | SL ₹%.2f | Target ₹%.2f",
		market.CleanSymbol(symbol), qty, mode, entry, stop, target)
}

// TrailState is the trailing-stop milestone for a triggered setup.
type TrailState struct {
	Stage   string  `json:"stage"` // INITIAL, ACTIVE, BREAKEVEN, LOCK_1R
	RMult   float64 `json:"r_mult"`
	StopNow float64 `json:"stop_now"`
	Label   string  `json:"label"`
}

// Trail applies the prototype's rules: below entry or untriggered keeps the 1R stop;
// at +1R move the stop to breakeven; at +1.5R trail to lock +1R.
func Trail(triggered bool, price, entry, stop float64) TrailState {
	risk := math.Max(0.05, entry-stop)
	r := (price - entry) / risk
	switch {
	case !triggered || price < entry:
		return TrailState{"INITIAL", round2(r), stop, fmt.Sprintf("SL: 1R INITIAL (₹%.2f)", stop)}
	case r >= 1.5:
		return TrailState{"LOCK_1R", round2(r), round2(entry + risk), fmt.Sprintf("TRAIL SL → +1R LOCK (₹%.2f)", entry+risk)}
	case r >= 1.0:
		return TrailState{"BREAKEVEN", round2(r), entry, fmt.Sprintf("MOVE SL → BREAKEVEN (₹%.2f)", entry)}
	default:
		return TrailState{"ACTIVE", round2(r), stop, fmt.Sprintf("ACTIVE · +%.2fR (BE @ ₹%.2f)", math.Max(0, r), entry+risk)}
	}
}

// Proximity is the header badge: distance from price to the ORB trigger.
type Proximity struct {
	State string  `json:"state"` // ACTIVE, NEAR, AT, FAR
	Pct   float64 `json:"pct"`
	Label string  `json:"label"`
}

// BreakoutProximity follows the spec: BREAKOUT ACTIVE once triggered,
// "X.XX% to Trigger" in amber when within 0.50%, "At ORB High" at the level.
func BreakoutProximity(triggered bool, price, orHigh float64) Proximity {
	if triggered {
		return Proximity{"ACTIVE", 0, "BREAKOUT ACTIVE"}
	}
	if orHigh <= 0 {
		return Proximity{"FAR", 0, "—"}
	}
	d := (orHigh - price) / orHigh * 100
	switch {
	case d <= 0.005:
		return Proximity{"AT", 0, "At ORB High"}
	case d <= 0.5:
		return Proximity{"NEAR", round2(d), fmt.Sprintf("%.2f%% to Trigger", d)}
	default:
		return Proximity{"FAR", round2(d), fmt.Sprintf("%.2f%% to Trigger", d)}
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
