// Package clock models NSE trading hours in Indian Standard Time.
package clock

import (
	"fmt"
	"time"
)

// IST is Asia/Kolkata. India has no daylight saving, so a fixed zone is exact
// and avoids depending on the OS time zone database (missing on some Windows installs).
var IST = time.FixedZone("IST", 5*3600+30*60)

// Session boundaries in minutes after midnight IST.
const (
	PreOpenStart = 9 * 60     // 09:00
	MarketOpen   = 9*60 + 15  // 09:15
	ORBEnd       = 9*60 + 30  // 09:30, end of the 15-minute opening range
	MarketClose  = 15*60 + 30 // 15:30
	EODReport    = 15*60 + 35 // 15:35
)

// Phase is the market session phase.
type Phase string

const (
	PhasePreOpen    Phase = "PRE-OPEN"
	PhaseORBForming Phase = "ORB FORMING"
	PhaseLive       Phase = "LIVE"
	PhaseClosed     Phase = "CLOSED"
)

// Clock returns the current time. Tests substitute a fixed clock.
type Clock interface{ Now() time.Time }

// System is the real wall clock.
type System struct{}

// Now returns time.Now in IST.
func (System) Now() time.Time { return time.Now().In(IST) }

// Fixed is a clock frozen at T (for tests and replays).
type Fixed struct{ T time.Time }

// Now returns the fixed time in IST.
func (f Fixed) Now() time.Time { return f.T.In(IST) }

// Minutes returns minutes after midnight IST.
func Minutes(t time.Time) int {
	t = t.In(IST)
	return t.Hour()*60 + t.Minute()
}

// IsWeekend reports Saturday or Sunday in IST.
func IsWeekend(t time.Time) bool {
	wd := t.In(IST).Weekday()
	return wd == time.Saturday || wd == time.Sunday
}

// AfterORB reports whether the opening range is complete (09:30 IST or later).
func AfterORB(t time.Time) bool { return Minutes(t) >= ORBEnd }

// InSession reports whether a bar timestamp falls inside regular NSE hours on a weekday.
func InSession(t time.Time) bool {
	m := Minutes(t)
	return !IsWeekend(t) && m >= MarketOpen && m < MarketClose
}

// DateKey returns YYYY-MM-DD in IST.
func DateKey(t time.Time) string { return t.In(IST).Format("2006-01-02") }

// HHMM returns 24-hour HH:MM in IST.
func HHMM(t time.Time) string { return t.In(IST).Format("15:04") }

// AMPM returns 12-hour "03:04 PM" in IST.
func AMPM(t time.Time) string { return t.In(IST).Format("03:04 PM") }

// Status describes the session at a moment, for the header countdown.
type Status struct {
	Phase      Phase  `json:"phase"`
	Label      string `json:"label"`
	SecondsTo  int    `json:"secondsTo"`
	MarketOpen bool   `json:"marketOpen"` // true when live polling is useful
}

// SessionStatus computes the header pill for time t.
func SessionStatus(t time.Time) Status {
	t = t.In(IST)
	sec := t.Hour()*3600 + t.Minute()*60 + t.Second()
	wknd := IsWeekend(t)
	switch {
	case !wknd && sec >= PreOpenStart*60 && sec < MarketOpen*60:
		left := MarketOpen*60 - sec
		return Status{PhasePreOpen, "PRE-OPEN · OPENS IN " + FormatDuration(left), left, true}
	case !wknd && sec >= MarketOpen*60 && sec < ORBEnd*60:
		left := ORBEnd*60 - sec
		return Status{PhaseORBForming, "ORB FORMING · " + FormatDuration(left) + " LEFT", left, true}
	case !wknd && sec >= ORBEnd*60 && sec < MarketClose*60:
		left := MarketClose*60 - sec
		return Status{PhaseLive, "LIVE · CLOSES IN " + FormatDuration(left), left, true}
	}
	left := secondsToNextOpen(t)
	// A 5-minute tail after close keeps one last poll for closing prices.
	tail := !wknd && sec >= MarketClose*60 && sec < MarketClose*60+300
	return Status{PhaseClosed, "CLOSED · OPENS IN " + FormatDuration(left), left, tail}
}

func secondsToNextOpen(t time.Time) int {
	day := time.Date(t.Year(), t.Month(), t.Day(), 9, 15, 0, 0, IST)
	if !t.Before(day) {
		day = day.AddDate(0, 0, 1)
	}
	for IsWeekend(day) {
		day = day.AddDate(0, 0, 1)
	}
	return int(day.Sub(t).Seconds())
}

// FormatDuration renders seconds as "01h 02m 03s" (hours omitted when zero).
func FormatDuration(s int) string {
	if s < 0 {
		s = 0
	}
	h, m, x := s/3600, (s%3600)/60, s%60
	if h > 0 {
		return fmt.Sprintf("%02dh %02dm %02ds", h, m, x)
	}
	return fmt.Sprintf("%02dm %02ds", m, x)
}
