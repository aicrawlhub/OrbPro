package licence

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func keys(t *testing.T) (string, string) {
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestSignOpen(t *testing.T) {
	pub, priv := keys(t)
	env, err := Sign(map[string]int{"a": 1}, priv)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]int
	if err := Open(env, pub, &v); err != nil || v["a"] != 1 {
		t.Fatal(v, err)
	}
	key, err := Key(env)
	if err != nil || strings.HasPrefix(key, "{") {
		t.Fatal(key, err)
	}
	if err := Open("  "+key+"\n", pub, &v); err != nil {
		t.Fatal("compact key", err)
	}
	if _, err := Key("nope"); err != ErrMalformed {
		t.Fatal("bad key")
	}
	if _, err := Sign(1, "bad"); err == nil {
		t.Fatal("bad private key")
	}
	if _, err := Sign(make(chan int), priv); err == nil {
		t.Fatal("unencodable")
	}
	other, _ := keys(t)
	cases := map[string]struct {
		data, pub string
		want      error
	}{
		"no key":     {env, "", ErrNoKey},
		"short key":  {env, base64.StdEncoding.EncodeToString([]byte("x")), ErrNoKey},
		"bad json":   {"{x", pub, ErrMalformed},
		"no dot":     {"abc", pub, ErrMalformed},
		"bad base64": {"!!.!!", pub, ErrMalformed},
		"wrong key":  {env, other, ErrSignature},
		"not json":   {signRaw(t, priv, "notjson"), pub, ErrMalformed},
	}
	for name, c := range cases {
		if err := Open(c.data, c.pub, &v); err != c.want {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// signRaw signs a payload that is not JSON.
func signRaw(t *testing.T, priv, payload string) string {
	env, err := Sign(payload, priv) // a JSON string
	if err != nil {
		t.Fatal(err)
	}
	// Opening a JSON string into a struct fails as malformed.
	return env
}

func TestVerify(t *testing.T) {
	pub, priv := keys(t)
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	l := Licence{ID: "1", Email: "a@b.c", Plan: PlanPro, DeviceID: "dev", ExpiresAt: now.Add(24 * time.Hour)}
	env, _ := Sign(l, priv)
	if got, err := Verify(env, pub, "dev", now); err != nil || got.Email != "a@b.c" {
		t.Fatal(err)
	}
	if _, err := Verify(env, pub, "other", now); err != ErrDevice {
		t.Fatal("device")
	}
	if _, err := Verify(env, pub, "dev", now.Add(24*time.Hour+OfflineGrace+time.Second)); err != ErrExpired {
		t.Fatal("expired")
	}
	if _, err := Verify(env, "", "dev", now); err != ErrNoKey {
		t.Fatal("no key")
	}
	if !InGrace(l, now.Add(48*time.Hour)) || InGrace(l, now) || InGrace(l, now.Add(200*time.Hour)) {
		t.Fatal("grace")
	}
}

func TestPricing(t *testing.T) {
	p := DefaultPricing()
	if p.Total() != 99 || p.Label() != "₹99/month" {
		t.Fatal(p.Total(), p.Label())
	}
	withGST := p
	withGST.GSTPct = 18
	if withGST.Total() != 116.82 || withGST.Label() != "₹99 + GST (₹116.82/month)" {
		t.Fatal(withGST.Total(), withGST.Label())
	}
	if !p.IsPro(FeatureMTFRadar) || !p.IsPro(FeatureIndicators) || !p.IsPro(FeatureBreakout) || !p.IsPro(FeatureTopPick) || p.IsPro("other") {
		t.Fatal("is pro")
	}
	free := Entitlement{Plan: PlanFree}
	if free.Allows(FeatureScaleOut, p) || !free.Allows("other", p) || !(Entitlement{Plan: PlanPro}).Allows(FeatureScaleOut, p) {
		t.Fatal("allows")
	}
}
