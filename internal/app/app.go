// Package app is the API the desktop window calls. Every exported method on
// App is bound into the page by Wails. It holds no UI code, so it is tested
// directly with a fake Host and demo data.
package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/account"
	"github.com/Artificial-Unintellegence/OrbPro/internal/alerts"
	"github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/fees"
	"github.com/Artificial-Unintellegence/OrbPro/internal/journal"
	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/montecarlo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
	"github.com/Artificial-Unintellegence/OrbPro/internal/report"
	"github.com/Artificial-Unintellegence/OrbPro/internal/scanner"
	"github.com/Artificial-Unintellegence/OrbPro/internal/sizing"
	"github.com/Artificial-Unintellegence/OrbPro/internal/telemetry"
	"github.com/Artificial-Unintellegence/OrbPro/internal/update"
)

// Disclaimer is the SEBI non-advisory notice shown in the app and reports.
const Disclaimer = "StockPro is analytical, charting and market-scanning software only. " +
	"Artificial-Unintellegence is not a SEBI-registered Investment Adviser or Research Analyst, " +
	"and nothing in StockPro is investment advice or a recommendation to buy or sell any security. " +
	"Intraday and leveraged trading carries a high risk of loss. Signals, back-tests and simulations " +
	"are based on past data and may be wrong or delayed. Make your own decisions or consult a registered adviser."

// ErrProOnly is returned when a Free user calls a PRO feature.
var ErrProOnly = errors.New("PRO feature: upgrade to unlock")

// Host is what the app needs from the desktop shell.
type Host interface {
	Emit(event string, data any)
	OpenURL(url string)
	SetClipboard(text string) error
	Quit()
}

// Deps wires an App.
type Deps struct {
	Dir      string
	Data     market.Provider
	Clock    clock.Clock
	Account  *account.Manager
	Alerts   *alerts.Dispatcher
	Host     Host
	DataName string // "yahoo" or "demo", shown in the UI

	// Updater checks for new versions; nil disables self-update.
	Updater *update.Updater
	// Install hands a downloaded installer to the OS (update.Install in main).
	Install func(path string) error
}

// App is the bound API.
type App struct {
	d        Deps
	settings *config.Store
	journal  *journal.Journal
	scan     *scanner.Scanner
	tele     *telemetry.Client

	mu       sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
	scanning bool
	nifty    *orb.Regime
	quitOK   bool
	eodRun   string
	signedIn bool

	update   *update.Available
	updating bool

	teleMu       sync.Mutex
	tickEvery    time.Duration // live quote polling (spec: 3 seconds)
	housekeepDur time.Duration // pricing, licence refresh and telemetry upload
}

// New builds the App from deps.
func New(d Deps) *App {
	a := &App{d: d}
	a.settings = config.Open(filepath.Join(d.Dir, "settings.json"))
	a.journal = journal.Load(filepath.Join(d.Dir, "paper_trades.json"), d.Clock.Now)
	a.scan = scanner.New(d.Data, d.Clock)
	a.tele = &telemetry.Client{
		Path: filepath.Join(d.Dir, "telemetry.jsonl"), Endpoint: buildinfo.TelemetryURL, Now: d.Clock.Now,
		Consent: func() bool { c := a.settings.Get().TelemetryConsent; return c != nil && *c },
		Base:    telemetry.Event{Device: d.Account.DeviceID(), Version: buildinfo.Version, OS: runtime.GOOS},
	}
	a.signedIn = d.Account.Session() != nil
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.tickEvery, a.housekeepDur = 3*time.Second, 30*time.Minute
	return a
}

// Startup starts the background loops. Wails calls it once the window exists.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.mu.Unlock()
	go a.loop(a.ctx)
	go a.housekeeping(a.ctx)
}

// Shutdown stops the loops.
func (a *App) Shutdown(context.Context) { a.cancel() }

// BeforeClose intercepts the window close: it asks the page to show the
// branded "Quit StockPro?" modal instead of closing, unless ConfirmQuit ran.
func (a *App) BeforeClose(context.Context) (prevent bool) {
	a.mu.Lock()
	ok := a.quitOK
	a.mu.Unlock()
	if ok {
		return false
	}
	a.d.Host.Emit("app:quit-request", nil)
	return true
}

// ConfirmQuit is the modal's "Quit App" button.
func (a *App) ConfirmQuit() {
	a.mu.Lock()
	a.quitOK = true
	a.mu.Unlock()
	a.d.Host.Quit()
}

func (a *App) cfg() scanner.Config {
	s := a.settings.Get()
	return scanner.Config{
		Capital: s.CapitalINR, MaxRisk: s.MaxRiskINR, TopN: s.TopN, PoolSize: s.PoolSize, MinVolume: s.MinVolume,
		MinPrice: s.MinPrice, Filters: s.Filters, Universe: s.Universe, UserScripts: s.UserScripts,
	}
}

func (a *App) ent() licence.Entitlement { return a.d.Account.Entitlement() }

func (a *App) allows(f licence.Feature) bool { return a.ent().Allows(f, a.d.Account.Pricing()) }

func (a *App) track(name string, nums map[string]float64) {
	plan := a.ent().Plan
	a.teleMu.Lock()
	defer a.teleMu.Unlock()
	a.tele.Base.Plan = plan
	_ = a.tele.Track(name, nums)
}

// ---- Boot, sign-in and plan ------------------------------------------------

// Boot is everything the page needs at launch.
type Boot struct {
	Version     string              `json:"version"`
	DataSource  string              `json:"data_source"`
	SignedIn    bool                `json:"signed_in"`
	Email       string              `json:"email"`
	Entitlement licence.Entitlement `json:"entitlement"`
	Pricing     licence.Pricing     `json:"pricing"`
	PriceLabel  string              `json:"price_label"`
	Settings    config.Settings     `json:"settings"`
	Brokers     any                 `json:"brokers"`
	Disclaimer  string              `json:"disclaimer"`
	Session     clock.Status        `json:"session"`
	Activation  bool                `json:"activation"` // online activation available in this build
}

// Boot returns launch state.
func (a *App) Boot() Boot {
	p := a.d.Account.Pricing()
	b := Boot{
		Version: buildinfo.Version, DataSource: a.d.DataName, Entitlement: a.ent(), Pricing: p, PriceLabel: p.Label(),
		Settings: a.settings.Get(), Brokers: fees.Brokers, Disclaimer: Disclaimer,
		Session: clock.SessionStatus(a.d.Clock.Now()), Activation: buildinfo.APIBase != "",
	}
	a.mu.Lock()
	b.SignedIn = a.signedIn
	a.mu.Unlock()
	if s := a.d.Account.Session(); s != nil {
		b.Email = s.Email
	}
	b.Settings.TelegramToken = maskToken(b.Settings.TelegramToken)
	return b
}

func maskToken(t string) string {
	if len(t) <= 8 {
		return t
	}
	return t[:4] + strings.Repeat("•", 6) + t[len(t)-4:]
}

// SignIn signs in with an email ("Keep me signed in" = remember).
func (a *App) SignIn(email string, remember bool) error {
	if err := a.d.Account.SignIn(email, remember); err != nil {
		return err
	}
	a.mu.Lock()
	a.signedIn = true
	a.mu.Unlock()
	a.track("sign_in", nil)
	return nil
}

// SignOut returns to the login screen.
func (a *App) SignOut() error {
	a.mu.Lock()
	a.signedIn = false
	a.mu.Unlock()
	return a.d.Account.SignOut()
}

// ApplyLicenceKey stores a pasted licence key.
func (a *App) ApplyLicenceKey(key string) (licence.Entitlement, error) {
	e, err := a.d.Account.ApplyKey(key)
	if err == nil {
		a.track("licence_applied", nil)
	}
	return e, err
}

// Activate exchanges a paid subscription for a licence on this device.
func (a *App) Activate(email, subscriptionID string) (licence.Entitlement, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.d.Account.Activate(ctx, email, subscriptionID)
}

// OpenCheckout opens the payment page from the pricing file in the browser.
func (a *App) OpenCheckout() error {
	u := a.d.Account.Pricing().CheckoutURL
	if u == "" {
		return errors.New("online checkout is not set up yet")
	}
	a.d.Host.OpenURL(u)
	return nil
}

// DeviceID is shown so a user can quote it to support for a manual licence.
func (a *App) DeviceID() string { return a.d.Account.DeviceID() }

// ---- Settings ---------------------------------------------------------------

// SettingsPatch is the subset of settings the page edits. Nil fields are unchanged.
type SettingsPatch struct {
	CapitalINR       *float64 `json:"capital_inr"`
	MaxRiskINR       *float64 `json:"max_risk_inr"`
	Broker           *string  `json:"broker"`
	Theme            *string  `json:"theme"`
	TourDone         *bool    `json:"tour_done"`
	SoundAlerts      *bool    `json:"sound_alerts"`
	AutoEODReport    *bool    `json:"auto_eod_report"`
	TelemetryConsent *bool    `json:"telemetry_consent"`
}

// SaveSettings applies a patch and returns the new settings.
func (a *App) SaveSettings(p SettingsPatch) (config.Settings, error) {
	if p.CapitalINR != nil && *p.CapitalINR <= 0 || p.MaxRiskINR != nil && *p.MaxRiskINR <= 0 {
		return a.settings.Get(), errors.New("capital and risk must be above zero")
	}
	err := a.settings.Update(func(s *config.Settings) {
		set(&s.CapitalINR, p.CapitalINR)
		set(&s.MaxRiskINR, p.MaxRiskINR)
		set(&s.Broker, p.Broker)
		set(&s.Theme, p.Theme)
		set(&s.TourDone, p.TourDone)
		set(&s.SoundAlerts, p.SoundAlerts)
		set(&s.AutoEODReport, p.AutoEODReport)
		if p.TelemetryConsent != nil {
			v := *p.TelemetryConsent
			s.TelemetryConsent = &v
		}
	})
	if p.TelemetryConsent != nil && !*p.TelemetryConsent {
		_ = a.tele.Discard()
	}
	s := a.settings.Get()
	s.TelegramToken = maskToken(s.TelegramToken)
	return s, err
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

// AlertSettings is the alerts modal form.
type AlertSettings struct {
	Desktop       bool   `json:"desktop_alerts"`
	NtfyTopic     string `json:"ntfy_topic"`
	TelegramToken string `json:"telegram_bot_token"`
	TelegramChat  string `json:"telegram_chat_id"`
}

// GetAlertSettings returns the alerts form (token unmasked: it is the user's own).
func (a *App) GetAlertSettings() AlertSettings {
	s := a.settings.Get()
	return AlertSettings{s.DesktopAlerts, s.NtfyTopic, s.TelegramToken, s.TelegramChatID}
}

// SaveAlertSettings stores the alert channels.
func (a *App) SaveAlertSettings(v AlertSettings) error {
	return a.settings.Update(func(s *config.Settings) {
		s.DesktopAlerts = v.Desktop
		s.NtfyTopic = strings.TrimSpace(v.NtfyTopic)
		s.TelegramToken = strings.TrimSpace(v.TelegramToken)
		s.TelegramChatID = strings.TrimSpace(v.TelegramChat)
	})
}

func (a *App) alertSettings() alerts.Settings {
	s := a.settings.Get()
	return alerts.Settings{Desktop: s.DesktopAlerts, NtfyTopic: s.NtfyTopic, TelegramToken: s.TelegramToken, TelegramChat: s.TelegramChatID}
}

// TestAlert sends a test alert on every channel and reports failures.
func (a *App) TestAlert() []string {
	var out []string
	for err := range a.d.Alerts.Send(a.alertSettings(), "StockPro — Test Alert", "Desktop, ntfy and Telegram alerts are working.") {
		out = append(out, err.Error())
	}
	return out
}

// DetectTelegramChat finds the chat id after the user presses Start in the bot.
func (a *App) DetectTelegramChat(token string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	return a.d.Alerts.DetectTelegramChat(ctx, token)
}

// ---- Scanning and live data ------------------------------------------------

// StartScan runs a full scan in the background; it emits "scan:progress"
// and then "scan:done". A second call while scanning is ignored.
func (a *App) StartScan() bool {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return false
	}
	a.scanning = true
	a.mu.Unlock()
	go func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
		defer cancel()
		res := a.scan.Scan(ctx, a.cfg(), func(done, total int) {
			a.d.Host.Emit("scan:progress", map[string]int{"done": done, "total": total})
		})
		// Show the Nifty regime straight away, not only once live ticks start.
		r, rerr := a.scan.Regime(ctx)
		a.mu.Lock()
		a.scanning = false
		if rerr == nil {
			a.nifty = r
		}
		a.mu.Unlock()
		a.d.Host.Emit("scan:done", map[string]int{"count": len(res)})
		a.track("scan_done", map[string]float64{"setups": float64(len(res)), "seconds": time.Since(start).Seconds()})
	}()
	return true
}

// Snapshot is the dashboard state.
type Snapshot struct {
	Setups      []*orb.Setup        `json:"setups"`
	TopPick     *orb.TopPick        `json:"top_pick"`        // nil on Free: the card is PRO
	TopLocked   bool                `json:"top_pick_locked"` // true when the plan does not include the card
	TopStats    *TopStats           `json:"top_pick_stats"`  // nil on Free
	Nifty       *orb.Regime         `json:"nifty"`
	Session     clock.Status        `json:"session"`
	Sectors     []orb.SectorStat    `json:"sectors"`
	Journal     journal.Summary     `json:"journal"`
	Entitlement licence.Entitlement `json:"entitlement"`
	Scanning    bool                `json:"scanning"`
	LastScan    string              `json:"last_scan"`
	Time        string              `json:"time"`
}

// TopStats are the indicator values on the Top Conviction card (PRO only).
type TopStats struct {
	HistWinPct float64 `json:"hist_win_pct"`
	RVOL       float64 `json:"rvol"`
}

// Snapshot returns the current dashboard. On the Free plan Monte Carlo results
// are withheld, because the verdict is a PRO feature.
func (a *App) Snapshot() Snapshot {
	setups := a.scan.Setups()
	ent := a.ent()
	if !ent.Allows(licence.FeatureMonteCarlo, a.d.Account.Pricing()) {
		for _, s := range setups {
			s.MC = montecarlo.Result{}
		}
	}
	a.mu.Lock()
	n, scanning := a.nifty, a.scanning
	a.mu.Unlock()
	now := a.d.Clock.Now()
	ls := ""
	if t := a.scan.LastScan(); !t.IsZero() {
		ls = clock.AMPM(t)
	}
	var tp *orb.TopPick
	var ts *TopStats
	locked := !ent.Allows(licence.FeatureTopPick, a.d.Account.Pricing())
	if !locked {
		t := a.scan.TopPick()
		tp = &t
	}
	if tp != nil && tp.Ticker != "" && ent.Allows(licence.FeatureIndicators, a.d.Account.Pricing()) {
		for _, s := range setups {
			if s.Ticker == tp.Ticker {
				ts = &TopStats{HistWinPct: s.HistWinPct, RVOL: s.RVOL}
				break
			}
		}
	}
	return Snapshot{
		Setups: setups, TopPick: tp, TopLocked: locked, TopStats: ts, Nifty: n, Session: clock.SessionStatus(now),
		Sectors: orb.SectorHeatmap(setups), Journal: a.journal.Summarize(a.scan.Prices()),
		Entitlement: ent, Scanning: scanning, LastScan: ls, Time: now.Format("03:04:05 PM") + " IST",
	}
}

// Tick polls quotes once (the loop calls it every 3 seconds in market hours).
func (a *App) Tick() {
	ctx, cancel := context.WithTimeout(a.ctx, 6*time.Second)
	defer cancel()
	for _, b := range a.scan.Tick(ctx) {
		a.d.Host.Emit("breakout", b)
		title := "ORB BREAKOUT: " + market.CleanSymbol(b.Ticker)
		body := fmt.Sprintf("Triggered @ ₹%.2f (2R ₹%.2f)", b.Price, b.Target)
		a.d.Alerts.Send(a.alertSettings(), title, body)
	}
	if r, err := a.scan.Regime(ctx); err == nil {
		a.mu.Lock()
		a.nifty = r
		a.mu.Unlock()
	}
	if hit, _ := a.journal.Evaluate(a.scan.Prices()); len(hit) > 0 {
		a.d.Host.Emit("journal:auto-closed", hit)
	}
	a.d.Host.Emit("tick", nil)
}

func (a *App) loop(ctx context.Context) {
	t := time.NewTicker(a.tickEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if clock.SessionStatus(a.d.Clock.Now()).MarketOpen && !a.scan.LastScan().IsZero() {
				a.Tick()
			}
			a.maybeEOD()
		}
	}
}

func (a *App) housekeeping(ctx context.Context) {
	run := func() {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		_ = a.d.Account.UpdatePricing(c)
		_, _ = a.d.Account.Refresh(c)
		a.teleMu.Lock()
		_, _ = a.tele.Flush(c)
		a.teleMu.Unlock()
		a.d.Host.Emit("account", a.ent())
		if av, err := a.CheckUpdate(); err == nil && av != nil {
			a.d.Host.Emit("update", av)
		}
	}
	run()
	t := time.NewTicker(a.housekeepDur)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func (a *App) maybeEOD() {
	if !a.settings.Get().AutoEODReport || a.scan.LastScan().IsZero() {
		return
	}
	a.mu.Lock()
	due := report.DueEOD(a.d.Clock.Now(), a.eodRun)
	if due {
		a.eodRun = clock.DateKey(a.d.Clock.Now())
	}
	a.mu.Unlock()
	if due {
		if p, err := a.SaveReport(); err == nil {
			a.d.Host.Emit("report:saved", p)
		}
	}
}

// ---- Per-setup calculations ------------------------------------------------

// Calc is the position panel for one setup.
type Calc struct {
	Plan       sizing.Plan       `json:"plan"`
	ScaleOut   *sizing.ScaleOut  `json:"scale_out"` // nil on Free
	Trail      sizing.TrailState `json:"trail"`
	Proximity  *sizing.Proximity `json:"proximity"` // nil on Free
	Ticket     string            `json:"ticket"`
	Verdict    *Verdict          `json:"verdict"`    // nil on Free
	Indicators *Indicators       `json:"indicators"` // nil on Free
}

// Indicators is the strip under the symbol name in the detail panel.
type Indicators struct {
	HistWinPct float64 `json:"hist_win_pct"`
	HistTrades int     `json:"hist_trades"`
	GapPct     float64 `json:"gap_pct"`
	GapType    string  `json:"gap_type"`
	MTF        string  `json:"mtf_label"`
	RVOL       float64 `json:"rvol"`
	RSI        float64 `json:"rsi14"`
	ADX        float64 `json:"adx14"`
	MCap       string  `json:"mcap_str"`
	ROE        string  `json:"roe_str"`
	PE         string  `json:"pe_str"`
}

// Verdict is the Monte Carlo edge verdict.
type Verdict struct {
	Positive bool    `json:"positive"`
	Text     string  `json:"text"`
	Target   float64 `json:"target_pct"`
	Stop     float64 `json:"stop_pct"`
	Open     float64 `json:"open_pct"`
}

// Calculate sizes a trade on a setup. qty <= 0 uses the risk-based default.
func (a *App) Calculate(sym, broker, product string, qty int) (Calc, error) {
	s, ok := a.scan.Get(sym)
	if !ok {
		return Calc{}, fmt.Errorf("%s is not in the watchlist", sym)
	}
	p := fees.MIS
	if strings.EqualFold(product, string(fees.CNC)) {
		p = fees.CNC
	}
	if qty <= 0 {
		qty = s.Shares5x
		if p == fees.CNC {
			qty = s.Shares1x
		}
		if qty < 1 {
			qty = 1
		}
	}
	b := fees.Broker(broker)
	c := Calc{
		Plan:   sizing.Calculate(b, p, s.Entry, s.Stop, s.Target, qty),
		Trail:  sizing.Trail(s.Status == orb.Triggered, s.LastPrice, s.Entry, s.Stop),
		Ticket: sizing.OrderTicket(s.Ticker, qty, p, s.Entry, s.Stop, s.Target),
	}
	pr := a.d.Account.Pricing()
	ent := a.ent()
	if ent.Allows(licence.FeatureScaleOut, pr) {
		so := sizing.PlanScaleOut(b, p, s.Entry, s.Stop, qty)
		c.ScaleOut = &so
	}
	if ent.Allows(licence.FeatureMonteCarlo, pr) {
		c.Verdict = verdict(s.MC, s.ORHigh)
	}
	if ent.Allows(licence.FeatureBreakout, pr) {
		px := sizing.BreakoutProximity(s.Status == orb.Triggered, s.LastPrice, s.ORHigh)
		c.Proximity = &px
	}
	if ent.Allows(licence.FeatureIndicators, pr) {
		c.Indicators = &Indicators{HistWinPct: s.HistWinPct, HistTrades: s.HistTrades, GapPct: s.GapPct, GapType: s.GapType,
			MTF: s.MTFLabel, RVOL: s.RVOL, RSI: s.RSI14, ADX: s.ADX14, MCap: s.MCapStr, ROE: s.ROEStr, PE: s.PEStr}
	}
	return c, nil
}

func verdict(mc montecarlo.Result, orHigh float64) *Verdict {
	v := &Verdict{Positive: mc.Edge(), Target: mc.TargetPct, Stop: mc.StopPct, Open: mc.OpenPct}
	if v.Positive {
		v.Text = fmt.Sprintf("POSITIVE EDGE (%.1f%% vs %.1f%% SL): Monte Carlo favours 2R continuation above ₹%.2f.", v.Target, v.Stop, orHigh)
	} else {
		v.Text = fmt.Sprintf("CAUTION (%.1f%% vs %.1f%% SL): recent 5m volatility shows elevated stop-out risk on the ₹%.2f breakout.", v.Target, v.Stop, orHigh)
	}
	return v
}

// CopyOrder copies the broker-ready order line to the clipboard.
func (a *App) CopyOrder(sym, product string, qty int) (string, error) {
	c, err := a.Calculate(sym, a.settings.Get().Broker, product, qty)
	if err != nil {
		return "", err
	}
	return c.Ticket, a.d.Host.SetClipboard(c.Ticket)
}

// RiskOfRuin simulates the strategy using a setup's 60-day win rate (PRO).
func (a *App) RiskOfRuin(sym string) (montecarlo.RiskResult, error) {
	if !a.allows(licence.FeatureMonteCarlo) {
		return montecarlo.RiskResult{}, ErrProOnly
	}
	s, ok := a.scan.Get(sym)
	if !ok {
		return montecarlo.RiskResult{}, fmt.Errorf("%s is not in the watchlist", sym)
	}
	st := a.settings.Get()
	return montecarlo.SimulateRisk(montecarlo.RiskParams{
		WinRate: s.HistWinPct / 100, RewardRisk: 2, RiskPerTrade: st.MaxRiskINR, Capital: st.CapitalINR,
		Trades: 100, Paths: 5000, RuinFraction: 0.5, Seed: 7,
	}), nil
}

// ---- Watchlist (PRO) ---------------------------------------------------------

// Search finds NSE symbols to add (PRO).
func (a *App) Search(q string) ([]market.SearchHit, error) {
	if !a.allows(licence.FeatureWatchlist) {
		return nil, ErrProOnly
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	return a.d.Data.Search(ctx, q)
}

// AddSymbol analyses and pins a user symbol (PRO).
func (a *App) AddSymbol(sym string) (*orb.Setup, error) {
	if !a.allows(licence.FeatureWatchlist) {
		return nil, ErrProOnly
	}
	if market.NormalizeSymbol(sym) == "" {
		return nil, errors.New("enter an NSE symbol")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	r := a.scan.Add(ctx, sym, a.cfg())
	if r == nil {
		return nil, fmt.Errorf("no NSE data for %s", market.NormalizeSymbol(sym))
	}
	err := a.settings.Update(func(s *config.Settings) {
		for _, u := range s.UserScripts {
			if u == r.Ticker {
				return
			}
		}
		s.UserScripts = append(s.UserScripts, r.Ticker)
	})
	a.track("symbol_added", nil)
	return r, err
}

// RemoveSymbol unpins a user symbol.
func (a *App) RemoveSymbol(sym string) error {
	sym = market.NormalizeSymbol(sym)
	a.scan.Remove(sym)
	return a.settings.Update(func(s *config.Settings) {
		out := s.UserScripts[:0]
		for _, u := range s.UserScripts {
			if u != sym {
				out = append(out, u)
			}
		}
		s.UserScripts = out
	})
}

// ---- Swing, MTF radar, exports ----------------------------------------------

// Swing runs the 1x CNC swing scanner (Free).
func (a *App) Swing() []*orb.SwingSetup {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	a.track("swing_scan", nil)
	return a.scan.Swing(ctx, a.cfg())
}

// MTFRadar returns the Gap & MTF radar rows (PRO).
func (a *App) MTFRadar(filter string) ([]*orb.Setup, error) {
	if !a.allows(licence.FeatureMTFRadar) {
		return nil, ErrProOnly
	}
	return orb.MTFRadar(a.scan.Setups(), orb.MTFFilter(filter)), nil
}

// MTFCSV exports the radar as CSV (PRO).
func (a *App) MTFCSV(filter string) (string, error) {
	rows, err := a.MTFRadar(filter)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("Symbol,GapPct,GapType,RVOL,AboveVWAP,ADX14,5mEMA,15mEMA,1hTrend,44DMA,RSI14,Confluence\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%s,%.2f,%s,%.2f,%t,%.1f,%t,%t,%t,%t,%.1f,%s\n", market.CleanSymbol(r.Ticker), r.GapPct, r.GapType,
			r.RVOL, r.AboveVWAP, r.ADX14, r.EMABullish, r.MTF15m, r.MTF1h, r.MA44Bull, r.RSI14, r.MTFLabel)
	}
	return b.String(), nil
}

// WatchlistCSV exports the screener (Free).
func (a *App) WatchlistCSV() string {
	var b strings.Builder
	b.WriteString("Date,Symbol,Tab,Status,Trigger_Time,Live_INR,Prev_Pct,Today_Pct,RVOL,RSI_14,DMA_20,OR_High,OR_Low,Entry,Stop,Target_2R,MIS_5x_Qty,MCap,ROE,Score\n")
	for _, r := range a.scan.Setups() {
		tab := "Auto Screened"
		if r.UserAdded {
			tab = "User Added"
		}
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%.2f,%.2f,%.2f,%.2f,%.1f,%.2f,%.2f,%.2f,%.2f,%.2f,%.2f,%d,\"%s\",%s,%.2f\n",
			r.SessionDate, market.CleanSymbol(r.Ticker), tab, r.Status, r.TriggerTime, r.LastPrice, r.PrevChgPct, r.ChgPct,
			r.RVOL, r.RSI14, r.DMA20, r.ORHigh, r.ORLow, r.Entry, r.Stop, r.Target, r.Shares5x, r.MCapStr, r.ROEStr, r.Score)
	}
	return b.String()
}

// ---- Journal -------------------------------------------------------------

// Trades lists the paper trades.
func (a *App) Trades() []journal.Trade { return a.journal.List() }

// LogTrade opens a paper trade on a setup at its live price.
func (a *App) LogTrade(sym, product string, qty int) (journal.Trade, error) {
	s, ok := a.scan.Get(sym)
	if !ok {
		return journal.Trade{}, fmt.Errorf("%s is not in the watchlist", sym)
	}
	mode := "5x MIS"
	if strings.EqualFold(product, string(fees.CNC)) {
		mode = "1x CNC"
	}
	entry := s.LastPrice
	if entry == 0 {
		entry = s.Entry
	}
	t, err := a.journal.Log(journal.Trade{Ticker: s.Ticker, Qty: qty, Mode: mode, Entry: entry, Stop: s.Stop, Target: s.Target})
	a.track("paper_trade", nil)
	return t, err
}

// CloseTrade exits an open paper trade at the live price.
func (a *App) CloseTrade(id int64) error {
	for _, t := range a.journal.List() {
		if t.ID == id {
			px, ok := a.scan.Prices()[t.Ticker]
			if !ok {
				px = t.Entry
			}
			return a.journal.Close(id, px)
		}
	}
	return journal.ErrNotFound
}

// DeleteTrade removes a journal row.
func (a *App) DeleteTrade(id int64) error { return a.journal.Delete(id) }

// ClearClosedTrades removes closed rows.
func (a *App) ClearClosedTrades() error { return a.journal.ClearClosed() }

// ---- Reports ---------------------------------------------------------------

// SaveReport writes today's HTML report into the reports folder and returns its path.
func (a *App) SaveReport() (string, error) {
	a.mu.Lock()
	n := a.nifty
	a.mu.Unlock()
	var tp orb.TopPick // the top pick is PRO; Free reports leave it out
	if a.ent().Allows(licence.FeatureTopPick, a.d.Account.Pricing()) {
		tp = a.scan.TopPick()
	}
	return report.Save(filepath.Join(a.d.Dir, "reports"), report.Data{
		Generated: a.d.Clock.Now(), Nifty: n, TopPick: tp, Setups: a.scan.Setups(),
		Trades: a.journal.List(), Summary: a.journal.Summarize(a.scan.Prices()), Disclaimer: Disclaimer,
	})
}

// OpenReport opens a saved report in the browser.
func (a *App) OpenReport(path string) {
	if strings.HasPrefix(filepath.Clean(path), filepath.Join(a.d.Dir, "reports")+string(filepath.Separator)) {
		a.d.Host.OpenURL("file://" + filepath.ToSlash(path))
	}
}

// CheckUpdate asks the update server for a newer version. It returns nil when
// this version is current or self-update is not configured in this build.
func (a *App) CheckUpdate() (*update.Available, error) {
	if a.d.Updater == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	av, err := a.d.Updater.Check(ctx)
	if errors.Is(err, update.ErrNotConfigured) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.update = av
	a.mu.Unlock()
	return av, nil
}

// ApplyUpdate downloads the offered update, verifies it, starts the installer
// and quits StockPro. Progress is sent as "update:status" events.
func (a *App) ApplyUpdate() error {
	a.mu.Lock()
	av, busy := a.update, a.updating
	if av == nil || busy || a.d.Updater == nil || a.d.Install == nil {
		a.mu.Unlock()
		if busy {
			return errors.New("an update is already in progress")
		}
		return errors.New("no update available")
	}
	a.updating = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.updating = false; a.mu.Unlock() }()

	a.d.Host.Emit("update:status", "Downloading StockPro "+av.Version+"…")
	path, err := a.d.Updater.Download(a.ctx, av)
	if err != nil {
		return err
	}
	a.d.Host.Emit("update:status", "Installing…")
	if err := a.d.Install(path); err != nil {
		return err
	}
	a.track("update_applied", nil)
	a.ConfirmQuit()
	return nil
}
