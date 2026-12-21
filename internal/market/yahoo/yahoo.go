// Package yahoo implements market.Provider on Yahoo Finance's public JSON
// endpoints, the same source the stock-pro-desk prototype used.
//
// These endpoints are unofficial: no agreement, no SLA, and they can change
// or rate-limit without notice. A licensed feed can replace this package by
// implementing market.Provider. See NEEDS_FROM_NIRMAL.md.
package yahoo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

// Client talks to Yahoo Finance.
type Client struct {
	HTTP  *http.Client
	Hosts []string // chart hosts tried in order, e.g. https://query1.finance.yahoo.com
}

// New returns a client with a short timeout, as the scan runs many requests in parallel.
func New() *Client {
	return &Client{
		HTTP:  &http.Client{Timeout: 5 * time.Second},
		Hosts: []string{"https://query1.finance.yahoo.com", "https://query2.finance.yahoo.com"},
	}
}

func (c *Client) do(ctx context.Context, method, u string, body any, out any) error {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (StockPro)")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("yahoo: %s returned %d", u, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

type chartResp struct {
	Chart struct {
		Result []struct {
			Meta struct {
				RegularMarketPrice float64 `json:"regularMarketPrice"`
				ChartPreviousClose float64 `json:"chartPreviousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*int64   `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func (c *Client) chart(ctx context.Context, symbol, rng, interval string) (*chartResp, error) {
	var lastErr error = market.ErrNoData
	for _, h := range c.Hosts {
		u := fmt.Sprintf("%s/v8/finance/chart/%s?range=%s&interval=%s", h, url.PathEscape(symbol), rng, interval)
		var r chartResp
		if err := c.do(ctx, http.MethodGet, u, nil, &r); err != nil {
			lastErr = err
			continue
		}
		if len(r.Chart.Result) > 0 {
			return &r, nil
		}
		lastErr = market.ErrNoData
	}
	return nil, lastErr
}

func candles(r *chartResp) []market.Candle {
	res := r.Chart.Result[0]
	if len(res.Indicators.Quote) == 0 {
		return nil
	}
	q := res.Indicators.Quote[0]
	var out []market.Candle
	for i, ts := range res.Timestamp {
		if i >= len(q.Open) || i >= len(q.High) || i >= len(q.Low) || i >= len(q.Close) {
			break
		}
		if q.Open[i] == nil || q.High[i] == nil || q.Low[i] == nil || q.Close[i] == nil {
			continue
		}
		var v int64
		if i < len(q.Volume) && q.Volume[i] != nil {
			v = *q.Volume[i]
		}
		out = append(out, market.Candle{T: time.Unix(ts, 0), O: *q.Open[i], H: *q.High[i], L: *q.Low[i], C: *q.Close[i], V: v})
	}
	return out
}

func (c *Client) series(ctx context.Context, symbol, rng, interval string) ([]market.Candle, error) {
	r, err := c.chart(ctx, symbol, rng, interval)
	if err != nil {
		return nil, err
	}
	out := candles(r)
	if len(out) == 0 {
		return nil, market.ErrNoData
	}
	return out, nil
}

// Intraday returns 5-minute candles for the last `days` days (Yahoo caps 5m data at 60 days).
func (c *Client) Intraday(ctx context.Context, symbol string, days int) ([]market.Candle, error) {
	return c.series(ctx, symbol, fmt.Sprintf("%dd", days), "5m")
}

// IntradayToday returns today's 5-minute candles.
func (c *Client) IntradayToday(ctx context.Context, symbol string) ([]market.Candle, error) {
	return c.series(ctx, symbol, "1d", "5m")
}

// Daily returns one year of daily candles.
func (c *Client) Daily(ctx context.Context, symbol string) ([]market.Candle, error) {
	return c.series(ctx, symbol, "1y", "1d")
}

// Quote returns the live price from the 1-minute chart's metadata.
func (c *Client) Quote(ctx context.Context, symbol string) (market.Quote, error) {
	r, err := c.chart(ctx, symbol, "1d", "1m")
	if err != nil {
		return market.Quote{}, err
	}
	m := r.Chart.Result[0].Meta
	if m.RegularMarketPrice == 0 {
		return market.Quote{}, market.ErrNoData
	}
	prev := m.ChartPreviousClose
	if prev == 0 {
		prev = m.RegularMarketPrice
	}
	return market.Quote{
		Price:     round2(m.RegularMarketPrice),
		PrevClose: prev,
		ChgPct:    round2((m.RegularMarketPrice - prev) / prev * 100),
	}, nil
}

// TopMovers queries Yahoo's equity screener for NSE gainers.
func (c *Client) TopMovers(ctx context.Context, q market.ScreenerQuery) ([]string, error) {
	payload := map[string]any{
		"size": q.Size, "offset": 0, "sortField": "percentchange", "sortType": "DESC", "quoteType": "EQUITY",
		"query": map[string]any{"operator": "AND", "operands": []any{
			map[string]any{"operator": "EQ", "operands": []any{"region", "in"}},
			map[string]any{"operator": "EQ", "operands": []any{"exchange", "NSI"}},
			map[string]any{"operator": "GT", "operands": []any{"dayvolume", q.MinVolume}},
			map[string]any{"operator": "GT", "operands": []any{"intradayprice", q.MinPrice}},
		}},
	}
	var r struct {
		Finance struct {
			Result []struct {
				Quotes []struct {
					Symbol string `json:"symbol"`
				} `json:"quotes"`
			} `json:"result"`
		} `json:"finance"`
	}
	host := c.Hosts[len(c.Hosts)-1]
	if err := c.do(ctx, http.MethodPost, host+"/v1/finance/screener", payload, &r); err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, res := range r.Finance.Result {
		for _, qq := range res.Quotes {
			if strings.HasSuffix(qq.Symbol, ".NS") && !seen[qq.Symbol] {
				seen[qq.Symbol] = true
				out = append(out, qq.Symbol)
			}
		}
	}
	return out, nil
}

// Search returns up to 7 NSE equities matching q.
func (c *Client) Search(ctx context.Context, q string) ([]market.SearchHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	var r struct {
		Quotes []struct {
			Symbol    string `json:"symbol"`
			QuoteType string `json:"quoteType"`
			ShortName string `json:"shortname"`
			LongName  string `json:"longname"`
		} `json:"quotes"`
	}
	host := c.Hosts[len(c.Hosts)-1]
	u := host + "/v1/finance/search?q=" + url.QueryEscape(q) + "&quotesCount=10&newsCount=0"
	if err := c.do(ctx, http.MethodGet, u, nil, &r); err != nil {
		return nil, err
	}
	var out []market.SearchHit
	for _, it := range r.Quotes {
		if !strings.HasSuffix(it.Symbol, ".NS") || it.QuoteType != "EQUITY" {
			continue
		}
		name := it.ShortName
		if name == "" {
			name = it.LongName
		}
		if name == "" {
			name = it.Symbol
		}
		out = append(out, market.SearchHit{Symbol: it.Symbol, Name: name})
		if len(out) == 7 {
			break
		}
	}
	return out, nil
}

type raw struct {
	Raw *float64 `json:"raw"`
}

// Fundamentals returns market cap, ROE, revenue growth, D/E, P/E and sector.
func (c *Client) Fundamentals(ctx context.Context, symbol string) (market.Fundamentals, error) {
	var r struct {
		QuoteSummary struct {
			Result []struct {
				FinancialData struct {
					ReturnOnEquity raw `json:"returnOnEquity"`
					RevenueGrowth  raw `json:"revenueGrowth"`
					DebtToEquity   raw `json:"debtToEquity"`
				} `json:"financialData"`
				DefaultKeyStatistics struct {
					TrailingPE raw `json:"trailingPE"`
				} `json:"defaultKeyStatistics"`
				Price struct {
					MarketCap raw `json:"marketCap"`
				} `json:"price"`
				AssetProfile struct {
					Sector string `json:"sector"`
				} `json:"assetProfile"`
			} `json:"result"`
		} `json:"quoteSummary"`
	}
	host := c.Hosts[len(c.Hosts)-1]
	u := fmt.Sprintf("%s/v10/finance/quoteSummary/%s?modules=financialData,defaultKeyStatistics,price,assetProfile", host, url.PathEscape(symbol))
	if err := c.do(ctx, http.MethodGet, u, nil, &r); err != nil {
		return market.Fundamentals{}, err
	}
	if len(r.QuoteSummary.Result) == 0 {
		return market.Fundamentals{}, market.ErrNoData
	}
	x := r.QuoteSummary.Result[0]
	f := market.Fundamentals{
		ROE: x.FinancialData.ReturnOnEquity.Raw, RevenueGrowth: x.FinancialData.RevenueGrowth.Raw,
		DebtToEquity: x.FinancialData.DebtToEquity.Raw, TrailingPE: x.DefaultKeyStatistics.TrailingPE.Raw,
		Sector: x.AssetProfile.Sector,
	}
	if x.Price.MarketCap.Raw != nil {
		f.MarketCap = *x.Price.MarketCap.Raw
	}
	return f, nil
}

func round2(v float64) float64 {
	if v >= 0 {
		return float64(int64(v*100+0.5)) / 100
	}
	return -float64(int64(-v*100+0.5)) / 100
}
