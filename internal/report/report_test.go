package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/journal"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

func TestRenderSave(t *testing.T) {
	gen := time.Date(2026, 12, 21, 15, 35, 0, 0, clock.IST)
	d := Data{
		Generated: gen, Nifty: &orb.Regime{Price: 24000, ChgPct: 0.5, Regime: "BULLISH"},
		TopPick: orb.TopPick{Ticker: "TCS.NS", Gates: 6},
		Setups: []*orb.Setup{
			{Ticker: "TCS.NS", Status: orb.Triggered, HistWinPct: 60, ChgPct: 1},
			{Ticker: "<b>X</b>", Status: orb.Waiting, HistWinPct: 40, ChgPct: -1},
		},
		Trades:     []journal.Trade{{Ticker: "TCS.NS", Status: "OPEN"}, {Ticker: "TCS.NS", Exit: 10, Status: "CLOSED", NetPnL: -1}},
		Disclaimer: "Not advice",
	}
	html, err := Render(d)
	s := string(html)
	if err != nil || !strings.Contains(s, "Triggered:</b> 1") || !strings.Contains(s, "50.0%") || !strings.Contains(s, "BULLISH") ||
		!strings.Contains(s, "TCS (6/7 gates)") || !strings.Contains(s, "&lt;b&gt;X") || !strings.Contains(s, "21 Dec 2026, 03:35 PM IST") || !strings.Contains(s, "Not advice") {
		t.Fatal(err, s)
	}
	if empty, err := Render(Data{}); err != nil || strings.Contains(string(empty), "NIFTY") {
		t.Fatal("empty report")
	}
	dir := filepath.Join(t.TempDir(), "reports")
	p, err := Save(dir, d)
	if err != nil || filepath.Base(p) != "2026-12-21_EOD_Report.html" {
		t.Fatal(p, err)
	}
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o600)
	if _, err := Save(filepath.Join(f, "x"), d); err == nil {
		t.Fatal("bad dir")
	}
}

func TestDueEOD(t *testing.T) {
	mon := time.Date(2026, 12, 21, 15, 36, 0, 0, clock.IST)
	if !DueEOD(mon, "") || DueEOD(mon, "2026-12-21") || DueEOD(mon.Add(-10*time.Minute), "") || DueEOD(mon.AddDate(0, 0, -1), "") {
		t.Fatal("due")
	}
}
