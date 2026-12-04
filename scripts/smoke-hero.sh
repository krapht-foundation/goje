#!/usr/bin/env bash
# Build Hero with cmd/goje, play the desktop smoke build and the packaged web output,
# and check that signed packaging twice gives identical, verifiable files.
# Usage: scripts/smoke-hero.sh. BROWSER=firefox or webkit drives the web smokes in that browser. HERO_DIR names another copy of the game inside this module, such as the
# scratch copy of `make smoke-hero-clip-roundtrip`. Run `make setup-web` first, and wrap it in
# `xvfb-run -a` on Linux. Hero imports packages inside this module, so unlike
# scripts/smoke-goje-build.sh the build runs in place.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
node=${NODE:-node}
python=${PYTHON:-python3}
hero=${HERO_DIR:-./examples/hero}
export PLAYWRIGHT_BROWSERS_PATH="${PLAYWRIGHT_BROWSERS_PATH:-$repo/.build/playwright}"

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/hero.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
goje=$tmp/goje
"$go" build -o "$goje" ./cmd/goje
"$goje" keygen -o "$tmp/signing"
goos=$("$go" env GOOS)
host=$goos-$("$go" env GOARCH)

"$goje" build -o "$tmp/smoke" -name hero -tags goje_smoke,goje_hero_smoke -target desktop "$hero"
smoke=$tmp/smoke/desktop/$host/hero
if [[ $goos == darwin ]]; then
  smoke=$tmp/smoke/desktop/$host/hero.app/Contents/MacOS/hero
fi
"$python" -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=40)' "$smoke"

for run in 1 2; do
  "$goje" package -o "$tmp/dist$run" -version 1.0.0 -sign "$tmp/signing.key" "$hero"
done
# The autopilot build is a smoke build of the web target, kept apart from the packaged one.
"$goje" build -o "$tmp/autopilot" -name hero -tags goje_hero_smoke -target web "$hero"
"$node" scripts/smoke-hero.mjs "$tmp/dist1/web" "$tmp/autopilot/web"

release=$tmp/dist1/release
files=(SHA256SUMS SHA256SUMS.sig update.json hero-1.0.0-web.zip "hero-1.0.0-$host.tar.gz")
diff <(ls "$release") <(printf '%s\n' "${files[@]}" | LC_ALL=C sort)
for file in "${files[@]}"; do
  cmp "$release/$file" "$tmp/dist2/release/$file"
done
if command -v sha256sum > /dev/null; then
  (cd "$release" && sha256sum -c SHA256SUMS)
else
  (cd "$release" && shasum -a 256 -c SHA256SUMS)
fi
