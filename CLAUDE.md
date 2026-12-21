# StockPro (Stock Pro Desk) — Product & System Requirements Specification (`CLAUDE.md`)

> **Instructions for Claude:**  
> You have full architectural freedom to choose the programming language, desktop framework, UI toolkit, build system, and packaging tools best suited to fulfill every functional, UX, performance, and cross-platform requirement below from scratch to production-ready installers.

---

## 1. Product Overview & Business Context

* **Product Name:** `StockPro` (`STOCK PRO By Artificial-Unintellegence`)
* **Publisher:** `Artificial-Unintellegence`
* **Official Product Domain:** `https://www.orbpro.in`
* **Monetization Model:** **₹99 / month** subscription (all features unlocked), supported by a lightweight online license/device check (`api.orbpro.in`) with graceful 72-hour offline caching so brief internet drops never interrupt live market hours.
* **Regulatory Requirement (SEBI Compliance):** StockPro is strictly an analytical, charting, and market-scanning software tool—**not** a SEBI-registered Investment Adviser (IA) or Research Analyst (RA). Both the desktop application and `www.orbpro.in` must display a clear SEBI non-advisory & intraday market-risk disclaimer.

---

## 2. Core Functional Requirements (Indian NSE Intraday & Swing Trading)

### 2.1 Live NSE Market Engine & Opening Range Breakout (ORB) Scanner
* **Market & Timezone:** Built natively for **Indian NSE equities** anchored to **IST (`Asia/Kolkata`)** market hours, with automatic daily session resets at market open.
* **3-Second Live Stream & Regime Telemetry:** Continuously polls live NSE quotes every **3 seconds** alongside overall **NIFTY 50** market regime status.
* **ORB Strategy Engine:** Calculates 15-minute Opening Range High/Low (`OR High` / `OR Low`), VWAP, EMA, `1R` trailing stop-loss levels, and `2R` / `3R` targets.
* **Top Conviction Pick & Screener Filters:** Surfaces a highlighted **Top Conviction Pick** banner and instant filter tabs: `All`, `Triggered`, `Gainers`, `User Added Script`, `Swing Setups (1x CNC)`, and `Gap & MTF (15m/1h)`, plus instant search and custom NSE symbol addition.

### 2.2 Live Breakout Proximity Badge & Real-Time Alerts
* **Header Proximity Indicator:** Displays real-time distance to ORB breakout trigger (`BREAKOUT ACTIVE` in green once triggered, `X.XX% to Trigger` in amber when `<= 0.50%` away, or `At ORB High`), paired with an interactive info tooltip.
* **Audio & Push Alerts:**
  * Built-in **Web Audio / synthesized two-tone breakout chime** when alerts are toggled on and a stock triggers an ORB breakout (no external audio file dependency).
  * Configurable desktop notifications plus **Telegram Bot** and **ntfy** push alerts with persistent local settings.

### 2.3 Interactive Charting & Visual Trade Level Bar
* Interactive candlestick chart displaying OHLC, Volume, and VWAP on hover.
* Visual horizontal trade-level tracker showing **Stop-Loss**, **Entry (15m ORB)**, **Live Price Position**, **SL @ 1R**, and **Target (2R)**, accompanied by exact numeric key-level cards (`Entry Level`, `Stop-Loss`, `Target (2R)`, `Risk / Share`).

### 2.4 Indian Broker Position Sizer & One-Click Order Ticket
* **1x CNC & 5x MIS Calculator:** Computes exact position quantity, required margin (`₹`), gross profit (`₹`), and **net profit after all Indian statutory taxes & brokerage** (STT, exchange transaction charges, GST, SEBI charges, stamp duty, and discount broker fees like Zerodha).
* **PRO Scale-Out Projection:** Displays blended net profit for partial profit booking (`50% @ 1.5R + 50% @ 3R`).
* **One-Click Copy Order:** Copies a clean, broker-ready order summary (`SYMBOL | BUY Qty (5x MIS) | Entry | SL | Target`) to the system clipboard with visual confirmation.

### 2.5 Paper Trade Journal & Monte Carlo Risk Simulator
* **Monte Carlo Engine:** Simulates strategy win-rate/payoff expectancy and drawdown risk locally.
* **Paper Trade Journal:** Allows logging simulated trades, viewing live P&L, and deleting individual rows (`×`), persisted locally across restarts.

---

## 3. User Interface, Onboarding & Desktop UX Requirements

1. **Visual Theme:** Deep dark navy canvas (`#050810`), elevated slate cards (`#0b1120`), electric cyan (`#38bdf8`) and emerald green (`#22c55e`) accents, glowing cyan bull brand icon, and a working **Dark / Light mode toggle**.
2. **Persistent Login:** Login screen with a **"Keep me signed in on this device"** checkbox that remembers authentication across restarts until explicit logout.
3. **8-Step Interactive Panel Tour:** Guided top-to-bottom walkthrough highlighting every major panel (including the live breakout proximity header badge) with smooth layout transitions.
4. **Custom Branded Quit Confirmation:** Closing the app window must never trigger a generic OS popup or freeze the UI; it must open a custom dark `#050810` modal (**Quit StockPro?**) with **Cancel** and **Quit App** actions (plus `Escape` key dismissal) that exits cleanly and instantaneously.

---

## 4. Performance, Startup & Cross-Platform Packaging Requirements

1. **Fast Startup & Zero White Flash:**
   * Must run smoothly even on low-end dual-core Windows 10/11 laptops (e.g., AMD A-Series) as well as modern machines.
   * Must never copy massive runtime folders on startup or flash command-prompt/terminal windows.
   * Native window background must initialize in dark `#050810` before becoming visible so there is **zero white/blank screen flash** between the splash logo and app UI.
2. **Cross-Platform Native Installers (Built via Automated CI/CD):**
   * **Windows 64-bit & 32-bit (`.exe` installers):**
     * Custom dark `#050810` installer wizard featuring the StockPro bull artwork and a **System Dependencies Check** page.
     * **Welcome Screen First-Launch Notice:** Clear mustard/yellow bold headline (`! IMPORTANT: FIRST LAUNCH TAKES 1 - 2 MINUTES`) + normal-weight explanation noting that Windows Security scans the app on first boot while subsequent launches open in seconds, gated by a mandatory checkbox (`I understand first launch takes 1 - 2 minutes`) that keeps **Next** disabled until checked.
     * **End-to-End Dark Uninstaller:** Single custom dark `#050810` uninstall confirmation dialog with the bull logo and an optional checkbox to delete user settings/watchlists/journal (suppressing duplicate standard Windows `Yes/No` and `OK` message boxes), followed by a dark progress screen and a custom dark completion screen.
   * **macOS (`.dmg`):** Signed `.app` bundle with `/Applications` drag-and-drop shortcut and first-launch instructions.
   * **Linux Ubuntu / Debian (`.deb`):** Desktop menu entry, system icon, CLI command, and clean `apt` / Software Install compatibility.
3. **CI/CD Storage Hygiene:** Automated build pipeline should only trigger on explicit release/workflow updates and automatically prune older build artifacts upon a successful build so repository storage stays minimal.
