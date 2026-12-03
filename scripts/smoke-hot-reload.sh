#!/usr/bin/env bash
# Edit Hero's assets while it runs and check that the running game follows: on desktop with a
# goje_dev smoke build that reads the framebuffer, and in Chromium against `goje dev -target web`.
# Both edit a scratch copy of examples/hero/assets, so the real files and the player's settings
# stay untouched. Usage: scripts/smoke-hot-reload.sh. Run `make setup-web` first, and wrap it in
# `xvfb-run -a` on Linux.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
node=${NODE:-node}
python=${PYTHON:-python3}
export PLAYWRIGHT_BROWSERS_PATH="${PLAYWRIGHT_BROWSERS_PATH:-$repo/.build/playwright}"

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/hot-reload.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
goje=$tmp/goje
"$go" build -o "$goje" ./cmd/goje
goos=$("$go" env GOOS)
host=$goos-$("$go" env GOARCH)

"$goje" build -o "$tmp/native" -name hero -tags goje_dev,goje_smoke,goje_hero_reload_smoke -target desktop ./examples/hero
smoke=$tmp/native/desktop/$host/hero
if [[ $goos == darwin ]]; then
  smoke=$tmp/native/desktop/$host/hero.app/Contents/MacOS/hero
fi
cp -R examples/hero/assets "$tmp/native-assets"
GOJE_ASSETS="$tmp/native-assets" "$python" -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=60)' "$smoke"

cp -R examples/hero/assets "$tmp/web-assets"
"$node" scripts/smoke-hot-reload.mjs "$goje" "$tmp/web-assets"
