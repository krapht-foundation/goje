#!/bin/sh
# Play a version 4 terrace level, such as the Level Builder's export, in scratch builds of the playground.
#
# Usage: scripts/roundtrip-m45.sh LEVEL_JSON
# Run it from the repository root. GO, NODE, and PYTHON name the tools; PLAYWRIGHT_BROWSERS_PATH
# names the browser cache. The scratch directory replaces levels/terrace.json and is removed on exit.
set -eu

level=${1:?usage: scripts/roundtrip-m45.sh LEVEL_JSON}
GO=${GO:-go}
NODE=${NODE:-node}
PYTHON=${PYTHON:-python3}
export PLAYWRIGHT_BROWSERS_PATH=${PLAYWRIGHT_BROWSERS_PATH:-$PWD/.build/playwright}

mkdir -p .build
tmp=$(mktemp -d "$PWD/.build/terrace-roundtrip.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/playground" "$tmp/web"
cp cmd/playground/*.go cmd/playground/goje.json cmd/playground/outpost_music.json "$tmp/playground/"
cp -R cmd/playground/levels cmd/playground/art cmd/playground/sounds "$tmp/playground/"
cp "$level" "$tmp/playground/levels/terrace.json"
"$GO" build -tags goje_smoke -o "$tmp/playground-smoke" "$tmp/playground"
GOOS=js GOARCH=wasm "$GO" build -o "$tmp/web/playground.wasm" "$tmp/playground"
install -m 0644 web/playground/index.html "$("$GO" env GOROOT)/lib/wasm/wasm_exec.js" "$tmp/web/"
"$PYTHON" -c 'import subprocess, sys; subprocess.run(sys.argv[1:], check=True, timeout=30)' "$tmp/playground-smoke" --terrace
"$NODE" scripts/smoke-web.mjs --terrace "$tmp/web"
