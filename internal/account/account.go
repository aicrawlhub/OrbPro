// Package account manages sign-in, the device id, the licence and pricing.
//
// Everything is checked on the device. The only network calls are:
//   - GET the signed pricing file from the bucket (PricingURL), and
//   - POST to the small activation endpoint (APIBase) to exchange a paid
//     subscription for a signed licence, and to refresh it on renewal.
//
// With neither configured the app still works: Free plan, built-in pricing,
// and licence keys can be pasted by hand.
package account

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/config"
	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
)

// ErrNotConfigured means no activation endpoint was built into the app.
var ErrNotConfigured = errors.New("account: online activation is not configured in this build; paste a licence key instead")

// Remote is the publisher's minimal backend.
type Remote interface {
	FetchPricing(ctx context.Context) (string, error)
	Activate(ctx context.Context, email, subscriptionID, deviceID string) (string, error)
	Refresh(ctx context.Context, licenceID, deviceID string) (string, error)
}

// HTTPRemote talks to the bucket and the activation endpoint.
type HTTPRemote struct {
	PricingURL string // e.g. https://<bucket-domain>/pricing.json
	APIBase    string // e.g. https://<worker-domain>
	HTTP       *http.Client
}

func (r HTTPRemote) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

// FetchPricing downloads the signed pricing envelope.
func (r HTTPRemote) FetchPricing(ctx context.Context) (string, error) {
	if r.PricingURL == "" {
		return "", ErrNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.PricingURL, nil)
	if err != nil {
		return "", err
	}
	return r.read(req)
}

// Activate exchanges a subscription for a device-bound licence.
func (r HTTPRemote) Activate(ctx context.Context, email, sub, device string) (string, error) {
	return r.post(ctx, "/v1/activate", map[string]string{"email": email, "subscription_id": sub, "device_id": device})
}

// Refresh fetches a renewed licence.
func (r HTTPRemote) Refresh(ctx context.Context, id, device string) (string, error) {
	return r.post(ctx, "/v1/refresh", map[string]string{"licence_id": id, "device_id": device})
}

func (r HTTPRemote) post(ctx context.Context, path string, body map[string]string) (string, error) {
	if r.APIBase == "" {
		return "", ErrNotConfigured
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(r.APIBase, "/")+path, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	return r.read(req)
}

func (r HTTPRemote) read(req *http.Request) (string, error) {
	resp, err := r.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("account: %s: %d %s", req.URL.Path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return string(b), nil
}

// Session is the remembered sign-in.
type Session struct {
	Email    string    `json:"email"`
	Remember bool      `json:"remember"`
	At       time.Time `json:"at"`
}

// Manager owns the account state for one device.
type Manager struct {
	Dir       string
	PublicKey string
	Remote    Remote
	Now       func() time.Time

	mu       sync.Mutex
	deviceID string
	session  *Session
	lic      string
	pricing  licence.Pricing
}

// NewManager loads the device id, session, licence and cached pricing from dir.
func NewManager(dir, pubKey string, remote Remote, now func() time.Time) (*Manager, error) {
	m := &Manager{Dir: dir, PublicKey: pubKey, Remote: remote, Now: now, pricing: licence.DefaultPricing()}
	if err := m.loadDevice(); err != nil {
		return nil, err
	}
	var s Session
	if readJSON(m.path("session.json"), &s) == nil && s.Email != "" && s.Remember {
		m.session = &s
	}
	if b, err := os.ReadFile(m.path("licence.key")); err == nil {
		m.lic = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(m.path("pricing.json")); err == nil {
		var p licence.Pricing
		if licence.Open(string(b), pubKey, &p) == nil {
			m.pricing = p
		}
	}
	return m, nil
}

func (m *Manager) path(n string) string { return filepath.Join(m.Dir, n) }

func (m *Manager) loadDevice() error {
	p := m.path("device.id")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		m.deviceID = strings.TrimSpace(string(b))
		return nil
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	host, _ := os.Hostname()
	sum := sha256.Sum256(append(buf, []byte(host)...))
	m.deviceID = hex.EncodeToString(sum[:16])
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(m.deviceID), 0o600)
}

// DeviceID is this installation's stable anonymous id.
func (m *Manager) DeviceID() string { return m.deviceID }

// SignIn records the user's email. With remember=false the session lasts only
// for this run (spec: "Keep me signed in on this device").
func (m *Manager) SignIn(email string, remember bool) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || strings.ContainsAny(email, " \t") {
		return errors.New("account: enter a valid email address")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.session = &Session{Email: email, Remember: remember, At: m.Now()}
	if remember {
		return config.WriteJSON(m.path("session.json"), m.session)
	}
	_ = os.Remove(m.path("session.json"))
	return nil
}

// SignOut forgets the session (the licence stays so the user can sign back in).
func (m *Manager) SignOut() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.session = nil
	if err := os.Remove(m.path("session.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Session returns the current sign-in or nil.
func (m *Manager) Session() *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == nil {
		return nil
	}
	s := *m.session
	return &s
}

// Entitlement evaluates the stored licence now.
func (m *Manager) Entitlement() licence.Entitlement {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.entitlement()
}

func (m *Manager) entitlement() licence.Entitlement {
	if m.lic == "" {
		return licence.Entitlement{Plan: licence.PlanFree}
	}
	now := m.Now()
	l, err := licence.Verify(m.lic, m.PublicKey, m.deviceID, now)
	if err != nil {
		return licence.Entitlement{Plan: licence.PlanFree, Email: l.Email, ExpiresAt: l.ExpiresAt, Reason: err.Error()}
	}
	if l.Plan != licence.PlanPro {
		return licence.Entitlement{Plan: licence.PlanFree, Email: l.Email, ExpiresAt: l.ExpiresAt}
	}
	return licence.Entitlement{Plan: licence.PlanPro, Email: l.Email, ExpiresAt: l.ExpiresAt, InGrace: licence.InGrace(l, now)}
}

// ApplyKey stores a pasted licence key after verifying it.
func (m *Manager) ApplyKey(key string) (licence.Entitlement, error) {
	key = strings.TrimSpace(key)
	if _, err := licence.Verify(key, m.PublicKey, m.deviceID, m.Now()); err != nil {
		return licence.Entitlement{Plan: licence.PlanFree}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.WriteFile(m.path("licence.key"), []byte(key), 0o600); err != nil {
		return licence.Entitlement{}, err
	}
	m.lic = key
	return m.entitlement(), nil
}

// Activate asks the backend for a licence for this device and stores it.
func (m *Manager) Activate(ctx context.Context, email, subscriptionID string) (licence.Entitlement, error) {
	if m.Remote == nil {
		return licence.Entitlement{Plan: licence.PlanFree}, ErrNotConfigured
	}
	key, err := m.Remote.Activate(ctx, strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(subscriptionID), m.deviceID)
	if err != nil {
		return licence.Entitlement{Plan: licence.PlanFree}, err
	}
	return m.ApplyKey(key)
}

// Refresh renews the licence online when it is within 3 days of expiry.
// Failures are ignored by callers: the offline grace keeps PRO working.
func (m *Manager) Refresh(ctx context.Context) (bool, error) {
	m.mu.Lock()
	cur := m.lic
	m.mu.Unlock()
	if cur == "" || m.Remote == nil {
		return false, nil
	}
	var l licence.Licence
	if err := licence.Open(cur, m.PublicKey, &l); err != nil {
		return false, err
	}
	if m.Now().Before(l.ExpiresAt.Add(-72 * time.Hour)) {
		return false, nil
	}
	key, err := m.Remote.Refresh(ctx, l.ID, m.deviceID)
	if err != nil {
		return false, err
	}
	if _, err := m.ApplyKey(key); err != nil {
		return false, err
	}
	return true, nil
}

// Pricing returns the current pricing (signed file, cache or built-in default).
func (m *Manager) Pricing() licence.Pricing {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pricing
}

// UpdatePricing downloads the signed pricing file and caches it when valid and newer.
func (m *Manager) UpdatePricing(ctx context.Context) error {
	if m.Remote == nil {
		return ErrNotConfigured
	}
	raw, err := m.Remote.FetchPricing(ctx)
	if err != nil {
		return err
	}
	var p licence.Pricing
	if err := licence.Open(raw, m.PublicKey, &p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.Version < m.pricing.Version {
		return nil
	}
	m.pricing = p
	return os.WriteFile(m.path("pricing.json"), []byte(raw), 0o600)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
