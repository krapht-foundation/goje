#!/usr/bin/env bash
# Create a game with `goje new`, build it for the web with cmd/goje, and play it in Chromium.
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
  # The empty scaffold has no assets, and must tidy and build the same way.
  cd "$tmp"
  ./goje new -empty -replace "$repo" blank
  cd blank
  "$go" mod tidy
  "$tmp/goje" build -target web -o "$tmp/blank-dist"
)
"$node" scripts/smoke-new.mjs "$tmp/dist/web"
