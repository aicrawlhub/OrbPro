# Running StockPro locally

Each platform has a helper script that runs the same commands:

| Command | What it does |
|---|---|
| `setup` | Checks Go, installs the Wails CLI and any OS libraries, then runs `wails doctor` |
| `test` | Unit tests plus the 90% coverage gate, the same as CI |
| `scan` | Prints a scan in the terminal using offline demo data. No window and no internet needed |
| `demo` | Opens the desktop app on offline demo data, with live reload while you edit |
| `live` | Opens the desktop app on live NSE data (Yahoo, the same source as the old Python app) |
| `build` | Builds a production app into `build/bin/` |
| `package` | Builds, then makes the installer for this OS |

Demo data is deterministic and works at any hour, including weekends. Today's session is simulated up to the current time, so breakouts trigger while you watch. Live data only moves during NSE hours (09:15 to 15:30 IST, Monday to Friday).

`demo` and `live` keep settings, the journal and the licence in `.localhome/` inside the repo, so they never touch a real StockPro install. Delete that folder to start fresh. You will then see the login screen and the tour again.

---

## macOS

1. Install Go 1.24 or later from https://go.dev/dl/ (or `brew install go`).
2. In the repo folder, run:

```bash
scripts/stockpro.sh setup
```

```bash
scripts/stockpro.sh demo
```

The StockPro window opens. Sign in with any email. The `build` command ad-hoc signs the app, so it opens on your own Mac. `package` creates a `.dmg` in `build/bin/`.

If the app closes straight away with "Code Signature Invalid" in Console, you have an old Go. Use Go 1.24 or later; `go.mod` asks for it, so Go fetches it automatically.

## Windows 10 / 11

1. Install Go with `winget install GoLang.Go`, then open a **new** terminal.
2. WebView2 already ships with Windows 11 and up-to-date Windows 10. `wails doctor` tells you if it is missing.
3. In the repo folder, run:

```powershell
.\scripts\stockpro.ps1 setup
.\scripts\stockpro.ps1 demo
```

From Command Prompt, or by double-clicking, use `scripts\stockpro.cmd demo` instead. If PowerShell blocks the script, run `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` once.

To make the setup `.exe` yourself, install NSIS (`winget install NSIS.NSIS`) and run `.\scripts\stockpro.ps1 package`. CI builds both the 64-bit and 32-bit installers.

## Ubuntu / Debian

1. Install Go 1.24 or later from https://go.dev/dl/. The apt package is often too old.
2. In the repo folder, run:

```bash
scripts/stockpro.sh setup
```

```bash
scripts/stockpro.sh demo
```

`setup` installs `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` with sudo. `package` creates a `.deb`, which you install with `sudo apt install ./build/bin/stockpro_*.deb`. After that, StockPro is in the app menu and the `stockpro` command works in a terminal.

---

## Without the scripts

On macOS and Linux, `make test`, `make scan`, `make dev`, `make run-demo` and `make build` do the same jobs. See the [README](README.md).

## Trying PRO features locally

PRO is unlocked by a signed licence key. To test it:

```bash
go run ./cmd/licensetool keygen
```

Set the two printed keys for your shell, then run:

```bash
export STOCKPRO_SIGNING_KEY=<private key>
go run ./cmd/licensetool licence -email you@example.com -days 31
wails dev -skipbindings -ldflags "-X github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo.LicencePublicKey=<public key>"
```

In the app, click **FREE · Upgrade**, choose **Paste licence key**, and paste the key that `licence` printed.
