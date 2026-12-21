package yahoo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
)

const chart = `{"chart":{"result":[{"meta":{"regularMarketPrice":101.006,"chartPreviousClose":100},
"timestamp":[1766288700,1766289000,1766289300,1766289600],
"indicators":{"quote":[{"open":[100,null,102,103],"high":[101,1,103,104],"low":[99,1,101,102],"close":[100.5,1,102.5,103.5],"volume":[10,1,null]}]}}]}}`

func server(t *testing.T, routes map[string]string) (*httptest.Server, *Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing user agent")
		}
		key := r.Method + " " + r.URL.Path
		if r.URL.Query().Get("interval") != "" {
			key += "?" + r.URL.Query().Get("range") + "/" + r.URL.Query().Get("interval")
		}
		body, ok := routes[key]
		if !ok {
			body, ok = routes[r.Method+" "+r.URL.Path]
		}
		if !ok {
			http.Error(w, "no", 404)
			return
		}
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			if !json.Valid(b) || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "bad", 400)
				return
			}
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.HTTP = srv.Client()
	c.Hosts = []string{srv.URL + "/down", srv.URL}
	return srv, c
}

func TestChart(t *testing.T) {
	_, c := server(t, map[string]string{
		"GET /v8/finance/chart/TCS.NS":    chart,
		"GET /v8/finance/chart/EMPTY.NS":  `{"chart":{"result":[]}}`,
		"GET /v8/finance/chart/NOQ.NS":    `{"chart":{"result":[{"meta":{"regularMarketPrice":0},"timestamp":[1],"indicators":{"quote":[]}}]}}`,
		"GET /v8/finance/chart/NOPREV.NS": `{"chart":{"result":[{"meta":{"regularMarketPrice":50}}]}}`,
	})
	ctx := context.Background()
	cs, err := c.Intraday(ctx, "TCS.NS", 60)
	if err != nil || len(cs) != 3 || cs[0].V != 10 || cs[1].V != 0 || cs[2].C != 103.5 {
		t.Fatal(cs, err)
	}
	if _, err := c.IntradayToday(ctx, "TCS.NS"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Daily(ctx, "TCS.NS"); err != nil {
		t.Fatal(err)
	}
	q, err := c.Quote(ctx, "TCS.NS")
	if err != nil || q.Price != 101.01 || q.ChgPct != 1.01 {
		t.Fatal(q, err)
	}
	if q, _ := c.Quote(ctx, "NOPREV.NS"); q.ChgPct != 0 || q.PrevClose != 50 {
		t.Fatal(q)
	}
	if _, err := c.Quote(ctx, "NOQ.NS"); err != market.ErrNoData {
		t.Fatal("zero price")
	}
	if _, err := c.Daily(ctx, "NOQ.NS"); err != market.ErrNoData {
		t.Fatal("no quotes")
	}
	if _, err := c.Daily(ctx, "EMPTY.NS"); err != market.ErrNoData {
		t.Fatal("empty result", err)
	}
	if _, err := c.Quote(ctx, "MISSING.NS"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
}

func TestScreenerSearchFundamentals(t *testing.T) {
	_, c := server(t, map[string]string{
		"POST /v1/finance/screener": `{"finance":{"result":[{"quotes":[{"symbol":"A.NS"},{"symbol":"B.BO"},{"symbol":"A.NS"},{"symbol":"C.NS"}]}]}}`,
		"GET /v1/finance/search": `{"quotes":[{"symbol":"A.NS","quoteType":"EQUITY","shortname":"Alpha"},{"symbol":"B.NS","quoteType":"EQUITY","longname":"Beta Ltd"},
			{"symbol":"C.NS","quoteType":"EQUITY"},{"symbol":"D.NS","quoteType":"ETF"},{"symbol":"E.BO","quoteType":"EQUITY"},
			{"symbol":"F.NS","quoteType":"EQUITY"},{"symbol":"G.NS","quoteType":"EQUITY"},{"symbol":"H.NS","quoteType":"EQUITY"},{"symbol":"I.NS","quoteType":"EQUITY"},{"symbol":"J.NS","quoteType":"EQUITY"}]}`,
		"GET /v10/finance/quoteSummary/A.NS": `{"quoteSummary":{"result":[{"financialData":{"returnOnEquity":{"raw":0.2},"revenueGrowth":{"raw":0.1},"debtToEquity":{}},
			"defaultKeyStatistics":{"trailingPE":{"raw":20}},"price":{"marketCap":{"raw":1e12}},"assetProfile":{"sector":"Technology"}}]}}`,
		"GET /v10/finance/quoteSummary/B.NS": `{"quoteSummary":{"result":[]}}`,
		"GET /v10/finance/quoteSummary/C.NS": `{"quoteSummary":{"result":[{}]}}`,
	})
	ctx := context.Background()
	m, err := c.TopMovers(ctx, market.ScreenerQuery{Size: 30, MinVolume: 1, MinPrice: 1})
	if err != nil || strings.Join(m, ",") != "A.NS,C.NS" {
		t.Fatal(m, err)
	}
	if h, err := c.Search(ctx, " "); h != nil || err != nil {
		t.Fatal("blank search")
	}
	h, err := c.Search(ctx, "a b")
	if err != nil || len(h) != 7 || h[0].Name != "Alpha" || h[1].Name != "Beta Ltd" || h[2].Name != "C.NS" {
		t.Fatal(h, err)
	}
	f, err := c.Fundamentals(ctx, "A.NS")
	if err != nil || *f.ROE != 0.2 || f.DebtToEquity != nil || f.MarketCap != 1e12 || f.Sector != "Technology" {
		t.Fatal(f, err)
	}
	if _, err := c.Fundamentals(ctx, "B.NS"); err != market.ErrNoData {
		t.Fatal("empty")
	}
	if f, _ := c.Fundamentals(ctx, "C.NS"); f.MarketCap != 0 {
		t.Fatal("no cap")
	}
	if _, err := c.Fundamentals(ctx, "Z.NS"); err == nil {
		t.Fatal("404")
	}
	c.Hosts = []string{"::bad"}
	if _, err := c.TopMovers(ctx, market.ScreenerQuery{}); err == nil {
		t.Fatal("bad host")
	}
	if _, err := c.Search(ctx, "x"); err == nil {
		t.Fatal("bad host")
	}
}

func TestDoErrors(t *testing.T) {
	c := New()
	if err := c.do(context.Background(), "GET", "http://x", make(chan int), nil); err == nil {
		t.Fatal("unencodable body")
	}
	c.HTTP.Timeout = 1
	if err := c.do(context.Background(), "GET", "http://127.0.0.1:1", nil, nil); err == nil {
		t.Fatal("refused")
	}
}

func TestRound2(t *testing.T) {
	if round2(1.005) != 1.01 && round2(1.005) != 1 {
		t.Fatal("round")
	}
	if round2(-1.236) != -1.24 || round2(2.344) != 2.34 {
		t.Fatal(round2(-1.236))
	}
}
