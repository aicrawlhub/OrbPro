package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
	"github.com/Artificial-Unintellegence/OrbPro/internal/update"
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

func TestUpdateManifest(t *testing.T) {
	pub, priv, _ := licence.GenerateKey()
	env := func(k string) string { return map[string]string{"UPDATE_SIGNING_KEY": priv}[k] }
	now := func() time.Time { return time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) }
	dir := t.TempDir()
	names := []string{"StockPro-0.2.0-windows-amd64-setup.exe", "StockPro-0.2.0-windows-386-setup.exe", "StockPro-0.2.0-windows-arm64-setup.exe",
		"StockPro-0.2.0-macos-universal.dmg", "stockpro_0.2.0_amd64.deb", "stockpro_0.2.0_arm64.deb", "notes.txt"}
	var files []string
	for _, n := range names {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte(n), 0o600)
		files = append(files, p)
	}
	var out bytes.Buffer
	args := append([]string{"update", "-version", "0.2.0", "-base", "https://dl.example/v0.2.0/", "-notes", "hi"}, files...)
	if err := run(args, env, now, &out); err != nil {
		t.Fatal(err)
	}
	var m update.Manifest
	if err := licence.Open(out.String(), pub, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != "0.2.0" || len(m.Assets) != 6 || m.Assets["darwin-universal"].URL != "https://dl.example/v0.2.0/StockPro-0.2.0-macos-universal.dmg" ||
		len(m.Assets["linux-amd64"].SHA256) != 64 || m.Assets["windows-386"].Size != int64(len(names[1])) {
		t.Fatalf("%+v", m)
	}
	for _, bad := range [][]string{
		{"update", "-bogus"},
		{"update", "-version", "1", "-base", "http://insecure", files[0]},
		{"update", "-version", "1", "-base", "https://x"},
		{"update", "-version", "1", "-base", "https://x", files[6]},
		{"update", "-version", "1", "-base", "https://x", filepath.Join(dir, "missing.dmg")},
	} {
		if run(bad, env, now, &out) == nil {
			t.Errorf("expected error for %v", bad)
		}
	}
	if run([]string{"update", "-version", "1", "-base", "https://x", files[0]}, func(string) string { return "" }, now, &out) == nil {
		t.Error("expected key error")
	}
}
