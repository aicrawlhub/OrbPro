// Package telemetry queues anonymous usage events and uploads them in batches,
// only after the user consents and only when an upload endpoint is configured.
//
// Events carry the anonymous device id, app version, OS, an event name and a
// few numbers. No email, symbols watched, trades or settings are sent.
package telemetry

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"
)

// Event is one usage record.
type Event struct {
	At      time.Time          `json:"at"`
	Name    string             `json:"name"`
	Device  string             `json:"device"`
	Version string             `json:"version"`
	OS      string             `json:"os"`
	Plan    string             `json:"plan"`
	Nums    map[string]float64 `json:"nums,omitempty"`
}

// MaxQueued caps the on-disk queue so an offline machine never grows it without bound.
const MaxQueued = 2000

// Client queues to a JSON-lines file and uploads to Endpoint.
type Client struct {
	Path     string
	Endpoint string // POST target, e.g. https://<worker-domain>/v1/telemetry; empty disables upload
	Consent  func() bool
	HTTP     *http.Client
	Base     Event // Device, Version, OS, Plan filled for every event
	Now      func() time.Time
	mu       sync.Mutex
}

// Track appends an event when the user has consented.
func (c *Client) Track(name string, nums map[string]float64) error {
	if c.Consent == nil || !c.Consent() {
		return nil
	}
	e := c.Base
	e.At, e.Name, e.Nums = c.Now().UTC(), name, nums
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	lines, _ := c.read()
	if len(lines) >= MaxQueued {
		lines = lines[len(lines)-MaxQueued+1:]
		lines = append(lines, string(b))
		return c.write(lines)
	}
	f, err := os.OpenFile(c.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// Flush uploads queued events as one JSON array and clears them on success.
// It returns how many were sent.
func (c *Client) Flush(ctx context.Context) (int, error) {
	if c.Endpoint == "" || c.Consent == nil || !c.Consent() {
		return 0, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	lines, err := c.read()
	if err != nil || len(lines) == 0 {
		return 0, nil
	}
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, l := range lines {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(l)
	}
	buf.WriteByte(']')
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, &buf)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return 0, fmt.Errorf("telemetry: upload returned %d", resp.StatusCode)
	}
	return len(lines), os.Remove(c.Path)
}

// Discard deletes the queue (used when the user withdraws consent).
func (c *Client) Discard() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.Remove(c.Path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *Client) read() ([]string, error) {
	f, err := os.Open(c.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := sc.Text(); l != "" {
			out = append(out, l)
		}
	}
	return out, sc.Err()
}

func (c *Client) write(lines []string) error {
	var buf bytes.Buffer
	for _, l := range lines {
		buf.WriteString(l)
		buf.WriteByte('\n')
	}
	return os.WriteFile(c.Path, buf.Bytes(), 0o600)
}
