#!/usr/bin/env bash
# Package build/bin/StockPro.app into a drag-to-Applications .dmg.
# Usage: build/package/make-dmg.sh <version> <arch>
# Signing and notarisation happen before this step when the Apple secrets exist (see the workflow).
set -euo pipefail
VERSION="${1:?version}"
ARCH="${2:?arch}"
APP="build/bin/StockPro.app"
OUT="build/bin/StockPro-${VERSION}-macos-${ARCH}.dmg"
STAGE="$(mktemp -d)"
trap 'rm -r "$STAGE"' EXIT

test -d "$APP" || { echo "missing $APP" >&2; exit 1; }
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Applications"
cat > "$STAGE/First launch - read me.txt" <<'TXT'
Installing StockPro

1. Drag StockPro onto the Applications folder.
2. Open StockPro from Applications.

The first launch can take a minute while macOS checks the app.
If macOS says the app cannot be opened (unsigned test builds only):
right-click StockPro in Applications, choose Open, then Open again.

StockPro is analytical software only and not investment advice.
Artificial-Unintellegence is not a SEBI-registered Investment Adviser or Research Analyst.
TXT

hdiutil create -volname "StockPro ${VERSION}" -srcfolder "$STAGE" -fs HFS+ -format UDZO -ov "$OUT"
echo "$OUT"
