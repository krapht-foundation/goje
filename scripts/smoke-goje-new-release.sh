#!/usr/bin/env bash
# Install goje at VERSION from the module proxy, create a game with it, and build the game for the web.
# Usage: scripts/smoke-goje-new-release.sh VERSION   (for example: v0.1.0)
# The proxy can take a few minutes to learn of a new tag. GOPROXY, GOPRIVATE, GOSUMDB, and GIT_CONFIG_GLOBAL
# are ordinary Go and git settings, which the release rehearsal uses to point Go at a local mirror.
set -euo pipefail

version=${1:-}
if [[ -z $version ]]; then
  echo "usage: scripts/smoke-goje-new-release.sh VERSION" >&2
  exit 2
fi
go=${GO:-go}
module=github.com/krapht-foundation/goje
export GOWORK=off GOFLAGS=
unset GOBIN

tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
GOBIN="$tmp/bin" "$go" install "$module/cmd/goje@$version"
cd "$tmp"
./bin/goje new my-game
cd my-game
if grep -q '^[[:space:]]*replace\b' go.mod; then
  echo "FAIL: the go.mod that goje new wrote has a replace line:" >&2
  cat go.mod >&2
  exit 1
fi
if ! grep -qxF "require $module $version" go.mod; then
  echo "FAIL: the go.mod does not require exactly $version:" >&2
  cat go.mod >&2
  exit 1
fi
"$go" mod tidy
"$tmp/bin/goje" build -target web -o "$tmp/dist"
test -d "$tmp/dist/web"
echo "passed: goje $version installs, goje new writes a go.mod that requires $version with no replace, and the game builds for the web"
