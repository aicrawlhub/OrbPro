#!/usr/bin/env bash
# StockPro local helper for macOS and Linux.
#
#   scripts/stockpro.sh setup   # check Go, install the Wails CLI, install Linux libraries
#   scripts/stockpro.sh test    # unit tests + 90% coverage gate (same as CI)
#   scripts/stockpro.sh scan    # terminal scan on offline demo data
#   scripts/stockpro.sh demo    # desktop app on offline demo data, with live reload
#   scripts/stockpro.sh live    # desktop app on live NSE data, with live reload
#   scripts/stockpro.sh build   # production app in build/bin/
#   scripts/stockpro.sh package # build plus .dmg (macOS) or .deb (Linux)
#
# Settings, journal and licence for demo/live runs live in .localhome/ in the repo,
# so your real StockPro profile is never touched.
set -euo pipefail
cd "$(dirname "$0")/.."

WAILS_VERSION=v2.10.1
OS="$(uname -s)"
TAGS=""
[ "$OS" = "Linux" ] && TAGS="-tags webkit2_41"
export PATH="$PATH:$(go env GOPATH 2>/dev/null)/bin"
export STOCKPRO_HOME="${STOCKPRO_HOME:-$PWD/.localhome}"
VERSION="${VERSION:-0.1.0-dev}"

need_go() {
  command -v go >/dev/null || { echo "Go is not installed. Get Go 1.24+ from https://go.dev/dl/"; exit 1; }
  echo "Go: $(go version)"
}
need_wails() {
  command -v wails >/dev/null || { echo "Installing Wails CLI $WAILS_VERSION"; go install "github.com/wailsapp/wails/v2/cmd/wails@$WAILS_VERSION"; }
}

case "${1:-help}" in
  setup)
    need_go
    if [ "$OS" = "Linux" ]; then
      echo "Installing GTK and WebKit libraries (needs sudo)"
      sudo apt-get update && sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
    elif [ "$OS" = "Darwin" ]; then
      xcode-select -p >/dev/null 2>&1 || { echo "Installing Xcode command line tools"; xcode-select --install; }
    fi
    need_wails
    go mod download
    wails doctor || true
    echo "Setup done. Try: scripts/stockpro.sh demo"
    ;;
  test)
    need_go
    go vet $TAGS ./...
    go test $TAGS -race -coverprofile=coverage.out ./...
    go tool cover -func=coverage.out | awk '/^total:/ {p=$3+0; print "Total coverage: " $3; if (p < 90) {print "Below the 90% gate"; exit 1}}'
    ;;
  scan)
    need_go
    go run ./cmd/stockpro-scan -data demo -swing
    ;;
  demo)
    need_go; need_wails
    STOCKPRO_DATA=demo wails dev -skipbindings $TAGS
    ;;
  live)
    need_go; need_wails
    wails dev -skipbindings $TAGS
    ;;
  build)
    need_go; need_wails
    wails build -clean -skipbindings $TAGS -ldflags "-X github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo.Version=$VERSION"
    [ "$OS" = "Darwin" ] && codesign --force --deep -s - build/bin/StockPro.app
    echo "Built into build/bin/"
    ;;
  package)
    "$0" build
    if [ "$OS" = "Darwin" ]; then
      build/package/make-dmg.sh "$VERSION" "$(uname -m)"
    else
      build/package/make-deb.sh "$VERSION" "$(dpkg --print-architecture)"
    fi
    ;;
  *)
    sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
    ;;
esac
