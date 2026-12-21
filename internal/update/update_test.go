package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.4", "0.1.3", true},
		{"v0.2.0", "0.1.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.1.3", "0.1.3", false},
		{"0.1.2", "0.1.3", false},
		{"0.1.0", "0.1.0-dev", true},
		{"0.1.0-dev", "0.1.0", false},
		{"0.1", "0.0.9", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v", c.a, c.b, got)
		}
	}
	if Platform("darwin", "arm64") != "darwin-universal" || Platform("windows", "386") != "windows-386" {
		t.Fatal("platform")
	}
}

type fixture struct {
	srv      *httptest.Server
	pub      string
	manifest string
	status   int
	body     []byte
}

func newFixture(t *testing.T, version string) *fixture {
	t.Helper()
	pub, priv, _ := licence.GenerateKey()
	f := &fixture{pub: pub, status: 200, body: []byte("installer bytes")}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.status != 200 {
			w.WriteHeader(f.status)
			return
		}
		switch r.URL.Path {
		case "/update.json":
			w.Write([]byte(f.manifest))
		case "/StockPro-setup.exe":
			w.Write(f.body)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	sum := sha256.Sum256(f.body)
	m := Manifest{Version: version, Notes: "faster scans", PublishedAt: time.Now(), Assets: map[string]Asset{
		"windows-amd64": {URL: f.srv.URL + "/StockPro-setup.exe?x=1", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(f.body))},
		"linux-amd64":   {URL: f.srv.URL + "/StockPro-setup.exe", SHA256: "short"},
	}}
	f.manifest, _ = licence.Sign(m, priv)
	return f
}

func (f *fixture) updater(t *testing.T, platform string) *Updater {
	return &Updater{URL: f.srv.URL + "/update.json", PublicKey: f.pub, Current: "0.1.3", Platform: platform, Dir: filepath.Join(t.TempDir(), "updates")}
}

func TestCheckAndDownload(t *testing.T) {
	f := newFixture(t, "0.1.4")
	u := f.updater(t, "windows-amd64")
	ctx := context.Background()
	av, err := u.Check(ctx)
	if err != nil || av == nil || av.Version != "0.1.4" || av.Notes != "faster scans" || av.Size != 15 {
		t.Fatal(av, err)
	}
	p, err := u.Download(ctx, av)
	if err != nil || filepath.Base(p) != "StockPro-setup.exe" {
		t.Fatal(p, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "installer bytes" {
		t.Fatal("content")
	}

	// Current version: nothing to offer.
	u.Current = "0.1.4"
	if av2, err := u.Check(ctx); av2 != nil || err != nil {
		t.Fatal(av2, err)
	}
	u.Current = "0.1.3"

	// Platform without an asset, or with a bad checksum entry.
	for _, pl := range []string{"darwin-universal", "linux-amd64"} {
		if _, err := f.updater(t, pl).Check(ctx); !errors.Is(err, ErrNoAsset) {
			t.Fatal(pl, err)
		}
	}

	// Tampered download.
	f.body = []byte("tampered bytes!")
	if _, err := u.Download(ctx, av); !errors.Is(err, ErrChecksum) {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(u.Dir); len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}

	// Wrong key rejects the manifest.
	other, _, _ := licence.GenerateKey()
	bad := f.updater(t, "windows-amd64")
	bad.PublicKey = other
	if _, err := bad.Check(ctx); err == nil || !strings.Contains(err.Error(), "manifest rejected") {
		t.Fatal(err)
	}

	// Server errors.
	f.status = 500
	if _, err := u.Check(ctx); err == nil {
		t.Fatal("want http error")
	}
	if _, err := u.Download(ctx, av); err == nil {
		t.Fatal("want http error")
	}
}

func TestCheckErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := (&Updater{}).Check(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Fatal(err)
	}
	if _, err := (&Updater{}).Download(ctx, nil); !errors.Is(err, ErrNoAsset) {
		t.Fatal(err)
	}
	u := &Updater{URL: "http://127.0.0.1:1/x", PublicKey: "k", HTTP: &http.Client{Timeout: time.Second}}
	if _, err := u.Check(ctx); err == nil {
		t.Fatal("want dial error")
	}
	u.URL = "://bad"
	if _, err := u.Check(ctx); err == nil {
		t.Fatal("want url error")
	}

	// Download dir cannot be created, and asset URL without a file name.
	f := newFixture(t, "0.2.0")
	u2 := f.updater(t, "windows-amd64")
	av, _ := u2.Check(ctx)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o600)
	u2.Dir = filepath.Join(blocker, "sub")
	if _, err := u2.Download(ctx, av); err == nil {
		t.Fatal("want mkdir error")
	}
	u2.Dir = t.TempDir()
	av.asset.URL = f.srv.URL + "/"
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(f.body) })
	p, err := u2.Download(ctx, av)
	if err != nil || filepath.Base(p) != "StockPro-update" {
		t.Fatal(p, err)
	}
	// The final name is a directory: rename fails and the temp file is removed.
	os.Remove(p)
	os.Mkdir(p, 0o700)
	os.WriteFile(filepath.Join(p, "x"), nil, 0o600)
	if _, err := u2.Download(ctx, av); err == nil {
		t.Fatal("want rename error")
	}
	// Body cut short mid-download.
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("short"))
	})
	u2.Dir = t.TempDir()
	if _, err := u2.Download(ctx, av); err == nil {
		t.Fatal("want copy error")
	}
	// Default client is used when none is set.
	if (&Updater{}).client() == nil {
		t.Fatal("client")
	}
}

type fakeRunner struct {
	runs, starts []string
	failOn       string
	onRun        func(name string, args []string)
}

func (f *fakeRunner) Run(name string, args ...string) error {
	f.runs = append(f.runs, name+" "+strings.Join(args, " "))
	if f.onRun != nil {
		f.onRun(name, args)
	}
	if f.failOn != "" && strings.HasPrefix(name+" "+strings.Join(args, " "), f.failOn) {
		return errors.New("boom")
	}
	return nil
}
func (f *fakeRunner) Start(name string, args ...string) error {
	f.starts = append(f.starts, name+" "+strings.Join(args, " "))
	if f.failOn == "start" {
		return errors.New("boom")
	}
	return nil
}

func TestInstallWindowsLinux(t *testing.T) {
	r := &fakeRunner{}
	if err := Install(`C:\x\setup.exe`, "windows", "", r); err != nil || r.starts[0] != `C:\x\setup.exe ` {
		t.Fatal(err, r.starts)
	}
	if err := Install("/tmp/s.deb", "linux", "", r); err != nil || r.starts[1] != "xdg-open /tmp/s.deb" {
		t.Fatal(err, r.starts)
	}
	if err := Install("x", "plan9", "", r); err == nil {
		t.Fatal("want unsupported")
	}
}

// macApp builds a fake installed bundle and returns its executable path.
func macApp(t *testing.T, root, content string) string {
	t.Helper()
	exe := filepath.Join(root, "StockPro.app", "Contents", "MacOS", "StockPro")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte(content), 0o755)
	return exe
}

// copyDir mimics ditto for the fake runner.
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(dst, rel), b, info.Mode())
	})
}

func TestInstallMac(t *testing.T) {
	apps := t.TempDir()
	exe := macApp(t, apps, "old")
	dl := t.TempDir()
	dmg := filepath.Join(dl, "StockPro.dmg")
	newBuild := t.TempDir()
	macApp(t, newBuild, "new")

	r := &fakeRunner{onRun: func(name string, args []string) {
		if name == "hdiutil" && args[0] == "attach" {
			os.MkdirAll(args[len(args)-2], 0o755)
			copyDir(filepath.Join(newBuild, "StockPro.app"), filepath.Join(args[len(args)-2], "StockPro.app"))
		}
		if name == "ditto" {
			copyDir(args[0], args[1])
		}
	}}
	if err := Install(dmg, "darwin", exe, r); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatalf("bundle not swapped: %q", b)
	}
	if len(r.starts) != 1 || !strings.HasPrefix(r.starts[0], "open -n ") {
		t.Fatal(r.starts)
	}
	if _, err := os.Stat(filepath.Join(apps, "StockPro.app.old")); err != nil {
		t.Fatal("old bundle should be kept until next start")
	}
	Cleanup(exe, dl)
	if _, err := os.Stat(filepath.Join(apps, "StockPro.app.old")); !os.IsNotExist(err) {
		t.Fatal("cleanup")
	}
	if _, err := os.Stat(dl); !os.IsNotExist(err) {
		t.Fatal("download dir cleanup")
	}
	Cleanup("/usr/bin/stockpro", "") // not a bundle: no-op
}

func TestInstallMacErrors(t *testing.T) {
	if err := Install("x.dmg", "darwin", "/usr/local/bin/stockpro", &fakeRunner{}); !errors.Is(err, ErrNotBundle) {
		t.Fatal(err)
	}
	exe := macApp(t, t.TempDir(), "old")
	for _, fail := range []string{"hdiutil attach", "ditto"} {
		if err := Install("x.dmg", "darwin", exe, &fakeRunner{failOn: fail}); err == nil {
			t.Fatal("want error on", fail)
		}
	}
	// Bundle cannot be moved (parent read-only).
	ro := t.TempDir()
	exe2 := macApp(t, ro, "old")
	os.Chmod(ro, 0o555)
	defer os.Chmod(ro, 0o755)
	if err := Install("x.dmg", "darwin", exe2, &fakeRunner{}); err == nil {
		t.Fatal("want rename error")
	}
	// Staging missing (ditto produced nothing): swap fails and the old bundle is restored.
	exe3 := macApp(t, t.TempDir(), "old")
	if err := Install("x.dmg", "darwin", exe3, &fakeRunner{}); err == nil {
		t.Fatal("want swap error")
	}
	if b, _ := os.ReadFile(exe3); string(b) != "old" {
		t.Fatal("old bundle not restored")
	}
}

func TestExecRunner(t *testing.T) {
	r := ExecRunner{}
	if err := r.Run("go", "version"); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("go", "no-such-command"); err == nil {
		t.Fatal("want error")
	}
	if err := r.Start("go", "version"); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("want start error")
	}
}
