package main

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// An inline DOM handler (el.onkeydown = ...) that returns false cancels the
// event. The login field used `e => e.key === "Enter" && doLogin()`, which
// returns false for every other key, so users could not type their email.
// Key handlers assigned as properties must use a block body.
var exprKeyHandler = regexp.MustCompile(`\.on(keydown|keypress|keyup|beforeinput)\s*=\s*(\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>\s*[^{\s]`)

func TestKeyHandlersDoNotSwallowInput(t *testing.T) {
	js, err := assets.ReadFile("frontend/dist/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(js), "\n") {
		if m := exprKeyHandler.FindString(line); m != "" {
			t.Errorf("app.js:%d: key handler with an expression body %q can return false and cancel typing; use a block body { ... }", i+1, m)
		}
	}
}

func TestLoginEmailHandlerFixed(t *testing.T) {
	js, err := assets.ReadFile("frontend/dist/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `$("lgEmail").onkeydown = e => { if (e.key === "Enter") doLogin(); };`) {
		t.Error("login email keydown handler must only act on Enter and never return false")
	}
}

func TestExprKeyHandlerPattern(t *testing.T) {
	bad := []string{
		`$("lgEmail").onkeydown = e => e.key === "Enter" && doLogin();`,
		`x.onkeypress = (e) => e.key !== "a";`,
	}
	good := []string{
		`$("lgEmail").onkeydown = e => { if (e.key === "Enter") doLogin(); };`,
		`$("addSym").onkeydown = e => {`,
		`$("searchBox").oninput = () => renderList({});`,
	}
	for _, s := range bad {
		if !exprKeyHandler.MatchString(s) {
			t.Errorf("should flag %q", s)
		}
	}
	for _, s := range good {
		if exprKeyHandler.MatchString(s) {
			t.Errorf("should not flag %q", s)
		}
	}
}

// Audit of everything else that could stop typing in the login email field:
// attributes on the input, CSS that blocks input or turns it into a window
// drag region, and global key listeners that cancel keys.
func TestLoginEmailInputEditable(t *testing.T) {
	read := func(p string) string {
		b, err := assets.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	html, css, js := read("frontend/dist/index.html"), read("frontend/dist/style.css"), read("frontend/dist/app.js")

	tag := regexp.MustCompile(`<input id="lgEmail"[^>]*>`).FindString(html)
	if tag == "" {
		t.Fatal("login email input not found")
	}
	for _, attr := range []string{"readonly", "disabled", "maxlength", "pattern", "inert"} {
		if strings.Contains(tag, attr) {
			t.Errorf("login email input has %q: %s", attr, tag)
		}
	}
	if strings.Contains(html, "inert") || strings.Contains(html, "--wails-draggable") {
		t.Error("index.html must not mark containers inert or draggable")
	}
	for _, bad := range []string{"user-select:none", "user-select: none", "app-region", "--wails-draggable"} {
		if strings.Contains(css, bad) {
			t.Errorf("style.css contains %q, which can block typing in inputs", bad)
		}
	}
	// pointer-events:none is allowed only on non-interactive layers.
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, "pointer-events:none") && !strings.HasPrefix(line, "#ohlcTip") && !strings.HasPrefix(line, ".tour{") {
			t.Errorf("unexpected pointer-events:none: %s", line)
		}
	}
	// Every preventDefault must be tied to a specific key.
	for i, line := range strings.Split(js, "\n") {
		if strings.Contains(line, "preventDefault") && !strings.Contains(line, "e.key ===") {
			t.Errorf("app.js:%d: preventDefault not tied to a specific key: %s", i+1, strings.TrimSpace(line))
		}
	}
	// The global keydown listener only reacts to Escape.
	if !strings.Contains(js, "document.addEventListener(\"keydown\", e => {\n    if (e.key !== \"Escape\") return;") {
		t.Error("global keydown listener must return early for every key except Escape")
	}
	if strings.Count(js, `addEventListener("keydown"`) != 1 || strings.Contains(js, `addEventListener("keypress"`) || strings.Contains(js, `addEventListener("beforeinput"`) {
		t.Error("unexpected extra global key listener")
	}
}

// ---- UI corrections from Nirmal (Dec 2026) ----

func readAsset(t *testing.T, p string) string {
	t.Helper()
	b, err := assets.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// jsFunc returns the source of a top-level `function name(...) {...}` in app.js.
func jsFunc(t *testing.T, js, name string) string {
	t.Helper()
	i := strings.Index(js, "\nfunction "+name+"(")
	if i < 0 {
		i = strings.Index(js, "\nasync function "+name+"(")
	}
	if i < 0 {
		t.Fatalf("function %s not found", name)
	}
	j := strings.Index(js[i+1:], "\n}\n")
	if j < 0 {
		t.Fatalf("end of %s not found", name)
	}
	return js[i+1 : i+1+j+2]
}

// jsConst returns the line declaring a top-level const.
func jsConst(t *testing.T, js, name string) string {
	t.Helper()
	for _, l := range strings.Split(js, "\n") {
		if strings.HasPrefix(l, "const "+name+" ") {
			return l
		}
	}
	t.Fatalf("const %s not found", name)
	return ""
}

func TestDropdownsAreDark(t *testing.T) {
	css := readAsset(t, "frontend/dist/style.css")
	for _, want := range []string{"select{-webkit-appearance:none;appearance:none;background:#000", "color:#fff", "fill='%23fff'", "color-scheme:dark", "select option{background:#000;color:#fff}"} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css: dropdown styling missing %q", want)
		}
	}
	html := readAsset(t, "frontend/dist/index.html")
	if !strings.Contains(html, `<select id="brkSel">`) || !strings.Contains(html, `<select id="prodSel">`) {
		t.Error("order-row dropdowns must stay plain selects so the global select style applies")
	}
}

func TestActionButtonsInTopRow(t *testing.T) {
	html := readAsset(t, "frontend/dist/index.html")
	want := `<button id="copyBtn">Copy Order</button><button id="csvBtn">Export CSV</button><button id="reportBtn">Save Report</button><button id="paperBtn" class="primary">+ Paper Trade</button>`
	if !strings.Contains(html, want) {
		t.Error("Export CSV and Save Report must sit between Copy Order and + Paper Trade")
	}
	for _, id := range []string{`id="csvBtn"`, `id="reportBtn"`} {
		if strings.Count(html, id) != 1 {
			t.Errorf("%s must appear exactly once", id)
		}
	}
}

func TestBreakoutBadgeHasProTag(t *testing.T) {
	html := readAsset(t, "frontend/dist/index.html")
	if !strings.Contains(html, `<span id="proxBadge" class="pill-lg prox" data-tour="2">—<span class="pro-tag">PRO</span>`) {
		t.Error("breakout badge needs a PRO tag (hidden on PRO by body.is-pro .pro-tag)")
	}
	if !strings.Contains(readAsset(t, "frontend/dist/style.css"), "body.is-pro .pro-tag{display:none}") {
		t.Error("PRO tags must hide on PRO")
	}
}

// Runs the strip and badge renderers from app.js in node for Free (null data
// from Go) and PRO, so the gating is checked on real output.
func TestGatingRenderersFreeAndPro(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js := readAsset(t, "frontend/dist/app.js")
	src := strings.Join([]string{
		jsConst(t, js, "esc"), jsConst(t, js, "clean"), jsConst(t, js, "sgn"), jsConst(t, js, "FUND_KEYS"),
		jsFunc(t, js, "fundBarHTML"), jsFunc(t, js, "proxView"),
		`const ind = {hist_win_pct: 47.8, hist_trades: 23, gap_pct: -0.37, gap_type: "FLAT", mtf_label: "5/5 BULL", rvol: 1.22, rsi14: 67.7, adx14: 11, mcap_str: "₹1.2T", roe_str: "18%", pe_str: "24"};`,
		`console.log(JSON.stringify({free: fundBarHTML("NSE Equity", null), pro: fundBarHTML("NSE Equity", ind),
		  pxFree: proxView("TCS.NS", null), pxPro: proxView("TCS.NS", {state: "ACTIVE", label: "BREAKOUT ACTIVE"})}));`,
	}, "\n")
	out, err := exec.Command(node, "-e", src).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var r struct {
		Free, Pro     string
		PxFree, PxPro struct{ Text, Cls string }
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !strings.Contains(r.Free, "NSE Equity") || strings.Count(r.Free, `class="pro-tag">PRO`) != 9 {
		t.Errorf("Free strip must keep the sector and lock all 9 indicators: %s", r.Free)
	}
	for _, leak := range []string{"47.8", "23", "0.37", "FLAT", "BULL", "1.22", "67.7", "18%"} {
		if strings.Contains(r.Free, leak) {
			t.Errorf("Free strip leaks %q", leak)
		}
	}
	for _, want := range []string{"60d ORB win <b>47.8%</b> (23)", "Gap <b>-0.37%</b> FLAT", "MTF <b>5/5 BULL</b>", "RVOL <b>1.22x</b>", "RSI <b>67.7</b>", "ADX <b>11</b>", "P/E <b>24</b>"} {
		if !strings.Contains(r.Pro, want) {
			t.Errorf("PRO strip missing %q: %s", want, r.Pro)
		}
	}
	if strings.Contains(r.Pro, "pro-tag") {
		t.Error("PRO strip must not show PRO badges")
	}
	if !strings.Contains(r.PxFree.Cls, "locked") || strings.Contains(r.PxFree.Text, "BREAKOUT ACTIVE") || strings.Contains(r.PxFree.Text, "TCS") {
		t.Errorf("Free breakout badge must be locked: %+v", r.PxFree)
	}
	if r.PxPro.Text != "TCS: BREAKOUT ACTIVE " || r.PxPro.Cls != "pill-lg prox active" {
		t.Errorf("PRO breakout badge: %+v", r.PxPro)
	}
}

// The strip and badge must render only from what Go sends in the calc
// (null on Free), never straight from the snapshot's setup fields.
func TestGatingUsesGoDecision(t *testing.T) {
	js := readAsset(t, "frontend/dist/app.js")
	for _, want := range []string{`fundBarHTML(d.sector, c.indicators)`, `proxView(d.ticker, c.proximity)`} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	detail := jsFunc(t, js, "renderDetail")
	for _, leak := range []string{"d.hist_win_pct", "d.rvol", "d.mtf_label", "d.rsi14", "d.adx14", "d.pe_str", "c.proximity.label"} {
		if strings.Contains(detail, leak) || strings.Contains(jsFunc(t, js, "renderCalc"), leak) {
			t.Errorf("detail panel reads %s directly; it must go through the gated calc", leak)
		}
	}
}

// ---- Follow-up: Top Conviction lock, order row, defaults ----

func TestOrderRowStructure(t *testing.T) {
	html := readAsset(t, "frontend/dist/index.html")
	want := `<div class="row order-row">
          <select id="brkSel"></select>
          <select id="prodSel"><option value="MIS" selected>5x MIS</option><option value="CNC">1x CNC</option></select>
          <label for="qty" class="muted qty-lbl">Qty</label><input id="qty" type="number" min="1" step="1" class="qty">
          <span id="fees" class="muted"></span>`
	if !strings.Contains(html, want) {
		t.Error("order row must be broker, MIS/CNC (MIS default), inline Qty label, qty input, fees, in that order")
	}
	css := readAsset(t, "frontend/dist/style.css")
	for _, w := range []string{".order-row{flex-wrap:nowrap;align-items:center", ".order-row select,.order-row .qty{height:30px", ".order-row .qty-lbl{display:inline-flex;align-items:center;height:30px;flex-direction:row"} {
		if !strings.Contains(css, w) {
			t.Errorf("style.css missing %q", w)
		}
	}
}

func TestTopPickAndDefaultsRenderers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js := readAsset(t, "frontend/dist/app.js")
	src := strings.Join([]string{
		jsFunc(t, js, "topMetaHTML"), jsFunc(t, js, "brokerDefault"), jsFunc(t, js, "topPickLocked"),
		`const B = [{id: "zerodha"}, {id: "dhan"}];`,
		`console.log(JSON.stringify({free: topMetaHTML(null, null),
		  l1: String(topPickLocked({top_pick: null, top_pick_locked: true})), l2: String(topPickLocked({top_pick: {ticker: "TCS.NS"}, top_pick_locked: false})), l3: String(topPickLocked(null)), pro: topMetaHTML({hist_win_pct: 61.5, rvol: 1.8}, 42.1), proNoMC: topMetaHTML({hist_win_pct: 61.5, rvol: 1.8}, null),
		  b1: brokerDefault(undefined, B), b2: brokerDefault("", B), b3: brokerDefault("nope", B), b4: brokerDefault("dhan", B)}));`,
	}, "\n")
	out, err := exec.Command(node, "-e", src).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var r struct{ Free, Pro, ProNoMC, B1, B2, B3, B4, L1, L2, L3 string }
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if r.Free != "" {
		t.Errorf("no per-field locks on the top pick stats any more: %s", r.Free)
	}
	if r.L1 != "true" || r.L2 != "false" || r.L3 != "true" {
		t.Errorf("topPickLocked: %+v", r)
	}
	if r.Pro != "60d win 61.5% · RVOL 1.8x · MC target 42.1%" || r.ProNoMC != "60d win 61.5% · RVOL 1.8x" {
		t.Errorf("PRO top pick: %q / %q", r.Pro, r.ProNoMC)
	}
	if r.B1 != "zerodha" || r.B2 != "zerodha" || r.B3 != "zerodha" || r.B4 != "dhan" {
		t.Errorf("broker default: %+v", r)
	}
}

func TestTopPickUsesGoDecision(t *testing.T) {
	js := readAsset(t, "frontend/dist/app.js")
	tp := jsFunc(t, js, "renderTopPick")
	if !strings.Contains(tp, "topMetaHTML(S.snap.top_pick_stats") {
		t.Error("top pick stats must come from the gated top_pick_stats")
	}
	for _, leak := range []string{"d.hist_win_pct", "d.rvol"} {
		if strings.Contains(tp, leak) {
			t.Errorf("renderTopPick reads %s directly", leak)
		}
	}
	if !strings.Contains(js, `$("brkSel").value = brokerDefault(S.boot.settings.broker, S.boot.brokers);`) {
		t.Error("broker select must default through brokerDefault")
	}
}

func TestTopMoverCardLockedOnFree(t *testing.T) {
	html := readAsset(t, "frontend/dist/index.html")
	i := strings.Index(html, `id="topPick"`)
	j := strings.Index(html, `id="sectorBar"`)
	if i < 0 || j < i {
		t.Fatal("top pick card not found")
	}
	card := html[i:j]
	for _, w := range []string{`class="tp-lock"`, `<b>#1 Top Mover</b> <span class="pro-tag">PRO</span>`, "60d win rate, RVOL, entry and 2R target. Upgrade to PRO to unlock."} {
		if !strings.Contains(card, w) {
			t.Errorf("locked card missing %q", w)
		}
	}
	css := readAsset(t, "frontend/dist/style.css")
	for _, w := range []string{".top-pick:not(.locked) .tp-lock{display:none}", ".top-pick.locked>:not(.tp-lock){display:none}", ".tp-blur{filter:blur("} {
		if !strings.Contains(css, w) {
			t.Errorf("style.css missing %q", w)
		}
	}
	js := readAsset(t, "frontend/dist/app.js")
	tp := jsFunc(t, js, "renderTopPick")
	if !strings.Contains(tp, "if (topPickLocked(S.snap))") || !strings.Contains(tp, `card.className = "top-pick locked"`) {
		t.Error("renderTopPick must lock the whole card from the Go decision")
	}
	if strings.Contains(js, "lockv\">60d win") || strings.Contains(js, `$("tpMeta").onclick`) {
		t.Error("per-field 60d win / RVOL locks must be gone")
	}
	if !strings.Contains(js, "if (topPickLocked(S.snap)) { openPro(); return; }") {
		t.Error("clicking the locked card must open the upgrade screen")
	}
}
