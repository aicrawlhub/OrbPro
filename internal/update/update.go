// Package update is StockPro's self-updater.
//
// The publisher (CI) signs a small manifest, update.json, with an Ed25519 key
// that is separate from the licence key. The app downloads the manifest from
// buildinfo.UpdateURL, checks the signature, and offers the update when the
// manifest's version is newer. The installer for this OS is downloaded next to
// the user's data, checked against the SHA-256 in the manifest, then handed to
// the OS-specific installer:
//
//   - Windows: runs the downloaded setup .exe (the normal wizard) and quits.
//   - macOS: mounts the .dmg, swaps the StockPro.app bundle in place, relaunches.
//   - Linux: opens the .deb with the system's software installer.
//
// Nothing is installed without the user clicking "Update now".
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
)

// Asset is one installer in the manifest.
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Manifest is the signed update.json payload.
type Manifest struct {
	Version     string           `json:"version"`
	PublishedAt time.Time        `json:"published_at"`
	Notes       string           `json:"notes,omitempty"`
	Assets      map[string]Asset `json:"assets"` // key: Platform(), e.g. "windows-amd64", "darwin-universal", "linux-amd64"
}

// Available is an update the user can install.
type Available struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Size    int64  `json:"size"`
	asset   Asset
}

// Errors returned by Check and Download.
var (
	ErrNotConfigured = errors.New("update: no update URL or key in this build")
	ErrNoAsset       = errors.New("update: no installer for this platform")
	ErrChecksum      = errors.New("update: downloaded file does not match its checksum")
)

// Platform names the manifest asset for an OS and architecture. macOS uses
// one universal build for Apple silicon and Intel.
func Platform(goos, goarch string) string {
	if goos == "darwin" {
		return "darwin-universal"
	}
	return goos + "-" + goarch
}

// Updater checks for and downloads updates.
type Updater struct {
	URL       string // signed update.json
	PublicKey string // base64 Ed25519
	Current   string // running version
	Platform  string
	Dir       string // where installers are downloaded
	HTTP      *http.Client
}

func (u *Updater) client() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (u *Updater) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "StockPro/"+u.Current)
	resp, err := u.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("update: %s returned %s", url, resp.Status)
	}
	return resp, nil
}

// Check returns the update to offer, or nil when this version is current.
func (u *Updater) Check(ctx context.Context) (*Available, error) {
	if u.URL == "" || u.PublicKey == "" {
		return nil, ErrNotConfigured
	}
	resp, err := u.get(ctx, u.URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := licence.Open(string(body), u.PublicKey, &m); err != nil {
		return nil, fmt.Errorf("update: manifest rejected: %w", err)
	}
	if !Newer(m.Version, u.Current) {
		return nil, nil
	}
	a, ok := m.Assets[u.Platform]
	if !ok || a.URL == "" || len(a.SHA256) != 64 {
		return nil, ErrNoAsset
	}
	return &Available{Version: m.Version, Notes: m.Notes, Size: a.Size, asset: a}, nil
}

// Download fetches the installer, verifies its SHA-256 and returns its path.
func (u *Updater) Download(ctx context.Context, av *Available) (string, error) {
	if av == nil {
		return "", ErrNoAsset
	}
	resp, err := u.get(ctx, av.asset.URL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(u.Dir, 0o700); err != nil {
		return "", err
	}
	name := "StockPro-update"
	if pu, err := url.Parse(av.asset.URL); err == nil && path.Base(pu.Path) != "/" && path.Base(pu.Path) != "." {
		name = path.Base(pu.Path)
	}
	final := filepath.Join(u.Dir, name)
	tmp, err := os.CreateTemp(u.Dir, "download-*")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, cerr := io.Copy(io.MultiWriter(tmp, h), resp.Body)
	tmp.Close()
	if cerr != nil {
		os.Remove(tmp.Name())
		return "", cerr
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), av.asset.SHA256) {
		os.Remove(tmp.Name())
		return "", ErrChecksum
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return final, nil
}

// Newer reports whether version a is newer than b. Versions are dotted
// numbers with an optional "v" prefix and "-suffix"; a dev build (any suffix)
// is older than the same release.
func Newer(a, b string) bool {
	pa, sa := parse(a)
	pb, sb := parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return sa == "" && sb != ""
}

func parse(v string) ([3]int, string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	core, suffix, _ := strings.Cut(v, "-")
	var out [3]int
	for i, p := range strings.SplitN(core, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out, suffix
}
