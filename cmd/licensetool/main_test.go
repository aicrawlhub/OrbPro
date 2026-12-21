package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
)

func TestLicensetool(t *testing.T) {
	pub, priv, _ := licence.GenerateKey()
	env := func(k string) string {
		return map[string]string{"STOCKPRO_SIGNING_KEY": priv, "STOCKPRO_PUBLIC_KEY": pub}[k]
	}
	now := func() time.Time { return time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) }
	var out bytes.Buffer

	if err := run([]string{"keygen"}, env, now, &out); err != nil || !strings.Contains(out.String(), "PUBLIC") {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"licence", "-email", "A@B.in", "-days", "31", "-device", "dev"}, env, now, &out); err != nil {
		t.Fatal(err)
	}
	l, err := licence.Verify(strings.TrimSpace(out.String()), pub, "dev", now())
	if err != nil || l.Email != "a@b.in" || l.Plan != "PRO" || !l.ExpiresAt.Equal(now().AddDate(0, 0, 31)) {
		t.Fatal(l, err)
	}
	f := filepath.Join(t.TempDir(), "lic")
	os.WriteFile(f, out.Bytes(), 0o600)
	out.Reset()
	if err := run([]string{"verify", "-file", f}, env, now, &out); err != nil || !strings.Contains(out.String(), "valid signature") {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"pricing", "-version", "3", "-price", "149", "-checkout", "https://pay.example"}, env, now, &out); err != nil {
		t.Fatal(err)
	}
	var p licence.Pricing
	if err := licence.Open(out.String(), pub, &p); err != nil || p.Version != 3 || p.PriceINR != 149 || p.CheckoutURL != "https://pay.example" {
		t.Fatal(p, err)
	}

	noKey := func(string) string { return "" }
	for _, bad := range []struct {
		args []string
		env  func(string) string
	}{
		{nil, env},
		{[]string{"nope"}, env},
		{[]string{"licence", "-email", "x"}, env},
		{[]string{"licence", "-bogus"}, env},
		{[]string{"licence", "-email", "a@b.in"}, noKey},
		{[]string{"pricing", "-bogus"}, env},
		{[]string{"pricing"}, noKey},
		{[]string{"verify", "-bogus"}, env},
		{[]string{"verify", "-file", filepath.Join(t.TempDir(), "missing")}, env},
		{[]string{"verify", "-file", f}, noKey},
	} {
		if run(bad.args, bad.env, now, &out) == nil {
			t.Errorf("expected error for %v", bad.args)
		}
	}
}
