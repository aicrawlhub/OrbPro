package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.CapitalINR != 100000 || d.MaxRiskINR != 1000 || d.Universe[0] != "RELIANCE.NS" || len(d.Universe) != len(DefaultUniverse) || d.TelemetryConsent != nil {
		t.Fatalf("%+v", d)
	}
}

func TestDir(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "home")
	t.Setenv("STOCKPRO_HOME", tmp)
	if d, err := Dir(); err != nil || d != tmp {
		t.Fatal(d, err)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatal("not created")
	}
	t.Setenv("STOCKPRO_HOME", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	if d, err := Dir(); err != nil || filepath.Base(d) != "StockPro" {
		t.Fatal(d, err)
	}
}

func TestStore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "settings.json")
	st := Open(p)
	if st.Get().TopN != 25 {
		t.Fatal("defaults")
	}
	if err := st.Update(func(s *Settings) { s.Theme = "light"; s.UserScripts = append(s.UserScripts, "X.NS") }); err != nil {
		t.Fatal(err)
	}
	g := st.Get()
	g.UserScripts[0] = "mutated"
	again := Open(p).Get()
	if again.Theme != "light" || again.UserScripts[0] != "X.NS" || again.TopN != 25 {
		t.Fatalf("%+v", again)
	}
	// Partial file keeps defaults for missing fields; corrupt file falls back to defaults.
	os.WriteFile(p, []byte(`{"capital_inr": 5}`), 0o600)
	if s := Open(p).Get(); s.CapitalINR != 5 || s.MaxRiskINR != 1000 {
		t.Fatal("partial")
	}
	os.WriteFile(p, []byte(`{bad`), 0o600)
	if Open(p).Get().CapitalINR != 100000 {
		t.Fatal("corrupt")
	}
	bad := Open("")
	if bad.Update(func(*Settings) {}) == nil {
		t.Fatal("empty path should fail")
	}
}

func TestWriteJSONErrors(t *testing.T) {
	if WriteJSON(filepath.Join(t.TempDir(), "x.json"), make(chan int)) == nil {
		t.Fatal("unencodable")
	}
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o600)
	if WriteJSON(filepath.Join(file, "x", "y.json"), 1) == nil {
		t.Fatal("parent is a file")
	}
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "y.json.tmp"), 0o700)
	if WriteJSON(filepath.Join(dir, "y.json"), 1) == nil {
		t.Fatal("tmp is a directory")
	}
}
