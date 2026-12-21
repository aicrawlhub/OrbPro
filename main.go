// StockPro desktop app (Wails v2: Go backend, HTML/JS UI in the OS webview).
//
// Run locally:   make dev        (live reload, demo data)
//
//	make run-demo   (built app on offline demo data)
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Artificial-Unintellegence/OrbPro/internal/account"
	"github.com/Artificial-Unintellegence/OrbPro/internal/alerts"
	"github.com/Artificial-Unintellegence/OrbPro/internal/app"
	"github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/demo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/yahoo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/update"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

// wailsHost adapts the Wails runtime to app.Host.
type wailsHost struct {
	mu  sync.Mutex
	ctx context.Context
}

func (h *wailsHost) c() context.Context {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ctx
}
func (h *wailsHost) Emit(e string, d any) {
	if c := h.c(); c != nil {
		wruntime.EventsEmit(c, e, d)
	}
}
func (h *wailsHost) OpenURL(u string) {
	if c := h.c(); c != nil {
		wruntime.BrowserOpenURL(c, u)
	}
}
func (h *wailsHost) SetClipboard(t string) error {
	if c := h.c(); c != nil {
		return wruntime.ClipboardSetText(c, t)
	}
	return nil
}
func (h *wailsHost) Quit() {
	if c := h.c(); c != nil {
		wruntime.Quit(c)
	}
}

func dataSource() (market.Provider, string) {
	for _, a := range os.Args[1:] {
		if a == "--demo" {
			return demo.New(), "demo"
		}
	}
	if os.Getenv("STOCKPRO_DATA") == "demo" {
		return demo.New(), "demo"
	}
	return yahoo.New(), "yahoo"
}

func main() {
	dir, err := config.Dir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "StockPro: cannot create data folder:", err)
		os.Exit(1)
	}
	clk := clock.System{}
	remote := account.HTTPRemote{PricingURL: buildinfo.PricingURL, APIBase: buildinfo.APIBase}
	acct, err := account.NewManager(dir, buildinfo.LicencePublicKey, remote, clk.Now)
	if err != nil {
		fmt.Fprintln(os.Stderr, "StockPro:", err)
		os.Exit(1)
	}
	data, name := dataSource()
	host := &wailsHost{}
	exe, _ := os.Executable()
	updDir := filepath.Join(dir, "updates")
	update.Cleanup(exe, updDir)
	upd := &update.Updater{URL: buildinfo.UpdateURL, PublicKey: buildinfo.UpdatePublicKey, Current: buildinfo.Version,
		Platform: update.Platform(runtime.GOOS, runtime.GOARCH), Dir: updDir}
	install := func(p string) error { return update.Install(p, runtime.GOOS, exe, update.ExecRunner{}) }
	a := app.New(app.Deps{Dir: dir, Data: data, DataName: name, Clock: clk, Account: acct, Alerts: alerts.New(), Host: host,
		Updater: upd, Install: install})

	err = wails.Run(&options.App{
		Title:            "STOCK PRO By Artificial-Unintellegence",
		Width:            1360,
		Height:           840,
		MinWidth:         1024,
		MinHeight:        680,
		WindowStartState: options.Maximised,
		// Dark from the first frame: no white flash before the UI paints.
		BackgroundColour: &options.RGBA{R: 5, G: 8, B: 16, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup: func(ctx context.Context) {
			host.mu.Lock()
			host.ctx = ctx
			host.mu.Unlock()
			a.Startup(ctx)
		},
		OnShutdown:    a.Shutdown,
		OnBeforeClose: a.BeforeClose,
		Bind:          []any{a},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			Theme:                windows.Dark,
			WebviewUserDataPath:  dir + string(os.PathSeparator) + "webview",
		},
		Mac: &mac.Options{
			Appearance: mac.NSAppearanceNameDarkAqua,
			About:      &mac.AboutInfo{Title: "StockPro", Message: "NSE ORB screener · " + buildinfo.Version, Icon: icon},
		},
		Linux: &linux.Options{Icon: icon, ProgramName: "stockpro"},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "StockPro:", err)
		os.Exit(1)
	}
}
