#!/usr/bin/env bash
# Build the default game and the top-down template with `goje new` and `goje build`, then play
# their web builds with cmd/smoke in a locally installed Chromium-family browser, including a step
# file whose expectation must fail. It needs no Playwright.
# Usage: scripts/smoke-tool.sh
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
export GOWORK=off

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/smoke-tool.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
"$go" build -o "$tmp/goje" ./cmd/goje
"$go" build -o "$tmp/smoke" ./cmd/smoke
for game in "my-game:" "arcade:-template topdown"; do
  name=${game%%:*}
  (
    cd "$tmp"
    # shellcheck disable=SC2086 # The template flag is a word list.
    ./goje new ${game#*:} -replace "$repo" "$name"
    cd "$name"
    "$go" mod tidy
    "$tmp/goje" build -target web -o "$tmp/$name-dist"
  )
done
steps=cmd/smoke/testdata
"$tmp/smoke" -web "$tmp/my-game-dist/web" -out "$tmp/shots" "$steps/default.txt"
"$tmp/smoke" -web "$tmp/arcade-dist/web" -out "$tmp/shots" "$steps/topdown.txt"
if "$tmp/smoke" -web "$tmp/arcade-dist/web" -out "$tmp/shots" "$steps/fails.txt"; then
  echo "smoke: the failing expectation passed" >&2
  exit 1
fi
test -s "$tmp/shots/failure.png"
echo "smoke tool: ok"
