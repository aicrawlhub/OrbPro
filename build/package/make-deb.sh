#!/usr/bin/env bash
# Package build/bin/StockPro into a Debian/Ubuntu .deb with a menu entry,
# icon and a `stockpro` command.
# Usage: build/package/make-deb.sh <version> <deb-arch>   (deb-arch: amd64 or arm64)
set -euo pipefail
VERSION="${1:?version}"
ARCH="${2:?arch}"
BIN="build/bin/StockPro"
ROOT="$(mktemp -d)"
trap 'rm -r "$ROOT"' EXIT
OUT="build/bin/stockpro_${VERSION}_${ARCH}.deb"

test -x "$BIN" || { echo "missing $BIN" >&2; exit 1; }
install -Dm755 "$BIN" "$ROOT/opt/stockpro/StockPro"
install -d "$ROOT/usr/bin"
ln -s /opt/stockpro/StockPro "$ROOT/usr/bin/stockpro"
install -Dm644 build/appicon.png "$ROOT/usr/share/icons/hicolor/512x512/apps/stockpro.png"
install -Dm644 /dev/stdin "$ROOT/usr/share/applications/stockpro.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=StockPro
GenericName=NSE ORB Scanner
Comment=NSE intraday Opening Range Breakout scanner (analytical software, not investment advice)
Exec=/opt/stockpro/StockPro
Icon=stockpro
Terminal=false
Categories=Office;Finance;
StartupWMClass=stockpro
DESKTOP

SIZE_KB="$(du -sk "$ROOT" | cut -f1)"
install -Dm644 /dev/stdin "$ROOT/DEBIAN/control" <<CONTROL
Package: stockpro
Version: ${VERSION}
Section: misc
Priority: optional
Architecture: ${ARCH}
Installed-Size: ${SIZE_KB}
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Maintainer: Artificial-Unintellegence <support@orbpro.in>
Homepage: https://www.orbpro.in
Description: StockPro NSE intraday ORB scanner
 Desktop scanner for Indian NSE equities: 15-minute opening range breakouts,
 position sizing after Indian charges, paper-trade journal and Monte Carlo risk.
 Analytical software only; not investment advice.
CONTROL

dpkg-deb --build --root-owner-group "$ROOT" "$OUT"
echo "$OUT"
