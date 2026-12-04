#!/usr/bin/env bash
# Build the tutorial's last step with cmd/goje, play its web build in Chromium, package it for the
# desktop and the web with a signing key, and check that `goje manifest` accepts the archives and
# writes the manifest that `goje package` wrote.
# Usage: scripts/smoke-tutorial.sh. Run `make setup-web` first.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
node=${NODE:-node}
step=./examples/tutorial/step6
export PLAYWRIGHT_BROWSERS_PATH="${PLAYWRIGHT_BROWSERS_PATH:-$repo/.build/playwright}"

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/tutorial.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
goje=$tmp/goje
"$go" build -o "$goje" ./cmd/goje

"$goje" build -target web -name tutorial -o "$tmp/play" "$step"
"$node" scripts/smoke-tutorial.mjs "$tmp/play/web"

"$goje" keygen -o "$tmp/signing"
"$goje" package -o "$tmp/dist" -name tutorial -version 1.0.0 -sign "$tmp/signing.key" "$step"
host=$("$go" env GOOS)-$("$go" env GOARCH)
release=$tmp/dist/release
files=(SHA256SUMS SHA256SUMS.sig update.json tutorial-1.0.0-web.zip "tutorial-1.0.0-$host.tar.gz")
diff <(ls "$release") <(printf '%s\n' "${files[@]}" | LC_ALL=C sort)
if command -v sha256sum > /dev/null; then
  (cd "$release" && sha256sum -c SHA256SUMS)
else
  (cd "$release" && shasum -a 256 -c SHA256SUMS)
fi
# The manifest path of a release built on several hosts takes the archives and the key pair.
"$goje" manifest -name tutorial -version 1.0.0 -sign "$tmp/signing.key" -pub "$tmp/signing.pub" \
  -platforms "$host" -o "$tmp/update.json" \
  "$release/tutorial-1.0.0-$host.tar.gz" "$release/tutorial-1.0.0-web.zip"
cmp "$tmp/update.json" "$release/update.json"
echo "Tutorial smoke passed: web play, desktop and web archives, and the signed manifest"
