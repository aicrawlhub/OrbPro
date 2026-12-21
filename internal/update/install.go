package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Runner starts OS programs. ExecRunner is the real one; tests use a fake.
type Runner interface {
	Run(name string, args ...string) error   // wait for it to finish
	Start(name string, args ...string) error // launch and do not wait
}

// ExecRunner runs real processes.
type ExecRunner struct{}

// Run waits for the command and includes its output in any error.
func (ExecRunner) Run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Start launches the command detached from this process's lifetime.
func (ExecRunner) Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ErrNotBundle means the macOS app is not running from a StockPro.app bundle
// (for example under `wails dev`), so it cannot be swapped in place.
var ErrNotBundle = errors.New("update: not running from an installed StockPro.app")

// Install hands a verified installer to the OS. After it returns nil the app
// should quit: on Windows the setup wizard replaces it, on macOS the new
// bundle has been launched, on Linux the software installer is open.
func Install(path, goos, exe string, r Runner) error {
	switch goos {
	case "windows":
		return r.Start(path)
	case "linux":
		return r.Start("xdg-open", path)
	case "darwin":
		return installMac(path, exe, r)
	}
	return fmt.Errorf("update: unsupported OS %q", goos)
}

// BundlePath returns the .app bundle that contains exe (…/X.app/Contents/MacOS/X).
func BundlePath(exe string) (string, error) {
	b := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(b, ".app") || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return "", ErrNotBundle
	}
	return b, nil
}

func installMac(dmg, exe string, r Runner) error {
	bundle, err := BundlePath(exe)
	if err != nil {
		return err
	}
	mnt := dmg + ".mnt"
	if err := r.Run("hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mnt, dmg); err != nil {
		return err
	}
	staging := filepath.Join(filepath.Dir(bundle), ".StockPro-update.app")
	os.RemoveAll(staging)
	cerr := r.Run("ditto", filepath.Join(mnt, "StockPro.app"), staging)
	_ = r.Run("hdiutil", "detach", mnt, "-force")
	if cerr != nil {
		os.RemoveAll(staging)
		return cerr
	}
	// A running app's bundle can be renamed; the old one is removed on next start.
	old := bundle + ".old"
	os.RemoveAll(old)
	if err := os.Rename(bundle, old); err != nil {
		os.RemoveAll(staging)
		return fmt.Errorf("update: cannot replace %s: %w", bundle, err)
	}
	if err := os.Rename(staging, bundle); err != nil {
		_ = os.Rename(old, bundle)
		return err
	}
	return r.Start("open", "-n", bundle)
}

// Cleanup removes leftovers from a previous update: the old macOS bundle and
// downloaded installers. Call it at startup.
func Cleanup(exe, dir string) {
	if b, err := BundlePath(exe); err == nil {
		os.RemoveAll(b + ".old")
	}
	if dir != "" {
		os.RemoveAll(dir)
	}
}
