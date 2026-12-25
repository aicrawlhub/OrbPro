package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/account"
	"github.com/Artificial-Unintellegence/OrbPro/internal/alerts"
	"github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/journal"
	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/demo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/montecarlo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

type mclock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *mclock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *mclock) Set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

type host struct {
	mu      sync.Mutex
	events  map[string]int
	last    map[string]any
	opened  []string
	clip    string
	clipErr error
	quit    bool
}

func (h *host) Emit(e string, d any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events[e]++
	h.last[e] = d
}
func (h *host) OpenURL(u string) { h.mu.Lock(); h.opened = append(h.opened, u); h.mu.Unlock() }
func (h *host) SetClipboard(t string) error {
	h.clip = t
	return h.clipErr
}
func (h *host) Quit() { h.quit = true }
func (h *host) count(e string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.events[e]
}

type env struct {
	a    *App
	h    *host
	c    *mclock
	dir  string
	acct *account.Manager
	priv string
}

func newEnv(t *testing.T, pro bool) *env {
	t.Helper()
	pub, priv, _ := licence.GenerateKey()
	dir := t.TempDir()
	c := &mclock{t: time.Date(2026, 12, 21, 11, 0, 0, 0, clock.IST)}
	acct, err := account.NewManager(dir, pub, nil, c.Now)
	if err != nil {
		t.Fatal(err)
	}
	if pro {
		envl, _ := licence.Sign(licence.Licence{ID: "1", Email: "a@b.in", Plan: licence.PlanPro, ExpiresAt: c.Now().Add(30 * 24 * time.Hour)}, priv)
		if _, err := acct.ApplyKey(envl); err != nil {
			t.Fatal(err)
		}
	}
	h := &host{events: map[string]int{}, last: map[string]any{}}
	d := alerts.New()
	d.Run = func(string, ...string) error { return nil }
	a := New(Deps{Dir: dir, Data: &demo.Provider{Clock: c}, Clock: c, Account: acct, Alerts: d, Host: h, DataName: "demo"})
	a.settings.Update(func(s *config.Settings) { s.PoolSize = 10; s.TopN = 8; s.Universe = s.Universe[:3] })
	return &env{a, h, c, dir, acct, priv}
}

func (e *env) scan(t *testing.T) {
	t.Helper()
	if !e.a.StartScan() {
		t.Fatal("scan not started")
	}
	if e.a.StartScan() {
		t.Fatal("second scan should be ignored")
	}
	deadline := time.Now().Add(30 * time.Second)
	for e.h.count("scan:done") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("scan timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBootSignInSettings(t *testing.T) {
	e := newEnv(t, false)
	a := e.a
	b := a.Boot()
	if b.SignedIn || b.DataSource != "demo" || b.Entitlement.Plan != "FREE" || b.PriceLabel == "" || b.Activation || b.Disclaimer == "" {
		t.Fatalf("%+v", b)
	}
	if a.SignIn("bad", true) == nil {
		t.Fatal("bad email")
	}
	if err := a.SignIn("me@x.in", true); err != nil || !a.Boot().SignedIn || a.Boot().Email != "me@x.in" {
		t.Fatal(err)
	}
	if err := a.SignOut(); err != nil || a.Boot().SignedIn {
		t.Fatal("sign out")
	}
	if a.DeviceID() != e.acct.DeviceID() {
		t.Fatal("device")
	}
	if err := a.OpenCheckout(); err == nil {
		t.Fatal("no checkout url")
	}
	if _, err := a.Activate("a@b.in", "sub"); err != account.ErrNotConfigured {
		t.Fatal(err)
	}
	if _, err := a.ApplyLicenceKey("junk"); err == nil {
		t.Fatal("junk key")
	}
	f, bad := 0.0, -1.0
	if _, err := a.SaveSettings(SettingsPatch{CapitalINR: &bad}); err == nil {
		t.Fatal("negative capital")
	}
	theme, yes, no, cap := "light", true, false, 50000.0
	s, err := a.SaveSettings(SettingsPatch{Theme: &theme, TourDone: &yes, CapitalINR: &cap, TelemetryConsent: &yes})
	if err != nil || s.Theme != "light" || !s.TourDone || s.CapitalINR != 50000 || !*s.TelemetryConsent {
		t.Fatal(s, err)
	}
	a.track("x", nil)
	if _, err := os.Stat(filepath.Join(e.dir, "telemetry.jsonl")); err != nil {
		t.Fatal("telemetry not queued with consent")
	}
	a.SaveSettings(SettingsPatch{TelemetryConsent: &no, MaxRiskINR: nil})
	if _, err := os.Stat(filepath.Join(e.dir, "telemetry.jsonl")); !os.IsNotExist(err) {
		t.Fatal("queue kept after consent withdrawn")
	}
	_ = f
	if err := a.SaveAlertSettings(AlertSettings{Desktop: true, NtfyTopic: " t ", TelegramToken: " 1234567890abc ", TelegramChat: "9"}); err != nil {
		t.Fatal(err)
	}
	if g := a.GetAlertSettings(); g.NtfyTopic != "t" || g.TelegramToken != "1234567890abc" {
		t.Fatal(g)
	}
	if tok := a.Boot().Settings.TelegramToken; tok != "1234••••••0abc" {
		t.Fatal(tok)
	}
	if maskToken("short") != "short" {
		t.Fatal("mask")
	}
}

func TestAlertsAndTelegram(t *testing.T) {
	e := newEnv(t, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			w.Write([]byte(`{"result":[{"message":{"chat":{"id":77}}}]}`))
			return
		}
		w.WriteHeader(500)
	}))
	defer srv.Close()
	e.a.d.Alerts.HTTP, e.a.d.Alerts.NtfyBase, e.a.d.Alerts.TelegramBase = srv.Client(), srv.URL, srv.URL
	e.a.SaveAlertSettings(AlertSettings{Desktop: true, NtfyTopic: "t"})
	if errs := e.a.TestAlert(); len(errs) != 1 {
		t.Fatal(errs)
	}
	if id, err := e.a.DetectTelegramChat("tok"); err != nil || id != "77" {
		t.Fatal(id, err)
	}
}

func TestFreePlanGating(t *testing.T) {
	e := newEnv(t, false)
	e.scan(t)
	a := e.a
	snap := a.Snapshot()
	if len(snap.Setups) == 0 || snap.Entitlement.Plan != "FREE" || snap.LastScan == "" || snap.TopStats != nil || snap.TopPick != nil || !snap.TopLocked {
		t.Fatalf("%+v", snap)
	}
	for _, s := range snap.Setups {
		if s.MC.TargetPct != 0 || s.MC.StopPct != 0 {
			t.Fatal("Monte Carlo leaked on Free")
		}
	}
	sym := snap.Setups[0].Ticker
	c, err := a.Calculate(sym, "zerodha", "MIS", 0)
	if err != nil || c.ScaleOut != nil || c.Verdict != nil || c.Proximity != nil || c.Indicators != nil || c.Plan.Qty < 1 || c.Ticket == "" {
		t.Fatal(c, err)
	}
	for _, call := range []error{
		func() error { _, err := a.RiskOfRuin(sym); return err }(),
		func() error { _, err := a.Search("ta"); return err }(),
		func() error { _, err := a.AddSymbol("LT"); return err }(),
		func() error { _, err := a.MTFRadar("all"); return err }(),
		func() error { _, err := a.MTFCSV("all"); return err }(),
	} {
		if !errors.Is(call, ErrProOnly) {
			t.Fatal("PRO feature open on Free:", call)
		}
	}
	if !strings.HasPrefix(a.WatchlistCSV(), "Date,Symbol") || len(a.Swing()) < 0 {
		t.Fatal("free exports")
	}
	rp, err := a.SaveReport()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(rp); len(b) == 0 || strings.Contains(string(b), "Top pick:") {
		t.Fatal("Free report must not include the top pick")
	}
}

func TestProPlan(t *testing.T) {
	e := newEnv(t, true)
	e.scan(t)
	a := e.a
	if e.h.count("scan:progress") == 0 {
		t.Fatal("no progress events")
	}
	snap := a.Snapshot()
	if snap.TopPick == nil || snap.TopLocked {
		t.Fatalf("PRO top pick withheld: %+v", snap)
	}
	if snap.TopPick.Ticker != "" && (snap.TopStats == nil || snap.TopStats.RVOL == 0) {
		t.Fatalf("PRO top pick stats missing: %+v %+v", snap.TopPick, snap.TopStats)
	}
	sym := snap.Setups[0].Ticker
	c, err := a.Calculate(sym, "zerodha", "cnc", 0)
	if err != nil || c.ScaleOut == nil || c.Verdict == nil || c.Verdict.Text == "" || c.Proximity == nil || c.Proximity.Label == "" || c.Indicators == nil || c.Indicators.MTF == "" || !strings.Contains(c.Ticket, "1x CNC") {
		t.Fatal(c, err)
	}
	if v, _ := a.Calculate(sym, "dhan", "MIS", 3); v.Plan.Qty != 3 {
		t.Fatal("explicit qty")
	}
	if v := verdict(montecarlo.Result{TargetPct: 60, StopPct: 30}, 100); !v.Positive || !strings.HasPrefix(v.Text, "POSITIVE EDGE") {
		t.Fatal(v)
	}
	if v := verdict(montecarlo.Result{TargetPct: 20, StopPct: 70}, 100); v.Positive || !strings.HasPrefix(v.Text, "CAUTION") {
		t.Fatal(v)
	}
	if _, err := a.Calculate("NOPE", "zerodha", "MIS", 1); err == nil {
		t.Fatal("unknown symbol")
	}
	if r, err := a.RiskOfRuin(sym); err != nil || r.ProbProfitPct < 0 {
		t.Fatal(r, err)
	}
	if _, err := a.RiskOfRuin("NOPE"); err == nil {
		t.Fatal("unknown symbol")
	}
	if hits, err := a.Search("tata"); err != nil || len(hits) == 0 {
		t.Fatal(hits, err)
	}
	r, err := a.AddSymbol("dixon")
	if err != nil || !r.UserAdded {
		t.Fatal(r, err)
	}
	a.AddSymbol("DIXON")
	if us := a.settings.Get().UserScripts; len(us) != 1 || us[0] != "DIXON.NS" {
		t.Fatal(us)
	}
	if _, err := a.AddSymbol(""); err == nil {
		t.Fatal("empty symbol")
	}
	if err := a.RemoveSymbol("dixon"); err != nil || len(a.settings.Get().UserScripts) != 0 {
		t.Fatal("remove")
	}
	if rows, err := a.MTFRadar("all"); err != nil || len(rows) == 0 {
		t.Fatal(rows, err)
	}
	if csv, err := a.MTFCSV("all"); err != nil || strings.Count(csv, "\n") < 2 {
		t.Fatal(csv, err)
	}
	a.scan.Add(context.Background(), "ITC", a.cfg())
	if !strings.Contains(a.WatchlistCSV(), "User Added") {
		t.Fatal("user tab")
	}
	if txt, err := a.CopyOrder(sym, "MIS", 2); err != nil || e.h.clip != txt {
		t.Fatal(txt, err)
	}
	if _, err := a.CopyOrder("NOPE", "MIS", 2); err == nil {
		t.Fatal("unknown")
	}
	e.h.clipErr = errors.New("no clipboard")
	if _, err := a.CopyOrder(sym, "MIS", 2); err == nil {
		t.Fatal("clipboard error")
	}
}

func TestJournalAndReports(t *testing.T) {
	e := newEnv(t, true)
	e.scan(t)
	a := e.a
	sym := a.Snapshot().Setups[0].Ticker
	tr, err := a.LogTrade(sym, "CNC", 5)
	if err != nil || tr.Mode != "1x CNC" || tr.Entry == 0 {
		t.Fatal(tr, err)
	}
	t2, _ := a.LogTrade(sym, "MIS", 1)
	if _, err := a.LogTrade("NOPE", "MIS", 1); err == nil {
		t.Fatal("unknown")
	}
	if len(a.Trades()) != 2 {
		t.Fatal("trades")
	}
	if err := a.CloseTrade(tr.ID); err != nil {
		t.Fatal(err)
	}
	if a.CloseTrade(12345) == nil {
		t.Fatal("unknown trade")
	}
	a.RemoveSymbol(sym)
	t3, _ := a.journal.Log(t2)
	if err := a.CloseTrade(t3.ID); err != nil {
		t.Fatal("close at entry when no price")
	}
	if err := a.DeleteTrade(t2.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearClosedTrades(); err != nil {
		t.Fatal(err)
	}
	p, err := a.SaveReport()
	if err != nil || !strings.HasSuffix(p, "_EOD_Report.html") {
		t.Fatal(p, err)
	}
	a.OpenReport(p)
	a.OpenReport("/etc/passwd")
	a.OpenReport(filepath.Join(e.dir, "reports-evil", "x.html"))
	if len(e.h.opened) != 1 {
		t.Fatal(e.h.opened)
	}
}

func TestTickBreakoutsAndAutoClose(t *testing.T) {
	e := newEnv(t, true)
	e.c.Set(time.Date(2026, 12, 21, 9, 35, 0, 0, clock.IST))
	e.scan(t)
	a := e.a
	// Paper trades with a target and stop the next ticks will cross.
	for _, s := range a.scan.Setups() {
		a.journal.Log(journalTrade(s, 0.999, 1.001))
	}
	for m := 40; m < 60*5; m += 10 {
		e.c.Set(time.Date(2026, 12, 21, 9, 0, 0, 0, clock.IST).Add(time.Duration(m) * time.Minute))
		a.Tick()
	}
	if e.h.count("tick") == 0 || e.h.count("journal:auto-closed") == 0 {
		t.Fatal(e.h.events)
	}
	if a.Snapshot().Nifty == nil {
		t.Fatal("regime not set")
	}
	if e.h.count("breakout") == 0 {
		t.Log("no breakout in this synthetic window")
	}
}

type journalT = journal.Trade

func journalTrade(s *orb.Setup, stopF, tgtF float64) journalT {
	return journalT{Ticker: s.Ticker, Qty: 1, Entry: s.LastPrice, Stop: s.LastPrice * stopF, Target: s.LastPrice * tgtF}
}

func TestQuitFlow(t *testing.T) {
	e := newEnv(t, false)
	if !e.a.BeforeClose(context.Background()) || e.h.count("app:quit-request") != 1 {
		t.Fatal("close not intercepted")
	}
	e.a.ConfirmQuit()
	if !e.h.quit || e.a.BeforeClose(context.Background()) {
		t.Fatal("confirmed quit blocked")
	}
}

func TestLoops(t *testing.T) {
	e := newEnv(t, true)
	a := e.a
	a.tickEvery, a.housekeepDur = 20*time.Millisecond, 30*time.Millisecond
	e.c.Set(time.Date(2026, 12, 21, 15, 40, 0, 0, clock.IST))
	e.scan(t)
	ctx, cancel := context.WithCancel(context.Background())
	a.Startup(ctx)
	deadline := time.Now().Add(10 * time.Second)
	for e.h.count("report:saved") == 0 || e.h.count("account") < 2 {
		if time.Now().After(deadline) {
			t.Fatal("loops did not run", e.h.events)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Report runs once per day.
	time.Sleep(80 * time.Millisecond)
	if e.h.count("report:saved") != 1 {
		t.Fatal("EOD report ran twice")
	}
	// Live polling during market hours.
	e.c.Set(time.Date(2026, 12, 22, 11, 0, 0, 0, clock.IST))
	for e.h.count("tick") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no live tick")
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.Shutdown(ctx)
	cancel()
	// EOD disabled does nothing.
	off := false
	a.SaveSettings(SettingsPatch{AutoEODReport: &off})
	a.maybeEOD()
}

func TestBuildFlags(t *testing.T) {
	old := buildinfo.APIBase
	buildinfo.APIBase = "https://example.invalid"
	defer func() { buildinfo.APIBase = old }()
	e := newEnv(t, false)
	if !e.a.Boot().Activation {
		t.Fatal("activation flag")
	}
}

func TestCheckout(t *testing.T) {
	e := newEnv(t, false)
	signed, _ := licence.Sign(licence.Pricing{Version: 5, PriceINR: 99, GSTPct: 18, CheckoutURL: "https://pay.example/x"}, e.priv)
	os.WriteFile(filepath.Join(e.dir, "pricing.json"), []byte(signed), 0o600)
	acct, _ := account.NewManager(e.dir, e.acct.PublicKey, nil, e.c.Now)
	e.a.d.Account = acct
	if err := e.a.OpenCheckout(); err != nil || e.h.opened[0] != "https://pay.example/x" {
		t.Fatal(err, e.h.opened)
	}
}
