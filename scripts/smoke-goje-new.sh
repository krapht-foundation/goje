#!/usr/bin/env bash
# Create the default game and the top-down template with `goje new`, build them for the web with
# cmd/goje, and play them in Chromium. The template's own tests also run natively and under
# WebAssembly, where its pinned state hash must hold. Each game's `make verify-native-wasm` (no
# docker) and `make smoke` (cmd/smoke in an installed Chrome, Chromium, or Edge) must pass too.
# Usage: scripts/smoke-goje-new.sh. Run `make setup-web` first.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
node=${NODE:-node}
export GOWORK=off PLAYWRIGHT_BROWSERS_PATH="${PLAYWRIGHT_BROWSERS_PATH:-$repo/.build/playwright}"

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/goje-new.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
"$go" build -o "$tmp/goje" ./cmd/goje
(
  cd "$tmp"
  ./goje new -replace "$repo" my-game
  cd my-game
  "$go" mod tidy
  "$go" run "$repo/cmd/projectcheck" assets
  "$tmp/goje" build -target web -o "$tmp/dist"
  make verify-native-wasm smoke
  # The empty scaffold has no assets, and must tidy and build the same way.
  cd "$tmp"
  ./goje new -empty -replace "$repo" blank
  cd blank
  "$go" mod tidy
  "$tmp/goje" build -target web -o "$tmp/blank-dist"
  make verify-native-wasm smoke
  # The top-down template tests itself on both targets, and its web build plays in Chromium.
  cd "$tmp"
  ./goje new -template topdown -replace "$repo" arcade
  cd arcade
  "$go" mod tidy
  "$go" vet ./...
  "$go" test -count=1 ./...
  GOOS=js GOARCH=wasm "$go" test -count=1 -exec="$("$go" env GOROOT)/lib/wasm/go_js_wasm_exec" ./...
  make verify-native-wasm smoke shot
  test -s dist/shot/game.png
  "$tmp/goje" build -target web -o "$tmp/arcade-dist"
)
"$node" scripts/smoke-new.mjs "$tmp/dist/web"
"$node" scripts/smoke-new-topdown.mjs "$tmp/arcade-dist/web"
