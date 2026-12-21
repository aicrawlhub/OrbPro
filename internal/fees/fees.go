// Package fees estimates Indian equity brokerage and statutory charges.
//
// Rates follow the stock-pro-desk prototype. They are estimates for planning,
// not a contract note; brokers and exchanges revise them. See Rates.
package fees

import "math"

// Product is the order product type.
type Product string

const (
	MIS Product = "MIS" // intraday, 5x leverage
	CNC Product = "CNC" // delivery, 1x
)

// Leverage returns the margin multiple for the product.
func (p Product) Leverage() float64 {
	if p == MIS {
		return 5
	}
	return 1
}

// Broker identifies a supported broker's brokerage plan.
type Broker string

const (
	Zerodha Broker = "zerodha"
	Upstox  Broker = "upstox"
	Dhan    Broker = "dhan"
	Groww   Broker = "groww"
	Angel   Broker = "angel"
	Kotak   Broker = "kotak"
	ICICI   Broker = "icici"
)

// Brokers lists the supported brokers with display names, in UI order.
var Brokers = []struct {
	ID   Broker `json:"id"`
	Name string `json:"name"`
}{
	{Zerodha, "Zerodha"}, {Angel, "Angel One"}, {Dhan, "Dhan"}, {Groww, "Groww"},
	{Upstox, "Upstox"}, {Kotak, "Kotak Neo"}, {ICICI, "ICICI Direct"},
}

// Rates are the statutory rates used (fractions of value).
var Rates = struct {
	STTIntradaySell, STTDelivery, Exchange, SEBI, StampIntraday, StampDelivery, GST float64
}{
	STTIntradaySell: 0.00025, STTDelivery: 0.001, Exchange: 0.0000325, SEBI: 0.000001,
	StampIntraday: 0.00003, StampDelivery: 0.00015, GST: 0.18,
}

// Breakdown itemises the charges of a round trip (buy then sell).
type Breakdown struct {
	Brokerage float64 `json:"brokerage"`
	STT       float64 `json:"stt"`
	Exchange  float64 `json:"exchange"`
	SEBI      float64 `json:"sebi"`
	Stamp     float64 `json:"stamp"`
	GST       float64 `json:"gst"`
	Total     float64 `json:"total"`
}

// RoundTrip computes charges for buying qty at entry and selling at exit.
func RoundTrip(b Broker, p Product, entry, exit float64, qty int) Breakdown {
	q := float64(qty)
	buy, sell := entry*q, exit*q
	turnover := buy + sell
	var brk float64
	switch b {
	case Zerodha, Upstox, Dhan:
		brk = math.Min(20, buy*0.0003) + math.Min(20, sell*0.0003)
	case Groww:
		brk = math.Min(20, buy*0.001) + math.Min(20, sell*0.001)
	case Angel:
		if p == MIS {
			brk = 40
		}
	case ICICI:
		brk = turnover * 0.000275
	}
	var stt, stamp float64
	if p == MIS {
		stt = sell * Rates.STTIntradaySell
		stamp = buy * Rates.StampIntraday
	} else {
		stt = turnover * Rates.STTDelivery
		stamp = buy * Rates.StampDelivery
	}
	exch := turnover * Rates.Exchange
	sebi := turnover * Rates.SEBI
	gst := (brk + exch + sebi) * Rates.GST
	return Breakdown{
		Brokerage: brk, STT: stt, Exchange: exch, SEBI: sebi, Stamp: stamp, GST: gst,
		Total: brk + stt + exch + sebi + stamp + gst,
	}
}

// QuickEstimate is the flat estimate used for paper-trade P&L when the broker is unknown.
func QuickEstimate(entry, exit float64, qty int) float64 {
	turnover := (entry + exit) * float64(qty)
	return math.Min(40, turnover*0.0003) + turnover*0.00028
}
