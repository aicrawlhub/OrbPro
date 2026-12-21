package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
	"github.com/Artificial-Unintellegence/OrbPro/internal/update"
)

func TestSelfUpdate(t *testing.T) {
	e := newEnv(t, false)
	a := e.a

	// Not configured: nothing offered, no error; nothing to apply.
	if av, err := a.CheckUpdate(); av != nil || err != nil {
		t.Fatal(av, err)
	}
	if err := a.ApplyUpdate(); err == nil {
		t.Fatal("want no update")
	}
	a.d.Updater = &update.Updater{}
	if av, err := a.CheckUpdate(); av != nil || err != nil {
		t.Fatal(av, err)
	}

	body := []byte("setup")
	sum := sha256.Sum256(body)
	pub, priv, _ := licence.GenerateKey()
	var manifest string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/update.json" {
			w.Write([]byte(manifest))
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	m := update.Manifest{Version: "9.0.0", Assets: map[string]update.Asset{
		"windows-amd64": {URL: srv.URL + "/setup.exe", SHA256: hex.EncodeToString(sum[:]), Size: 5}}}
	manifest, _ = licence.Sign(m, priv)
	a.d.Updater = &update.Updater{URL: srv.URL + "/update.json", PublicKey: pub, Current: "0.1.0",
		Platform: "windows-amd64", Dir: t.TempDir()}

	var installed string
	a.d.Install = func(p string) error { installed = p; return errors.New("installer failed") }
	av, err := a.CheckUpdate()
	if err != nil || av == nil || av.Version != "9.0.0" {
		t.Fatal(av, err)
	}
	if err := a.ApplyUpdate(); err == nil || installed == "" || e.h.quit {
		t.Fatal("install error should be returned without quitting", err)
	}
	a.d.Install = func(p string) error { return nil }
	if err := a.ApplyUpdate(); err != nil || !e.h.quit {
		t.Fatal(err, e.h.quit)
	}
	if e.h.count("update:status") < 2 {
		t.Fatal("status events")
	}

	// Busy guard.
	a.updating = true
	if err := a.ApplyUpdate(); err == nil || err.Error() != "an update is already in progress" {
		t.Fatal(err)
	}
	a.updating = false

	// Download failure (bad checksum).
	body = []byte("other")
	if err := a.ApplyUpdate(); err == nil {
		t.Fatal("want checksum error")
	}

	// Server failure surfaces from CheckUpdate.
	a.d.Updater.URL = srv.URL + "/missing"
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	if _, err := a.CheckUpdate(); err == nil {
		t.Fatal("want error")
	}

	// Housekeeping emits "update" when one is available.
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(manifest)) })
	a.housekeepDur = time.Hour
	go a.housekeeping(a.ctx)
	deadline := time.Now().Add(5 * time.Second)
	for e.h.count("update") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no update event")
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.cancel()
}
