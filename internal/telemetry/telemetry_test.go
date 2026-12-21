package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func client(t *testing.T, consent bool, endpoint string) *Client {
	return &Client{
		Path: filepath.Join(t.TempDir(), "q.jsonl"), Endpoint: endpoint,
		Consent: func() bool { return consent }, Base: Event{Device: "d", Version: "v", OS: "o", Plan: "FREE"},
		Now: func() time.Time { return time.Unix(0, 0) },
	}
}

func TestNoConsent(t *testing.T) {
	c := client(t, false, "http://x")
	if err := c.Track("e", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.Path); !os.IsNotExist(err) {
		t.Fatal("queued without consent")
	}
	if n, _ := c.Flush(context.Background()); n != 0 {
		t.Fatal("flushed without consent")
	}
	c.Consent = nil
	if c.Track("e", nil) != nil {
		t.Fatal("nil consent")
	}
}

func TestTrackFlush(t *testing.T) {
	var got []Event
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = nil
		json.Unmarshal(b, &got)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	c := client(t, true, srv.URL)
	if n, err := c.Flush(context.Background()); n != 0 || err != nil {
		t.Fatal("empty queue")
	}
	c.Track("scan", map[string]float64{"n": 25})
	c.Track("open", nil)
	status = 500
	if _, err := c.Flush(context.Background()); err == nil {
		t.Fatal("server error")
	}
	status = 200
	n, err := c.Flush(context.Background())
	if err != nil || n != 2 || len(got) != 2 || got[0].Name != "scan" || got[0].Device != "d" || got[0].Nums["n"] != 25 {
		t.Fatal(n, err, got)
	}
	if _, err := os.Stat(c.Path); !os.IsNotExist(err) {
		t.Fatal("queue not cleared")
	}
	c.Track("x", nil)
	c.Endpoint = "::bad"
	if _, err := c.Flush(context.Background()); err == nil {
		t.Fatal("bad endpoint")
	}
	c.Endpoint = "http://127.0.0.1:1"
	c.HTTP = &http.Client{Timeout: time.Second}
	if _, err := c.Flush(context.Background()); err == nil {
		t.Fatal("refused")
	}
	if err := c.Discard(); err != nil || c.Discard() != nil {
		t.Fatal("discard")
	}
}

func TestCap(t *testing.T) {
	c := client(t, true, "")
	lines := make([]string, MaxQueued)
	for i := range lines {
		lines[i] = `{"name":"old"}`
	}
	c.write(lines)
	if err := c.Track("new", nil); err != nil {
		t.Fatal(err)
	}
	got, _ := c.read()
	if len(got) != MaxQueued || !strings.Contains(got[len(got)-1], `"new"`) {
		t.Fatal(len(got))
	}
	if n, _ := c.Flush(context.Background()); n != 0 {
		t.Fatal("no endpoint must not upload")
	}
}

func TestErrors(t *testing.T) {
	c := client(t, true, "")
	if c.Track("x", map[string]float64{"bad": nan()}) == nil {
		t.Fatal("NaN cannot be encoded")
	}
	c.Path = filepath.Join(t.TempDir(), "missing", "q.jsonl")
	if c.Track("x", nil) == nil {
		t.Fatal("missing dir")
	}
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "f"), nil, 0o600)
	c.Path = filepath.Join(d, "f", "q")
	if c.Discard() == nil {
		t.Fatal("discard error")
	}
}

func nan() float64 { return math.NaN() }
