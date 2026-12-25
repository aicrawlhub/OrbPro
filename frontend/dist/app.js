// StockPro UI. All data and every Free/PRO decision come from the Go side
// (window.go.app.App); this file only renders and forwards clicks.
"use strict";

const API = () => window.go.app.App;
const on = (ev, fn) => window.runtime.EventsOn(ev, fn);
const $ = id => document.getElementById(id);
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const clean = s => String(s || "").replace(/\.(NS|BO)$/, "");
const inr = (v, d = 2) => "₹" + Number(v || 0).toLocaleString("en-IN", { minimumFractionDigits: d, maximumFractionDigits: d });
const sgn = v => (v >= 0 ? "+" : "") + Number(v).toFixed(2) + "%";

const S = { boot: null, snap: null, cur: null, filter: "ALL", sector: "ALL", alerts: false, prev: {}, isPro: false, mtf: "all", acIdx: -1, ac: [], announced: {} };

function toast(html, err = false) {
  const t = document.createElement("div");
  t.className = "toast" + (err ? " err" : "");
  t.innerHTML = html;
  $("toastBox").appendChild(t);
  setTimeout(() => t.remove(), 6500);
}
const fail = e => toast(esc(e && e.message ? e.message : e), true);
const show = id => $(id).classList.remove("hidden");
const hide = id => $(id).classList.add("hidden");

// Two-tone synthesized chime: no audio files.
function chime() {
  try {
    const ctx = new (window.AudioContext || window.webkitAudioContext)();
    [[880, 0], [1320, 0.16]].forEach(([f, t]) => {
      const o = ctx.createOscillator(), g = ctx.createGain();
      o.type = "triangle"; o.frequency.value = f;
      g.gain.setValueAtTime(0.18, ctx.currentTime + t);
      g.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + t + 0.3);
      o.connect(g); g.connect(ctx.destination); o.start(ctx.currentTime + t); o.stop(ctx.currentTime + t + 0.32);
    });
  } catch (e) { /* audio unavailable */ }
}

// ---------- boot, login, plan ----------
async function boot() {
  S.boot = await API().Boot();
  setTheme(S.boot.settings.theme || "dark", false);
  $("lgDisclaimer").textContent = S.boot.disclaimer;
  $("footDisclaimer").textContent = S.boot.disclaimer;
  if (S.boot.data_source === "demo") show("dataTag");
  $("brkSel").innerHTML = S.boot.brokers.map(b => `<option value="${esc(b.id)}">${esc(b.name)}</option>`).join("");
  $("brkSel").value = brokerDefault(S.boot.settings.broker, S.boot.brokers);
  applyPlan(S.boot.entitlement);
  if (!S.boot.signed_in) { hide("splash"); show("login"); $("lgEmail").focus(); return; }
  startDesk();
}

async function doLogin() {
  try {
    await API().SignIn($("lgEmail").value, $("lgRemember").checked);
    hide("login"); show("splash"); startDesk();
  } catch (e) { $("lgErr").textContent = String(e); show("lgErr"); }
}

function startDesk() {
  $("splashMsg").textContent = "Discovering high-volume NSE equities…";
  API().StartScan();
}

function applyPlan(ent) {
  S.isPro = ent && ent.plan === "PRO";
  document.body.classList.toggle("is-pro", S.isPro);
  const b = $("planBtn");
  b.textContent = S.isPro ? (ent.in_grace ? "PRO (offline grace)" : "PRO") : "FREE · Upgrade";
  b.classList.toggle("pro", S.isPro);
}

function openPro() {
  $("proPrice").textContent = S.boot.price_label;
  $("proCheckout").disabled = !S.boot.pricing.checkout_url;
  $("proCheckout").textContent = S.boot.pricing.checkout_url ? "Subscribe" : "Subscribe (coming soon)";
  $("proActivateBox").classList.toggle("hidden", !S.boot.activation);
  API().DeviceID().then(d => $("pDevice").textContent = d);
  $("proMsg").textContent = S.isPro ? "PRO is active on this device." : "";
  show("proModal");
}
const proGate = e => { if (String(e).includes("PRO feature")) { openPro(); return true; } return false; };

// ---------- live data ----------
async function refresh() {
  const snap = await API().Snapshot();
  const prev = {};
  (S.snap ? S.snap.setups : []).forEach(s => prev[s.ticker] = s.last_price);
  S.snap = snap;
  applyPlan(snap.entitlement);
  if (snap.setups.length && (!S.cur || !snap.setups.find(s => s.ticker === S.cur))) S.cur = snap.setups[0].ticker;
  // Breakout alerts (chime + toast) for newly triggered rows.
  snap.setups.forEach(s => {
    if (s.status === "TRIGGERED" && S.snap && prev[s.ticker] !== undefined && !S.announced[s.ticker + s.session_date]) {
      S.announced[s.ticker + s.session_date] = true;
    }
  });
  renderHeader(); renderTopPick(); renderSectors(); renderList(prev); await renderDetail();
}

function renderHeader() {
  const s = S.snap;
  $("istPill").textContent = s.session.label;
  $("istPill").style.color = { "PRE-OPEN": "var(--amber)", "ORB FORMING": "var(--cyan)", "LIVE": "var(--green)" }[s.session.phase] || "var(--muted)";
  const n = s.nifty;
  const np = $("niftyPill");
  if (n) {
    np.textContent = `NIFTY ${n.price.toLocaleString("en-IN")} (${sgn(n.chg_pct)}) · ${n.regime}`;
    np.style.color = n.regime === "BULLISH" ? "var(--green)" : n.regime === "BEARISH" ? "var(--red)" : "var(--amber)";
  }
  const trig = s.setups.filter(x => x.status === "TRIGGERED").length, gain = s.setups.filter(x => x.chg_pct > 0).length;
  $("topStats").textContent = `${s.setups.length} stocks · ${trig} triggered · ${gain} gainers`;
  $("tickTime").textContent = s.time;
  const j = s.journal;
  $("journalBtn").textContent = `Journal (${j.open} open · ${j.net_pnl >= 0 ? "+" : "-"}${inr(Math.abs(j.net_pnl), 0)})`;
}

// Top Conviction stats (only rendered when the card is unlocked).
function topMetaHTML(st, mcTarget) {
  if (!st) return "";
  return `60d win ${st.hist_win_pct}% · RVOL ${st.rvol}x` + (mcTarget != null ? ` · MC target ${mcTarget}%` : "");
}

// The #1 Top Mover card is PRO. On Free the Go side sends top_pick = null and
// top_pick_locked = true, so there is no symbol, price, gates, entry or target.
function topPickLocked(snap) {
  return !snap || !snap.top_pick || !!snap.top_pick_locked;
}

// Broker select value: the saved broker if it is one we list, else Zerodha.
function brokerDefault(saved, brokers) {
  return brokers.some(b => b.id === saved) ? saved : "zerodha";
}

function renderTopPick() {
  const tp = S.snap.top_pick, card = $("topPick");
  if (topPickLocked(S.snap)) {
    card.className = "top-pick locked";
    for (const id of ["tpSym", "tpGates", "tpMeta", "tpPx", "tpTgt"]) $(id).textContent = "";
    return;
  }
  card.className = "top-pick " + (tp.tier || "").toLowerCase();
  $("tpBadge").textContent = tp.label;
  if (!tp.ticker) { $("tpSym").textContent = "Stand aside / wait"; $("tpGates").textContent = ""; $("tpMeta").textContent = "No green setups right now."; $("tpPx").textContent = ""; $("tpTgt").textContent = ""; return; }
  const d = S.snap.setups.find(x => x.ticker === tp.ticker) || {};
  $("tpSym").textContent = clean(tp.ticker);
  $("tpGates").textContent = `${tp.gates}/7 gates`;
  $("tpMeta").innerHTML = topMetaHTML(S.snap.top_pick_stats, S.isPro ? d.mc.tm_target_pct : null);
  $("tpPx").textContent = `${inr(d.last_price)} (${sgn(d.chg_pct)})`;
  $("tpTgt").textContent = `Entry ${inr(d.entry)} → 2R ${inr(d.target)}`;
}

function sectorOf(s) { let n = (s.sector || "NSE Equity").replace("NSE Equity", "Broad Market"); if (n.length > 16) n = n.split(" ")[0]; return n; }

function renderSectors() {
  const all = `<button class="${S.sector === "ALL" ? "on" : ""}" data-sector="ALL">All sectors</button>`;
  $("sectorBar").innerHTML = all + S.snap.sectors.map(x =>
    `<button class="${S.sector === x.sector ? "on" : ""}" data-sector="${esc(x.sector)}">${esc(x.sector)} <span class="${x.avg_chg >= 0 ? "up" : "dn"}">${sgn(x.avg_chg)}</span> <span class="muted">(${x.triggered}/${x.count})</span></button>`).join("");
}

function renderList(prev) {
  const q = $("searchBox").value.trim().toUpperCase();
  const rows = S.snap.setups.filter(d => {
    if (S.filter === "TRIG" && d.status !== "TRIGGERED") return false;
    if (S.filter === "GAIN" && d.chg_pct <= 0) return false;
    if (S.filter === "USER" && !d.user_added) return false;
    if (S.filter !== "USER" && d.user_added) return false;
    if (S.sector !== "ALL" && sectorOf(d) !== S.sector) return false;
    return !q || d.ticker.includes(q);
  });
  $("wbody").innerHTML = rows.map(d => {
    const p = prev[d.ticker], fl = p === undefined ? "" : d.last_price > p ? "flash-up" : d.last_price < p ? "flash-dn" : "";
    const badge = d.status === "TRIGGERED" ? `<span class="badge trig">TRIG ${esc(d.trigger_time)}</span>` : `<span class="badge wait">WAIT</span>`;
    const x = d.user_added ? `<span class="x" data-remove="${esc(d.ticker)}" title="Remove">×</span>` : "";
    return `<tr class="wrow ${d.ticker === S.cur ? "active" : ""} ${fl}" data-sym="${esc(d.ticker)}"><td><b>${esc(clean(d.ticker))}</b></td><td>${inr(d.last_price)}</td>
      <td class="${d.prev_chg_pct >= 0 ? "up" : "dn"}">${sgn(d.prev_chg_pct)}</td><td class="${d.chg_pct >= 0 ? "up" : "dn"}">${sgn(d.chg_pct)}</td><td>${badge}</td><td class="r up">${inr(d.target)}${x}</td></tr>`;
  }).join("") || `<tr><td colspan="6" class="muted" style="padding:16px;text-align:center">No stocks in this view.</td></tr>`;
}

// Indicator strip under the symbol name. The Go side sends c.indicators only on
// PRO (null on Free), so Free shows a PRO badge in place of every value.
const FUND_KEYS = ["60d ORB win", "Gap", "MTF", "RVOL", "RSI", "ADX", "MCap", "ROE", "P/E"];
function fundBarHTML(sector, ind) {
  const head = `<span><b>${esc(sector)}</b></span>`;
  if (!ind) return head + FUND_KEYS.map(k => `<span class="lockv">${k} <span class="pro-tag">PRO</span></span>`).join("");
  return head + `<span>60d ORB win <b>${ind.hist_win_pct}%</b> (${ind.hist_trades})</span><span>Gap <b>${sgn(ind.gap_pct)}</b> ${esc(ind.gap_type)}</span>
    <span>MTF <b>${esc(ind.mtf_label)}</b></span><span>RVOL <b>${Number(ind.rvol).toFixed(2)}x</b></span><span>RSI <b>${ind.rsi14}</b></span><span>ADX <b>${ind.adx14}</b></span>
    <span>MCap <b>${esc(ind.mcap_str)}</b></span><span>ROE <b>${esc(ind.roe_str)}</b></span><span>P/E <b>${esc(ind.pe_str)}</b></span>`;
}

// Top-bar breakout badge. c.proximity is null on Free: show it locked.
function proxView(ticker, px) {
  if (!px) return { text: "Breakout proximity ", cls: "pill-lg prox locked" };
  return { text: `${clean(ticker)}: ${px.label} `, cls: "pill-lg prox " + String(px.state).toLowerCase() };
}

async function renderDetail() {
  const d = S.snap.setups.find(x => x.ticker === S.cur);
  if (!d) return;
  $("hdr").innerHTML = `${esc(clean(d.ticker))} <span class="muted" style="font-size:13px">${inr(d.last_price)}</span>`;
  $("subhdr").textContent = `${d.session_date} · 15m ORB ${inr(d.or_low)} – ${inr(d.or_high)} · ${d.status}${d.status === "TRIGGERED" ? " " + d.trigger_time : ""}`;
  $("fundBar").innerHTML = `<span><b>${esc(d.sector)}</b></span>`; // indicators arrive with the calc below
  $("pEntry").textContent = inr(d.entry); $("pStop").textContent = inr(d.stop); $("pTarget").textContent = inr(d.target); $("pRisk").textContent = inr(d.risk_per_share);
  $("t3r").textContent = inr(d.target_3r);
  const span = d.target - d.stop, pos = v => Math.max(0, Math.min(100, (v - d.stop) / span * 100)) + "%";
  $("rrPin").style.left = pos(d.last_price); $("rrEntry").style.left = pos(d.entry); $("rr1R").style.left = pos(d.entry + d.risk_per_share);
  $("livePos").textContent = `Live ${inr(d.last_price)}`;
  drawChart(d);
  await renderCalc(d);
}

async function renderCalc(d) {
  const prod = $("prodSel").value;
  let qty = parseInt($("qty").value, 10);
  if (!(qty > 0) || $("qty").dataset.sym !== d.ticker + prod) { qty = 0; }
  let c;
  try { c = await API().Calculate(d.ticker, $("brkSel").value, prod, qty); } catch (e) { return fail(e); }
  $("qty").value = c.plan.qty; $("qty").dataset.sym = d.ticker + prod;
  $("capLbl").textContent = prod === "MIS" ? "Margin (5x MIS)" : "Capital (1x CNC)";
  $("cap").textContent = inr(c.plan.margin, 0); $("exposure").textContent = `Exposure ${inr(c.plan.exposure, 0)}`;
  $("gross").textContent = "+" + inr(c.plan.gross_profit, 0); $("maxLoss").textContent = `Max SL -${inr(c.plan.max_loss, 0)}`;
  $("net").textContent = (c.plan.net_profit >= 0 ? "+" : "-") + inr(Math.abs(c.plan.net_profit), 0); $("net").className = c.plan.net_profit >= 0 ? "up" : "dn";
  $("fees").textContent = `Fees & taxes ${inr(c.plan.charges.total)}`;
  const tb = $("trailBadge"); tb.textContent = c.trail.label; tb.className = "trail " + c.trail.stage;
  if ((c.trail.stage === "BREAKEVEN" || c.trail.stage === "LOCK_1R") && !S.announced[d.ticker + c.trail.stage] && S.alerts) { S.announced[d.ticker + c.trail.stage] = true; chime(); }
  $("fundBar").innerHTML = fundBarHTML(d.sector, c.indicators);
  const px = $("proxBadge"), pv = proxView(d.ticker, c.proximity); px.firstChild.textContent = pv.text; px.className = pv.cls;
  const so = $("scaleOut"), v = $("verdict");
  if (c.scale_out) {
    const x = c.scale_out; so.className = "locked-box";
    $("soText").textContent = `Sell ${x.first_qty} @ ${inr(x.first_price)} (+${inr(x.first_gain, 0)}) → ${x.second_qty} @ ${inr(x.second_price)} (+${inr(x.second_gain, 0)}) · Blended net ${inr(x.net, 0)}`;
  } else { so.className = "locked-box locked"; $("soText").innerHTML = `Locked <span class="pro-tag">PRO</span>`; }
  if (c.verdict) {
    v.className = "locked-box " + (c.verdict.positive ? "pass" : "block"); v.textContent = c.verdict.text;
    setMC(c.verdict.target_pct, c.verdict.stop_pct, c.verdict.open_pct);
  } else { v.className = "locked-box locked"; v.innerHTML = `<b>5,000-run Monte Carlo edge verdict:</b> locked on the Free plan <span class="pro-tag">PRO</span>`; setMC(0, 0, 0); }
}

function setMC(t, s, o) {
  const set = (id, v, lbl) => { const el = $(id); el.style.width = v + "%"; el.textContent = v >= 12 ? `${lbl} ${v}%` : ""; };
  set("mcT", t, "2R"); set("mcS", s, "SL"); set("mcO", o, "Open");
}

// ---------- chart ----------
function drawChart(d) {
  const cv = $("chart"); if (!d || !d.bars || !d.bars.length) return;
  const ctx = cv.getContext("2d"), dpr = Math.max(window.devicePixelRatio || 1, 2), r = cv.getBoundingClientRect();
  const W = Math.max(300, Math.round(r.width)), H = Math.max(160, Math.round(r.height));
  if (cv.width !== W * dpr || cv.height !== H * dpr) { cv.width = W * dpr; cv.height = H * dpr; }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0); ctx.clearRect(0, 0, W, H);
  const bars = d.bars, light = document.body.classList.contains("light");
  let lo = Math.min(d.stop, ...bars.map(b => b.l)), hi = Math.max(d.target, ...bars.map(b => b.h));
  const pad = (hi - lo) * 0.08 || 1; lo -= pad; hi += pad;
  const volH = 34, top = 10, bot = H - volH - 8;
  const y = p => Math.round(bot - (p - lo) / (hi - lo) * (bot - top)) + 0.5;
  [[d.target, "#22c55e"], [d.entry, "#38bdf8"], [d.stop, "#ef4444"]].forEach(([p, c]) => {
    ctx.save(); ctx.strokeStyle = c; ctx.setLineDash([5, 4]); ctx.beginPath(); ctx.moveTo(0, y(p)); ctx.lineTo(W, y(p)); ctx.stroke(); ctx.restore();
  });
  const step = (W - 20) / Math.max(bars.length, 30), cw = Math.max(3, step * 0.62), maxV = Math.max(...bars.map(b => b.v), 1);
  let pv = 0, vv = 0;
  const vw = bars.map(b => { const v = b.v || 1; pv += (b.h + b.l + b.c) / 3 * v; vv += v; return pv / vv; });
  bars.forEach((b, i) => {
    const x = 10 + i * step + step / 2, up = b.c >= b.o, col = up ? (light ? "#059669" : "#22c55e") : (light ? "#dc2626" : "#ef4444");
    ctx.globalAlpha = 0.35; ctx.fillStyle = col; const vh = b.v / maxV * volH; ctx.fillRect(x - cw / 2, H - vh - 2, cw, vh); ctx.globalAlpha = 1;
    ctx.strokeStyle = col; ctx.beginPath(); ctx.moveTo(x, y(b.h)); ctx.lineTo(x, y(b.l)); ctx.stroke();
    const y1 = y(Math.max(b.o, b.c)), y2 = y(Math.min(b.o, b.c)); ctx.fillRect(x - cw / 2, y1, cw, Math.max(1.5, y2 - y1));
  });
  ctx.strokeStyle = "#f59e0b"; ctx.lineWidth = 1.5; ctx.beginPath();
  vw.forEach((v, i) => { const x = 10 + i * step + step / 2; i ? ctx.lineTo(x, y(v)) : ctx.moveTo(x, y(v)); }); ctx.stroke(); ctx.lineWidth = 1;
  cv.onmousemove = e => {
    const rr = cv.getBoundingClientRect(), mx = (e.clientX - rr.left) / rr.width * W;
    const i = Math.max(0, Math.min(bars.length - 1, Math.floor((mx - 10) / step))), b = bars[i];
    $("ohlcTip").textContent = `${b.time} | O ${b.o} H ${b.h} L ${b.l} C ${b.c} | Vol ${Number(b.v).toLocaleString("en-IN")} | VWAP ${vw[i].toFixed(2)}`;
  };
  $("ohlcTip").textContent = "Hover the chart for OHLC, volume and VWAP";
}

// ---------- actions ----------
async function addSymbol(sym) {
  try { const r = await API().AddSymbol(sym); $("addSym").value = ""; hideAc(); S.cur = r.ticker; setFilter("USER"); await refresh(); }
  catch (e) { if (!proGate(e)) fail(e); }
}
function hideAc() { $("acMenu").style.display = "none"; S.ac = []; S.acIdx = -1; }
function renderAc() {
  const m = $("acMenu");
  if (!S.ac.length) return hideAc();
  m.innerHTML = S.ac.map((h, i) => `<div class="ac-item ${i === S.acIdx ? "sel" : ""}" data-pick="${esc(h.symbol)}"><b>${esc(clean(h.symbol))}</b><span class="muted">${esc(h.name)}</span></div>`).join("");
  m.style.display = "block";
}
let acTimer = null;
function onAddInput() {
  const q = $("addSym").value.trim(); clearTimeout(acTimer);
  if (q.length < 2) return hideAc();
  acTimer = setTimeout(async () => {
    try { S.ac = await API().Search(q) || []; S.acIdx = S.ac.length ? 0 : -1; renderAc(); } catch (e) { hideAc(); if (!proGate(e)) fail(e); }
  }, 220);
}

function setFilter(f) {
  if (f === "USER" && !S.isPro) return openPro();
  S.filter = f;
  document.querySelectorAll("[data-filter]").forEach(b => b.classList.toggle("on", b.dataset.filter === f));
  renderList({});
}

async function openSwing() {
  show("swingModal"); $("swingSub").textContent = "Scanning one year of daily charts…"; $("swingBody").innerHTML = "";
  const list = await API().Swing() || [];
  $("swingSub").textContent = `${list.length} positional setups above the 20/50-DMA near a 20-day high.`;
  $("swingBody").innerHTML = list.map(s => `<tr><td><b>${esc(clean(s.ticker))}</b></td><td class="r">${inr(s.price)}</td><td class="r ${s.chg_pct >= 0 ? "up" : "dn"}">${sgn(s.chg_pct)}</td>
    <td class="r">${inr(s.dma20)} / ${inr(s.dma50)}</td><td class="r">${s.rvol}x</td><td class="r">${inr(s.entry)}</td><td class="r dn">${inr(s.stop)}</td><td class="r up">${inr(s.target)}</td><td class="r">${s.qty}</td></tr>`).join("")
    || `<tr><td colspan="9" class="muted" style="text-align:center;padding:16px">No swing breakouts right now.</td></tr>`;
}

async function openMTF(f) {
  try {
    S.mtf = f || S.mtf;
    const rows = await API().MTFRadar(S.mtf) || [];
    document.querySelectorAll("[data-mtf]").forEach(b => b.classList.toggle("on", b.dataset.mtf === S.mtf));
    $("mtfSub").textContent = `${rows.length} setups ranked by multi-timeframe confluence and gap.`;
    const ok = v => v ? "✅" : "❌";
    $("mtfBody").innerHTML = rows.map(r => `<tr><td><b>${esc(clean(r.ticker))}</b></td><td class="r ${r.gap_pct >= 0 ? "up" : "dn"}">${sgn(r.gap_pct)} ${esc(r.gap_type)}</td><td class="r">${r.rvol.toFixed(2)}x</td>
      <td>${ok(r.above_vwap)}</td><td class="r">${r.adx14.toFixed(1)}</td><td>${ok(r.ema_bullish)}</td><td>${ok(r.mtf_15m)}</td><td>${ok(r.mtf_1h)}</td><td>${ok(r.ma44_bull)}</td><td class="r">${r.rsi14}</td>
      <td><b>${esc(r.mtf_label)}</b></td><td><button data-chart="${esc(r.ticker)}">Chart</button></td></tr>`).join("");
    show("mtfModal");
  } catch (e) { if (!proGate(e)) fail(e); }
}

function download(name, text, type = "text/csv") {
  const a = document.createElement("a"); a.href = URL.createObjectURL(new Blob([text], { type })); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

async function openJournal() {
  const trades = await API().Trades() || [];
  const prices = {}; S.snap.setups.forEach(s => prices[s.ticker] = s.last_price);
  $("jBody").innerHTML = trades.map(t => {
    const live = t.status === "OPEN" ? (prices[t.ticker] ?? t.entry) : t.exit;
    const pnl = t.status === "OPEN" ? (live - t.entry) * t.qty : t.net_pnl;
    const st = t.status === "OPEN" ? `<button data-close-trade="${t.id}">Close @ live</button>` : `<b class="${t.status === "TARGET HIT" ? "up" : t.status === "SL HIT" ? "dn" : ""}">${esc(t.status)}</b>`;
    return `<tr><td class="muted">${esc(t.time)}</td><td><b>${esc(clean(t.ticker))}</b></td><td class="r">${t.qty} <span class="muted">(${esc(t.mode)})</span></td><td class="r">${inr(t.entry)}</td>
      <td class="r muted">${inr(t.stop)} / ${inr(t.target)}</td><td class="r">${inr(live)}</td><td class="r ${pnl >= 0 ? "up" : "dn"}">${pnl >= 0 ? "+" : ""}${inr(pnl)}</td><td>${st}</td>
      <td><span class="x" data-del-trade="${t.id}" title="Delete row">×</span></td></tr>`;
  }).join("") || `<tr><td colspan="9" class="muted" style="text-align:center;padding:16px">No paper trades yet. Use “+ Paper Trade” on any setup.</td></tr>`;
  const j = S.snap.journal;
  $("jSummary").innerHTML = `Open <b>${j.open}</b> · Closed <b>${j.closed}</b> · Win rate <b>${j.win_rate_pct}%</b> · Net P&amp;L <b class="${j.net_pnl >= 0 ? "up" : "dn"}">${inr(j.net_pnl)}</b> (after estimated charges)`;
  show("journalModal");
}

async function openAlerts() {
  const a = await API().GetAlertSettings();
  $("aDesk").checked = a.desktop_alerts; $("aNtfy").value = a.ntfy_topic; $("aTgTok").value = a.telegram_bot_token; $("aTgCid").value = a.telegram_chat_id;
  $("aSound").checked = S.boot.settings.sound_alerts; $("aMsg").textContent = "";
  hide("setModal"); show("alertsModal");
}
const alertForm = () => ({ desktop_alerts: $("aDesk").checked, ntfy_topic: $("aNtfy").value, telegram_bot_token: $("aTgTok").value, telegram_chat_id: $("aTgCid").value });

function setTheme(mode, save = true) {
  document.body.classList.toggle("light", mode === "light");
  $("darkPill").classList.toggle("on", mode !== "light"); $("lightPill").classList.toggle("on", mode === "light");
  if (save) API().SaveSettings({ theme: mode });
  if (S.snap) drawChart(S.snap.setups.find(x => x.ticker === S.cur));
}

function openSettings() {
  const s = S.boot.settings;
  $("sCap").value = s.capital_inr; $("sRisk").value = s.max_risk_inr; $("sEOD").checked = s.auto_eod_report; $("sTele").checked = !!s.telemetry_consent;
  $("sInfo").textContent = `StockPro ${S.boot.version} · data: ${S.boot.data_source === "demo" ? "offline demo" : "Yahoo Finance (unofficial, may be delayed)"}`;
  show("setModal");
}

// ---------- self-update ----------
function offerUpdate(av, manual) {
  if (!S.boot || $("appRoot").classList.contains("hidden")) { setTimeout(() => offerUpdate(av, manual), 3000); return; }
  if (!av) { if (manual) toast(`You're on the latest version (${esc(S.boot.version)}).`); return; }
  if (!manual && sessionStorage.getItem("skipUpdate") === av.version) return;
  $("updTitle").textContent = `StockPro ${av.version} is available`;
  $("updText").textContent = `You have ${S.boot.version}. The download is ${(av.size / 1048576).toFixed(1)} MB.`;
  $("updNotes").textContent = av.notes || ""; $("updStatus").textContent = ""; $("updNow").disabled = false;
  S.update = av; show("updModal");
}
async function applyUpdate() {
  $("updNow").disabled = true;
  try { await API().ApplyUpdate(); } catch (e) { $("updNow").disabled = false; $("updStatus").textContent = ""; fail(e); }
}

// ---------- tour (8 steps, top to bottom) ----------
const TOUR = [
  ["Top bar", "Market session clock, Nifty 50 regime, alerts, your journal and settings."],
  ["Breakout proximity", "How far the selected stock is from its 15-minute Opening Range High. Amber within 0.50%, green once it breaks out."],
  ["Top Conviction Pick", "The strongest active setup across 7 gates. It only switches when a challenger clearly leads, so it doesn't flicker."],
  ["Sector heatmap", "Average move and breakouts per sector. Click a sector to filter the list."],
  ["Screener tabs", "All, Triggered, Gainers, your own symbols (PRO), swing setups and the Gap & MTF radar (PRO)."],
  ["Chart & levels", "5-minute candles with VWAP and volume. Dashed lines mark the stop, entry and 2R target."],
  ["Position sizer", "Quantity capped by your max risk, margin, and profit after STT, exchange, SEBI, stamp duty, GST and brokerage."],
  ["Edge & reports", "Monte Carlo verdict (PRO), paper trading, CSV export and the end-of-day report."],
];
let tourAt = 0;
function tourShow(i) {
  tourAt = i;
  const el = document.querySelector(`[data-tour="${i + 1}"]`); if (!el) return tourEnd();
  el.scrollIntoView({ block: "nearest" });
  const r = el.getBoundingClientRect(), ring = $("tourRing"), card = $("tourCard");
  Object.assign(ring.style, { left: r.left - 6 + "px", top: r.top - 6 + "px", width: r.width + 12 + "px", height: r.height + 12 + "px" });
  const below = r.bottom + 190 < innerHeight;
  Object.assign(card.style, { left: Math.min(Math.max(10, r.left), innerWidth - 340) + "px", top: (below ? r.bottom + 14 : Math.max(10, r.top - 190)) + "px" });
  $("tourStep").textContent = `Step ${i + 1} of ${TOUR.length}`; $("tourTitle").textContent = TOUR[i][0]; $("tourText").textContent = TOUR[i][1];
  $("tourBack").disabled = i === 0; $("tourNext").textContent = i === TOUR.length - 1 ? "Done" : "Next";
  show("tour");
}
function tourEnd() { hide("tour"); API().SaveSettings({ tour_done: true }); S.boot.settings.tour_done = true; }

// ---------- wiring ----------
function wire() {
  $("lgBtn").onclick = doLogin; // Block body on purpose: an on* handler that returns false cancels the event,
  // so `e => e.key === "Enter" && doLogin()` swallowed every other key (no typing).
  $("lgEmail").onkeydown = e => { if (e.key === "Enter") doLogin(); };
  $("updNow").onclick = applyUpdate;
  $("updLater").onclick = () => { if (S.update) sessionStorage.setItem("skipUpdate", S.update.version); hide("updModal"); };
  $("sUpdate").onclick = () => API().CheckUpdate().then(av => { hide("setModal"); offerUpdate(av, true); }).catch(fail);
  $("planBtn").onclick = openPro; $("gearBtn").onclick = openSettings; $("rescanBtn").onclick = () => { if (API().StartScan()) toast("Rescanning the market…"); };
  $("alertBtn").onclick = () => { S.alerts = !S.alerts; $("alertBtn").textContent = S.alerts ? "Alerts: ON" : "Alerts: OFF"; $("alertBtn").classList.toggle("on", S.alerts); if (S.alerts) chime(); };
  $("journalBtn").onclick = openJournal;
  document.querySelectorAll("[data-filter]").forEach(b => b.onclick = () => setFilter(b.dataset.filter));
  $("swingBtn").onclick = openSwing; $("mtfBtn").onclick = () => openMTF("all");
  document.querySelectorAll("[data-mtf]").forEach(b => b.onclick = () => openMTF(b.dataset.mtf));
  $("mtfCsv").onclick = async () => { try { download("StockPro_MTF_Radar.csv", await API().MTFCSV(S.mtf)); } catch (e) { if (!proGate(e)) fail(e); } };
  $("searchBox").oninput = () => renderList({});
  $("addSym").oninput = onAddInput; $("addSym").onfocus = () => { if (!S.isPro) { $("addSym").blur(); openPro(); } };
  $("addSym").onkeydown = e => {
    if (e.key === "ArrowDown" && S.ac.length) { e.preventDefault(); S.acIdx = (S.acIdx + 1) % S.ac.length; renderAc(); }
    else if (e.key === "ArrowUp" && S.ac.length) { e.preventDefault(); S.acIdx = (S.acIdx - 1 + S.ac.length) % S.ac.length; renderAc(); }
    else if (e.key === "Enter") { e.preventDefault(); addSymbol(S.acIdx >= 0 && S.ac[S.acIdx] ? S.ac[S.acIdx].symbol : $("addSym").value); }
    else if (e.key === "Escape") hideAc();
  };
  $("addSym").onblur = () => setTimeout(hideAc, 150);
  $("addBtn").onclick = () => S.isPro ? addSymbol($("addSym").value) : openPro();
  document.addEventListener("click", async e => {
    const t = e.target.closest("[data-sym],[data-sector],[data-remove],[data-pick],[data-close],[data-chart],[data-close-trade],[data-del-trade]");
    if (!t) return;
    if (t.dataset.remove) { e.stopPropagation(); await API().RemoveSymbol(t.dataset.remove).catch(fail); return refresh(); }
    if (t.dataset.pick) return addSymbol(t.dataset.pick);
    if (t.hasAttribute("data-close")) return t.closest(".overlay").classList.add("hidden");
    if (t.dataset.chart) { S.cur = t.dataset.chart; hide("mtfModal"); return refresh(); }
    if (t.dataset.closeTrade) { await API().CloseTrade(Number(t.dataset.closeTrade)).catch(fail); await refresh(); return openJournal(); }
    if (t.dataset.delTrade) { await API().DeleteTrade(Number(t.dataset.delTrade)).catch(fail); await refresh(); return openJournal(); }
    if (t.dataset.sector) { S.sector = t.dataset.sector; renderSectors(); return renderList({}); }
    if (t.dataset.sym) { S.cur = t.dataset.sym; renderList({}); return renderDetail(); }
  });
  $("topPick").onclick = () => { if (!S.snap) return; if (topPickLocked(S.snap)) { openPro(); return; } if (S.snap.top_pick.ticker) { S.cur = S.snap.top_pick.ticker; renderList({}); renderDetail(); } };
  ["brkSel", "prodSel"].forEach(id => $(id).onchange = () => { $("qty").dataset.sym = ""; if (id === "brkSel") API().SaveSettings({ broker: $("brkSel").value }); renderDetail(); });
  $("qty").onchange = () => renderDetail();
  $("copyBtn").onclick = async () => { try { const t = await API().CopyOrder(S.cur, $("prodSel").value, parseInt($("qty").value, 10) || 0); $("copyBtn").textContent = "Copied ✓"; toast(esc(t)); setTimeout(() => $("copyBtn").textContent = "Copy Order", 1400); } catch (e) { fail(e); } };
  $("paperBtn").onclick = async () => { try { await API().LogTrade(S.cur, $("prodSel").value, parseInt($("qty").value, 10) || 1); $("paperBtn").textContent = "Logged ✓"; setTimeout(() => $("paperBtn").textContent = "+ Paper Trade", 1200); refresh(); } catch (e) { fail(e); } };
  $("jClear").onclick = async () => { await API().ClearClosedTrades().catch(fail); await refresh(); openJournal(); };
  $("csvBtn").onclick = async () => download("stockpro_" + new Date().toISOString().slice(0, 10) + ".csv", await API().WatchlistCSV());
  $("reportBtn").onclick = async () => { try { const p = await API().SaveReport(); toast(`Report saved: ${esc(p)}`); API().OpenReport(p); } catch (e) { fail(e); } };
  $("ruinBtn").onclick = async () => { try { const r = await API().RiskOfRuin(S.cur); $("ruinOut").textContent = `100 trades at this win rate: expectancy ${r.expectancy_r}R · median max drawdown ${r.median_max_dd_pct}% · risk of a 50% drawdown ${r.risk_of_ruin_pct}% · chance of profit ${r.prob_profit_pct}%`; } catch (e) { if (!proGate(e)) fail(e); } };
  $("fundBar").onclick = () => { if ($("fundBar").querySelector(".lockv")) openPro(); };
  $("proxBadge").onclick = () => { if ($("proxBadge").classList.contains("locked")) openPro(); };
  $("scaleOut").onclick = () => { if (!S.isPro) openPro(); }; $("verdict").onclick = () => { if (!S.isPro) openPro(); };
  // alerts
  $("aSave").onclick = async () => { await API().SaveAlertSettings(alertForm()).catch(fail); await API().SaveSettings({ sound_alerts: $("aSound").checked }); S.boot.settings.sound_alerts = $("aSound").checked; $("aMsg").textContent = "Saved."; };
  $("aTest").onclick = async () => { await API().SaveAlertSettings(alertForm()); const errs = await API().TestAlert() || []; $("aMsg").textContent = errs.length ? "Some channels failed: " + errs.join("; ") : "Test alert sent. Check your desktop and phone."; };
  $("aDetect").onclick = async () => { $("aMsg").textContent = "Checking Telegram…"; try { const id = await API().DetectTelegramChat($("aTgTok").value); if (id) { $("aTgCid").value = id; $("aMsg").textContent = "Found chat id " + id; } else $("aMsg").textContent = "No message yet: open your bot in Telegram, tap Start, then try again."; } catch (e) { $("aMsg").textContent = String(e); } };
  // settings
  $("darkPill").onclick = () => setTheme("dark"); $("lightPill").onclick = () => setTheme("light");
  $("sSave").onclick = async () => { try { S.boot.settings = await API().SaveSettings({ capital_inr: Number($("sCap").value), max_risk_inr: Number($("sRisk").value), auto_eod_report: $("sEOD").checked, telemetry_consent: $("sTele").checked }); toast("Settings saved. Rescan to resize positions."); hide("setModal"); } catch (e) { fail(e); } };
  $("sAlerts").onclick = openAlerts; $("sTour").onclick = () => { hide("setModal"); tourShow(0); };
  $("sLogout").onclick = async () => { await API().SignOut(); hide("setModal"); hide("appRoot"); show("login"); };
  // PRO
  $("proCheckout").onclick = () => API().OpenCheckout().catch(fail);
  $("pApply").onclick = async () => { try { const e = await API().ApplyLicenceKey($("pKey").value); applyPlan(e); $("proMsg").textContent = e.plan === "PRO" ? "PRO activated. Thank you!" : "Key accepted, but it is not a PRO licence."; refresh(); } catch (e) { $("proMsg").textContent = String(e); } };
  $("pActivate").onclick = async () => { try { const e = await API().Activate($("pEmail").value, $("pSub").value); applyPlan(e); $("proMsg").textContent = "PRO activated on this device."; refresh(); } catch (e) { $("proMsg").textContent = String(e); } };
  // quit
  $("quitCancel").onclick = () => hide("quitModal"); $("quitOk").onclick = () => API().ConfirmQuit();
  // tour
  $("tourNext").onclick = () => tourAt === TOUR.length - 1 ? tourEnd() : tourShow(tourAt + 1);
  $("tourBack").onclick = () => tourShow(Math.max(0, tourAt - 1)); $("tourSkip").onclick = tourEnd;
  document.addEventListener("keydown", e => {
    if (e.key !== "Escape") return;
    if (!$("quitModal").classList.contains("hidden")) return hide("quitModal");
    if (!$("tour").classList.contains("hidden")) return tourEnd();
    document.querySelectorAll(".overlay.modal").forEach(m => m.classList.add("hidden"));
  });
  window.addEventListener("resize", () => S.snap && drawChart(S.snap.setups.find(x => x.ticker === S.cur)));
}

function events() {
  on("scan:progress", p => { $("splashBar").style.width = Math.max(6, p.done / p.total * 95) + "%"; $("splashMsg").textContent = `Analysing ${p.done} of ${p.total} NSE stocks…`; });
  on("scan:done", async () => {
    $("splashBar").style.width = "100%"; await refresh();
    hide("splash"); show("appRoot"); if (S.snap) drawChart(S.snap.setups.find(x => x.ticker === S.cur));
    if (!S.boot.settings.tour_done) setTimeout(() => tourShow(0), 500);
  });
  on("tick", () => refresh());
  on("breakout", b => {
    if (!S.alerts) return;
    if (S.boot.settings.sound_alerts) chime();
    toast(`<b>15m ORB BREAKOUT: ${esc(clean(b.ticker))}</b><br>Live ${inr(b.price)} crossed OR High ${inr(b.or_high)}`);
  });
  on("journal:auto-closed", list => list.forEach(t => toast(`Paper trade ${esc(clean(t.ticker))}: <b>${esc(t.status)}</b> (${inr(t.net_pnl)})`)));
  on("report:saved", p => toast(`End-of-day report saved: ${esc(p)}`));
  on("account", ent => applyPlan(ent));
  on("app:quit-request", () => show("quitModal"));
  on("update", av => offerUpdate(av, false));
  on("update:status", m => { $("updStatus").textContent = m; });
}

window.addEventListener("DOMContentLoaded", () => {
  wire(); events();
  boot().catch(e => { $("splashMsg").textContent = "Could not start: " + e; });
  setInterval(() => { if (S.snap) API().Snapshot().then(s => { S.snap.session = s.session; renderHeader(); }); }, 1000);
});
