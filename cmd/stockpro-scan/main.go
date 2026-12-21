// Command stockpro-scan runs the StockPro scanner in the terminal, without the
// desktop window. It is the quickest way to check the engine locally:
//
//	go run ./cmd/stockpro-scan -data demo                 # offline synthetic data
//	go run ./cmd/stockpro-scan -data demo -at 2026-12-21T11:00  # pretend it is 11:00 IST
//	go run ./cmd/stockpro-scan -data yahoo                # live data (internet needed)
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/clock"
	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/demo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/market/yahoo"
	"github.com/Artificial-Unintellegence/OrbPro/internal/scanner"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "stockpro-scan:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("stockpro-scan", flag.ContinueOnError)
	data := fs.String("data", "demo", "data source: demo or yahoo")
	at := fs.String("at", "", "pretend the IST time is YYYY-MM-DDTHH:MM (demo testing)")
	swing := fs.Bool("swing", false, "also run the swing scanner")
	paths := fs.Int("paths", 1000, "Monte Carlo paths per symbol")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var clk clock.Clock = clock.System{}
	if *at != "" {
		t, err := time.ParseInLocation("2006-01-02T15:04", *at, clock.IST)
		if err != nil {
			return fmt.Errorf("bad -at: %w", err)
		}
		clk = clock.Fixed{T: t}
	}
	var p market.Provider
	switch *data {
	case "demo":
		p = &demo.Provider{Clock: clk}
	case "yahoo":
		p = yahoo.New()
	default:
		return fmt.Errorf("unknown -data %q", *data)
	}
	st := config.Defaults()
	cfg := scanner.Config{
		Capital: st.CapitalINR, MaxRisk: st.MaxRiskINR, TopN: st.TopN, PoolSize: st.PoolSize,
		MinVolume: st.MinVolume, MinPrice: st.MinPrice, Filters: st.Filters, Universe: st.Universe, MCPaths: *paths,
	}
	sc := scanner.New(p, clk)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start := time.Now()
	setups := sc.Scan(ctx, cfg, nil)
	fmt.Fprintf(out, "%s · %d setups in %s\n\n", clock.SessionStatus(clk.Now()).Label, len(setups), time.Since(start).Round(time.Millisecond))
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "Symbol\tStatus\tLast\tChg%\tOR High\tEntry\tStop\tTarget\tRVOL\tWin%\tMC T/S\tMTF\tScore\t")
	for _, s := range setups {
		fmt.Fprintf(tw, "%s\t%s\t%.2f\t%+.2f\t%.2f\t%.2f\t%.2f\t%.2f\t%.2f\t%.1f\t%.0f/%.0f\t%s\t%.2f\t\n",
			market.CleanSymbol(s.Ticker), s.Status, s.LastPrice, s.ChgPct, s.ORHigh, s.Entry, s.Stop, s.Target,
			s.RVOL, s.HistWinPct, s.MC.TargetPct, s.MC.StopPct, s.MTFLabel, s.Score)
	}
	tw.Flush()
	tp := sc.TopPick()
	fmt.Fprintf(out, "\nTop pick: %s %s (%d/7 gates)\n", market.CleanSymbol(tp.Ticker), tp.Label, tp.Gates)
	if r, err := sc.Regime(ctx); err == nil {
		fmt.Fprintf(out, "NIFTY 50: %.2f (%+.2f%%) %s\n", r.Price, r.ChgPct, r.Regime)
	}
	if *swing {
		fmt.Fprintln(out, "\nSwing setups (1x CNC):")
		for _, s := range sc.Swing(ctx, cfg) {
			fmt.Fprintf(out, "  %-12s entry %.2f stop %.2f target %.2f qty %d\n", market.CleanSymbol(s.Ticker), s.Entry, s.Stop, s.Target, s.Qty)
		}
	}
	return nil
}
