package clock

import (
	"testing"
	"time"
)

func at(y int, m time.Month, d, h, min, s int) time.Time {
	return time.Date(y, m, d, h, min, s, 0, IST)
}

func TestClocks(t *testing.T) {
	if (System{}).Now().Location() != IST {
		t.Fatal("system clock not in IST")
	}
	f := Fixed{T: time.Date(2026, 12, 21, 4, 0, 0, 0, time.UTC)}
	if got := HHMM(f.Now()); got != "09:30" {
		t.Fatalf("fixed HHMM = %s", got)
	}
}

func TestHelpers(t *testing.T) {
	mon := at(2026, 12, 21, 9, 30, 0) // Monday
	if Minutes(mon) != ORBEnd || !AfterORB(mon) || AfterORB(at(2026, 12, 21, 9, 29, 0)) {
		t.Fatal("minutes / AfterORB")
	}
	if IsWeekend(mon) || !IsWeekend(at(2026, 12, 19, 10, 0, 0)) || !IsWeekend(at(2026, 12, 20, 10, 0, 0)) {
		t.Fatal("weekend")
	}
	if !InSession(mon) || InSession(at(2026, 12, 21, 9, 14, 0)) || InSession(at(2026, 12, 21, 15, 30, 0)) || InSession(at(2026, 12, 19, 10, 0, 0)) {
		t.Fatal("in session")
	}
	if DateKey(mon) != "2026-12-21" || AMPM(at(2026, 12, 21, 15, 4, 0)) != "03:04 PM" {
		t.Fatal("formatters")
	}
}

func TestSessionStatus(t *testing.T) {
	cases := []struct {
		t     time.Time
		phase Phase
		label string
		open  bool
	}{
		{at(2026, 12, 21, 9, 0, 0), PhasePreOpen, "PRE-OPEN · OPENS IN 15m 00s", true},
		{at(2026, 12, 21, 9, 20, 0), PhaseORBForming, "ORB FORMING · 10m 00s LEFT", true},
		{at(2026, 12, 21, 14, 30, 0), PhaseLive, "LIVE · CLOSES IN 01h 00m 00s", true},
		{at(2026, 12, 21, 15, 32, 0), PhaseClosed, "", true},
		{at(2026, 12, 21, 20, 0, 0), PhaseClosed, "CLOSED · OPENS IN 13h 15m 00s", false},
		{at(2026, 12, 21, 8, 0, 0), PhaseClosed, "CLOSED · OPENS IN 01h 15m 00s", false},
		{at(2026, 12, 19, 10, 0, 0), PhaseClosed, "CLOSED · OPENS IN 47h 15m 00s", false}, // Saturday -> Monday
		{at(2026, 12, 25, 20, 0, 0), PhaseClosed, "CLOSED · OPENS IN 61h 15m 00s", false}, // Friday night
	}
	for _, c := range cases {
		s := SessionStatus(c.t)
		if s.Phase != c.phase || s.MarketOpen != c.open || (c.label != "" && s.Label != c.label) {
			t.Errorf("%v: got %+v", c.t, s)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	if FormatDuration(-5) != "00m 00s" || FormatDuration(61) != "01m 01s" || FormatDuration(3661) != "01h 01m 01s" {
		t.Fatal("format")
	}
}
