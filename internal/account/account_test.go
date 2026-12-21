package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
)

var now = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

type fakeRemote struct {
	pricing, key string
	err          error
	calls        int
}

func (f *fakeRemote) FetchPricing(context.Context) (string, error) { return f.pricing, f.err }
func (f *fakeRemote) Activate(_ context.Context, email, sub, dev string) (string, error) {
	f.calls++
	return f.key, f.err
}
func (f *fakeRemote) Refresh(context.Context, string, string) (string, error) {
	f.calls++
	return f.key, f.err
}

func setup(t *testing.T) (pub, priv, dir string) {
	pub, priv, _ = licence.GenerateKey()
	return pub, priv, t.TempDir()
}

func lic(t *testing.T, priv, plan, dev string, exp time.Time) string {
	env, err := licence.Sign(licence.Licence{ID: "L1", Email: "a@b.in", Plan: plan, DeviceID: dev, ExpiresAt: exp}, priv)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := licence.Key(env)
	return k
}

func TestDeviceAndSession(t *testing.T) {
	pub, _, dir := setup(t)
	m, err := NewManager(dir, pub, nil, func() time.Time { return now })
	if err != nil || len(m.DeviceID()) != 32 {
		t.Fatal(m.DeviceID(), err)
	}
	m2, _ := NewManager(dir, pub, nil, time.Now)
	if m2.DeviceID() != m.DeviceID() {
		t.Fatal("device id not stable")
	}
	if m.SignIn("bad", true) == nil || m.SignIn("a b@c", true) == nil {
		t.Fatal("invalid email accepted")
	}
	if err := m.SignIn(" A@B.in ", true); err != nil || m.Session().Email != "a@b.in" {
		t.Fatal(err)
	}
	m3, _ := NewManager(dir, pub, nil, time.Now)
	if m3.Session() == nil {
		t.Fatal("remembered session lost")
	}
	m3.SignIn("x@y.z", false)
	m4, _ := NewManager(dir, pub, nil, time.Now)
	if m4.Session() != nil {
		t.Fatal("unremembered session persisted")
	}
	if err := m3.SignOut(); err != nil || m3.Session() != nil {
		t.Fatal("sign out")
	}
	if err := m3.SignOut(); err != nil {
		t.Fatal("second sign out")
	}
}

func TestNewManagerErrors(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o600)
	if _, err := NewManager(filepath.Join(f, "sub"), "", nil, time.Now); err == nil {
		t.Fatal("dir under a file should fail")
	}
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "device.id"), 0o700)
	if _, err := NewManager(dir, "", nil, time.Now); err == nil {
		t.Fatal("device.id as dir should fail")
	}
}

func TestLicence(t *testing.T) {
	pub, priv, dir := setup(t)
	m, _ := NewManager(dir, pub, nil, func() time.Time { return now })
	if m.Entitlement().Plan != licence.PlanFree {
		t.Fatal("free by default")
	}
	if _, err := m.ApplyKey("junk"); err == nil {
		t.Fatal("junk key")
	}
	if _, err := m.ApplyKey(lic(t, priv, licence.PlanPro, "other", now.Add(time.Hour))); err != licence.ErrDevice {
		t.Fatal("other device")
	}
	e, err := m.ApplyKey(lic(t, priv, licence.PlanPro, m.DeviceID(), now.Add(24*time.Hour)))
	if err != nil || e.Plan != licence.PlanPro || e.InGrace {
		t.Fatal(e, err)
	}
	m2, _ := NewManager(dir, pub, nil, func() time.Time { return now.Add(48 * time.Hour) })
	if e := m2.Entitlement(); e.Plan != licence.PlanPro || !e.InGrace {
		t.Fatalf("grace %+v", e)
	}
	m3, _ := NewManager(dir, pub, nil, func() time.Time { return now.Add(200 * time.Hour) })
	if e := m3.Entitlement(); e.Plan != licence.PlanFree || e.Reason == "" {
		t.Fatalf("expired %+v", e)
	}
	free := lic(t, priv, licence.PlanFree, "", now.Add(time.Hour))
	if e, _ := m.ApplyKey(free); e.Plan != licence.PlanFree || e.Email != "a@b.in" {
		t.Fatal("free licence")
	}
	os.RemoveAll(dir)
	if _, err := m.ApplyKey(free); err == nil {
		t.Fatal("write failure")
	}
}

func TestActivateRefresh(t *testing.T) {
	pub, priv, dir := setup(t)
	clock := now
	r := &fakeRemote{}
	m, _ := NewManager(dir, pub, r, func() time.Time { return clock })
	none, _ := NewManager(t.TempDir(), pub, nil, time.Now)
	if _, err := none.Activate(context.Background(), "a", "b"); err != ErrNotConfigured {
		t.Fatal("no remote")
	}
	if ok, err := none.Refresh(context.Background()); ok || err != nil {
		t.Fatal("refresh without licence")
	}
	r.err = errors.New("down")
	if _, err := m.Activate(context.Background(), "a@b.in", "sub"); err == nil {
		t.Fatal("remote error")
	}
	r.err = nil
	r.key = lic(t, priv, licence.PlanPro, m.DeviceID(), now.Add(10*24*time.Hour))
	if e, err := m.Activate(context.Background(), "a@b.in", "sub"); err != nil || e.Plan != licence.PlanPro {
		t.Fatal(e, err)
	}
	r.calls = 0
	if ok, _ := m.Refresh(context.Background()); ok || r.calls != 0 {
		t.Fatal("refresh too early")
	}
	clock = now.Add(8 * 24 * time.Hour)
	r.key = lic(t, priv, licence.PlanPro, m.DeviceID(), now.Add(40*24*time.Hour))
	if ok, err := m.Refresh(context.Background()); !ok || err != nil {
		t.Fatal("refresh", err)
	}
	clock = now.Add(39 * 24 * time.Hour)
	r.err = errors.New("offline")
	if _, err := m.Refresh(context.Background()); err == nil {
		t.Fatal("remote error")
	}
	r.err = nil
	r.key = "junk"
	if _, err := m.Refresh(context.Background()); err == nil {
		t.Fatal("bad renewed key")
	}
	bad, _ := NewManager(t.TempDir(), pub, r, time.Now)
	bad.lic = "garbage"
	if _, err := bad.Refresh(context.Background()); err == nil {
		t.Fatal("stored licence unreadable")
	}
}

func TestPricing(t *testing.T) {
	pub, priv, dir := setup(t)
	r := &fakeRemote{}
	m, _ := NewManager(dir, pub, r, time.Now)
	if m.Pricing().PriceINR != 99 {
		t.Fatal("default pricing")
	}
	sign := func(v int, price float64) string {
		s, _ := licence.Sign(licence.Pricing{Version: v, PriceINR: price, GSTPct: 18}, priv)
		return s
	}
	r.pricing = sign(2, 149)
	if err := m.UpdatePricing(context.Background()); err != nil || m.Pricing().PriceINR != 149 {
		t.Fatal(err)
	}
	r.pricing = sign(1, 49)
	if m.UpdatePricing(context.Background()); m.Pricing().PriceINR != 149 {
		t.Fatal("older pricing applied")
	}
	m2, _ := NewManager(dir, pub, nil, time.Now)
	if m2.Pricing().PriceINR != 149 {
		t.Fatal("cached pricing not loaded")
	}
	if m2.UpdatePricing(context.Background()) != ErrNotConfigured {
		t.Fatal("no remote")
	}
	r.pricing = "tampered"
	if m.UpdatePricing(context.Background()) == nil {
		t.Fatal("unsigned pricing accepted")
	}
	r.err = errors.New("x")
	if m.UpdatePricing(context.Background()) == nil {
		t.Fatal("fetch error")
	}
}

func TestHTTPRemote(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pricing.json":
			w.Write([]byte("P"))
		case "/v1/activate", "/v1/refresh":
			if r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte("K"))
		default:
			http.Error(w, "nope", 404)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	r := HTTPRemote{PricingURL: srv.URL + "/pricing.json", APIBase: srv.URL + "/"}
	if v, err := r.FetchPricing(ctx); v != "P" || err != nil {
		t.Fatal(v, err)
	}
	if v, err := r.Activate(ctx, "a", "b", "c"); v != "K" || err != nil {
		t.Fatal(v, err)
	}
	if v, err := r.Refresh(ctx, "a", "b"); v != "K" || err != nil {
		t.Fatal(v, err)
	}
	if _, err := (HTTPRemote{PricingURL: srv.URL + "/missing"}).FetchPricing(ctx); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
	if _, err := (HTTPRemote{}).FetchPricing(ctx); err != ErrNotConfigured {
		t.Fatal("no url")
	}
	if _, err := (HTTPRemote{}).Activate(ctx, "", "", ""); err != ErrNotConfigured {
		t.Fatal("no api")
	}
	if _, err := (HTTPRemote{PricingURL: "::bad"}).FetchPricing(ctx); err == nil {
		t.Fatal("bad url")
	}
	if _, err := (HTTPRemote{APIBase: "::bad"}).Refresh(ctx, "", ""); err == nil {
		t.Fatal("bad api url")
	}
	if _, err := (HTTPRemote{PricingURL: "http://127.0.0.1:1/x"}).FetchPricing(ctx); err == nil {
		t.Fatal("connection refused")
	}
	if (HTTPRemote{HTTP: http.DefaultClient}).client() != http.DefaultClient {
		t.Fatal("custom client")
	}
}
