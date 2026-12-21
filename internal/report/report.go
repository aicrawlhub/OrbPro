// Package report renders the end-of-day / strategy HTML report.
package report

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/journal"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

// Data feeds the template.
type Data struct {
	Generated  time.Time
	Nifty      *orb.Regime
	TopPick    orb.TopPick
	Setups     []*orb.Setup
	Triggered  int
	AvgWinPct  float64
	Trades     []journal.Trade
	Summary    journal.Summary
	Disclaimer string
}

var funcs = template.FuncMap{
	"clean": market.CleanSymbol,
	"inr":   func(v float64) string { return fmt.Sprintf("₹%.2f", v) },
	"pct":   func(v float64) string { return fmt.Sprintf("%+.2f%%", v) },
	"ist":   func(t time.Time) string { return t.In(clock.IST).Format("02 Jan 2006, 03:04 PM IST") },
	"pos":   func(v float64) bool { return v >= 0 },
}

var tpl = template.Must(template.New("r").Funcs(funcs).Parse(`<!DOCTYPE html><html><head><meta charset="utf-8">
<title>StockPro — Session Report</title>
<style>body{font-family:system-ui,sans-serif;margin:28px;color:#0f172a}h1{margin:0 0 4px}small{color:#64748b}
table{border-collapse:collapse;width:100%;margin:12px 0 24px;font-size:13px}th,td{border-bottom:1px solid #e2e8f0;padding:6px 8px;text-align:right}
th:first-child,td:first-child{text-align:left}.up{color:#16a34a}.dn{color:#dc2626}.box{display:inline-block;margin:0 18px 12px 0}
.disc{font-size:11px;color:#64748b;border-top:1px solid #e2e8f0;padding-top:10px}</style></head><body>
<h1>StockPro — Intraday ORB Session Report</h1><small>Generated {{ist .Generated}}</small>
<p><span class="box"><b>Setups:</b> {{len .Setups}}</span><span class="box"><b>Triggered:</b> {{.Triggered}}</span>
<span class="box"><b>Avg 60d ORB win:</b> {{printf "%.1f" .AvgWinPct}}%</span>
{{if .Nifty}}<span class="box"><b>NIFTY 50:</b> {{printf "%.2f" .Nifty.Price}} ({{pct .Nifty.ChgPct}}) · {{.Nifty.Regime}}</span>{{end}}
{{if .TopPick.Ticker}}<span class="box"><b>Top pick:</b> {{clean .TopPick.Ticker}} ({{.TopPick.Gates}}/7 gates)</span>{{end}}</p>
<h2>Setups</h2><table><tr><th>Symbol</th><th>Status</th><th>Last</th><th>Change</th><th>Entry</th><th>Stop</th><th>Target 2R</th><th>60d win</th><th>RVOL</th><th>MC target / stop</th></tr>
{{range .Setups}}<tr><td><b>{{clean .Ticker}}</b></td><td>{{.Status}}</td><td>{{inr .LastPrice}}</td><td class="{{if pos .ChgPct}}up{{else}}dn{{end}}">{{pct .ChgPct}}</td>
<td>{{inr .Entry}}</td><td>{{inr .Stop}}</td><td>{{inr .Target}}</td><td>{{.HistWinPct}}%</td><td>{{.RVOL}}x</td><td>{{.MC.TargetPct}}% / {{.MC.StopPct}}%</td></tr>{{end}}</table>
<h2>Paper trade journal</h2><p>Open {{.Summary.Open}} · Closed {{.Summary.Closed}} · Win rate {{.Summary.WinRatePct}}% · Net P&amp;L
<b class="{{if pos .Summary.NetPnL}}up{{else}}dn{{end}}">{{inr .Summary.NetPnL}}</b></p>
<table><tr><th>Time</th><th>Symbol</th><th>Qty</th><th>Entry</th><th>Exit</th><th>Status</th><th>Net P&amp;L</th></tr>
{{range .Trades}}<tr><td>{{.Time}}</td><td><b>{{clean .Ticker}}</b></td><td>{{.Qty}} ({{.Mode}})</td><td>{{inr .Entry}}</td>
<td>{{if .Exit}}{{inr .Exit}}{{else}}OPEN{{end}}</td><td>{{.Status}}</td><td class="{{if pos .NetPnL}}up{{else}}dn{{end}}">{{inr .NetPnL}}</td></tr>{{end}}</table>
<p class="disc">{{.Disclaimer}}</p></body></html>`))

// Render produces the report HTML.
func Render(d Data) ([]byte, error) {
	for _, s := range d.Setups {
		if s.Status == orb.Triggered {
			d.Triggered++
		}
		d.AvgWinPct += s.HistWinPct
	}
	if len(d.Setups) > 0 {
		d.AvgWinPct /= float64(len(d.Setups))
	}
	var b bytes.Buffer
	err := tpl.Execute(&b, d)
	return b.Bytes(), err
}

// Save writes the report to dir/YYYY-MM-DD_EOD_Report.html and returns the path.
func Save(dir string, d Data) (string, error) {
	html, err := Render(d)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, clock.DateKey(d.Generated)+"_EOD_Report.html")
	return p, os.WriteFile(p, html, 0o600)
}

// DueEOD reports whether the automatic 15:35 IST weekday report should run now,
// given the date it last ran.
func DueEOD(now time.Time, lastRun string) bool {
	return !clock.IsWeekend(now) && clock.Minutes(now) >= clock.EODReport && lastRun != clock.DateKey(now)
}
