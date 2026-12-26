# StockPro (OrbPro)

StockPro is a desktop app for Indian NSE intraday and swing trading. It scans for 15-minute Opening Range Breakouts and gives you a Top Conviction pick and a position sizer that works out Indian charges. It also has a paper-trade journal and a Monte Carlo risk check. The product spec is in [CLAUDE.md](CLAUDE.md).

This is a full Go rewrite of the `stock-pro-desk` Python prototype. No Python remains. The app is one native binary per OS, built with [Wails v2](https://wails.io), and its UI is plain HTML and JS running in the system webview.

StockPro is analytical software only. Artificial-Unintellegence is not a SEBI-registered Investment Adviser or Research Analyst.

## Run it locally

Step-by-step instructions for macOS, Windows and Linux are in [RUNNING_LOCALLY.md](RUNNING_LOCALLY.md). The helper scripts are `scripts/stockpro.sh` (macOS/Linux) and `scripts/stockpro.ps1` or `scripts\stockpro.cmd` (Windows).

You need Go 1.24 or later and the Wails CLI:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.1
```

| Command | What it does |
|---|---|
| `make test` | All unit tests, with the race detector |
| `make cover` | Tests plus the 90% overall coverage gate used by CI |
| `make scan` | Scan in the terminal on offline demo data. Works at any hour with no internet |
| `make dev` | Desktop app with live reload on demo data. Go bindings are also served at http://localhost:34115 |
| `make run-demo` | Build the desktop app and open it on demo data |
| `make build` | Production build for this OS, written to `build/bin/` |

Two data sources are available:

- **Demo** (`--demo` flag or `STOCKPRO_DATA=demo`) is deterministic synthetic NSE data. Today's session is generated up to the current time, so breakouts trigger while you watch.
- **Live** (the default) is Yahoo Finance's public chart endpoints, the same source the prototype used. See [NEEDS_FROM_NIRMAL.md](NEEDS_FROM_NIRMAL.md) about a licensed feed.

`make dev` and `make run-demo` keep settings, the journal and the licence in `.localhome/`, so your real profile is never touched. The app normally stores them in the OS config folder, for example `~/Library/Application Support/StockPro` or `%APPDATA%\StockPro`. Set `STOCKPRO_HOME` to override it.

To try PRO locally, run `go run ./cmd/licensetool keygen`, then build with that public key (`make build` with `LDFLAGS` adding `-X .../buildinfo.LicencePublicKey=...`). Next, create a key with `licensetool licence -email you@x.in` and paste it in the app under **FREE · Upgrade → Paste licence key**.

## Layout

| Path | Contents |
|---|---|
| `main.go` | Wails window, with a dark first frame (no white flash) and the quit modal hook |
| `frontend/dist/` | The UI: `index.html`, `style.css`, `app.js` (no build step) |
| `internal/app` | The API the UI calls, holding all Free/PRO gating |
| `internal/orb` | ORB engine, signals, Top Conviction pick, MTF radar, swing scanner, Nifty regime |
| `internal/scanner` | Market-wide scan, live 3-second ticks, breakout detection |
| `internal/market` | Data-source interface, with `yahoo` (live) and `demo` (offline) |
| `internal/fees`, `sizing`, `montecarlo` | Indian charges, position sizing, scale-out, trailing stop, simulations |
| `internal/journal`, `alerts`, `report`, `config` | Paper trades, desktop/ntfy/Telegram alerts, EOD report, settings |
| `internal/licence`, `account`, `telemetry` | Signed licence and pricing files, sign-in, opt-in telemetry |
| `internal/update` | Self-updater: signed manifest, checksum-verified download, per-OS install |
| `cmd/stockpro-scan` | Headless scanner CLI |
| `cmd/licensetool` | Publisher tool for signing licences and the pricing file |
| `build/` | Icons, Windows NSIS installer, `.dmg` and `.deb` packaging scripts |
| `.github/workflows/build.yml` | CI: tests and the coverage gate, then all installers published to GitHub Releases, on every push to `main` |

## Backend

The design keeps the backend as small as possible. Everything runs on the desktop, and the only remote pieces are:

1. **A signed `pricing.json`** in a storage bucket, with the ₹99/month price, the checkout URL and the PRO feature list. Changing the price means uploading a newly signed file.
2. **A tiny activation endpoint** (`/v1/activate`, `/v1/refresh`). It turns a paid subscription into a signed licence. It is optional, since licence keys can also be pasted by hand.
3. **A telemetry endpoint**. It is optional, and the app only sends to it after the user opts in.
4. **A signed `update.json`** that CI publishes with each release. The app checks it every 30 minutes and offers a one-click update (`internal/update`).

Licences are verified offline with Ed25519 and keep working for 72 hours past expiry when the app is offline. Until these URLs are set as CI variables, the app runs on the Free plan with the built-in pricing.
