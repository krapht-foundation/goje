#!/usr/bin/env bash
# Build the default game and the top-down template with `goje new` and `goje build`, then play
# their web builds with cmd/smoke in a locally installed Chromium-family browser: the step files in
# cmd/smoke/testdata, and one failing expectation for each kind of step, each of which must exit
# with the right status and message. Before the build it adds a few lines to each game that publish
# values through platform.Config.Debug, because the templates do not. It needs no Playwright.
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
    # The game's main hands its settings and factory to the host through one return statement.
    grep -q '^	return config, factory, nil$' main.go
    perl -0pi -e 's/\treturn config, factory, nil\n/\tfactory = withDebug(&config, factory)\n\treturn config, factory, nil\n/' main.go
    if [ "$name" = my-game ]; then
      cat >debug.go <<'EOF'
package main

import (
	"strconv"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/platform"
)

// withDebug publishes where the tomato is, for the smoke steps that read values.
func withDebug(config *platform.Config, factory engine.SceneFactory) engine.SceneFactory {
	var current engine.Scene
	config.Debug = func() map[string]string {
		s, ok := current.(*scene)
		if !ok {
			return nil
		}
		return map[string]string{
			"x": strconv.Itoa(s.x), "y": strconv.Itoa(s.y), "walking": strconv.FormatBool(s.walking),
		}
	}
	return func() engine.Scene { current = factory(); return current }
}
EOF
    else
      cat >debug.go <<'EOF'
package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/platform"
)

// withDebug publishes the screen on top, and the player and coins while the game is played, for
// the smoke steps that read values.
func withDebug(config *platform.Config, factory engine.SceneFactory) engine.SceneFactory {
	var current engine.Scene
	config.Debug = func() map[string]string {
		top := flow.Top(current)
		if top == nil {
			return nil
		}
		values := map[string]string{"screen": strings.TrimPrefix(fmt.Sprintf("%T", top), "*main.")}
		if p, ok := top.(*play); ok {
			values["pos"], values["coins"] = fmt.Sprint(p.pos), strconv.Itoa(len(p.coins))
		}
		return values
	}
	return func() engine.Scene { current = factory(); return current }
}
EOF
    fi
    "$go" mod tidy
    "$tmp/goje" build -target web -o "$tmp/$name-dist"
  )
done
steps=cmd/smoke/testdata
mkdir -p "$tmp/cwd"
"$tmp/smoke" -web "$tmp/my-game-dist/web" -out "$tmp/shots" -query 'role=host&room=a' "$steps/default.txt"
"$tmp/smoke" -web "$tmp/arcade-dist/web" -out "$tmp/shots" "$steps/topdown.txt"
test -s "$tmp/shots/default.png"
test -s "$tmp/shots/topdown.png"

# fails GAME EXIT MESSAGE STEPS... runs a step file with the steps, one to a line, and expects the
# exit status and a message on the error output. The shots go to the default directory of a
# working directory of its own, which proves the default.
fails() {
  local game=$1 want=$2 message=$3
  shift 3
  printf '%s\n' "$@" >"$tmp/fails.txt"
  local code=0
  (cd "$tmp/cwd" && rm -rf dist && "$tmp/smoke" -web "$tmp/$game-dist/web" "$tmp/fails.txt") 2>"$tmp/err" >/dev/null || code=$?
  if [ "$code" != "$want" ] || ! grep -qF -- "$message" "$tmp/err"; then
    echo "smoke: expected exit $want and \"$message\" for: $*" >&2
    echo "got exit $code: $(cat "$tmp/err")" >&2
    exit 1
  fi
  if [ "$want" = 1 ]; then test -s "$tmp/cwd/dist/smoke/failure.png"; fi
}
fails arcade 1 "the same as at the last hash expectation" "wait 10" expect-hash-equal expect-hash-changed
fails arcade 1 "when the page loaded, before any hash expectation" "key Enter" "wait 5" "key ArrowRight 30" expect-hash-equal
fails my-game 1 "nothing to compare" expect-hash-changed
fails my-game 1 "is not 99999" "expect x 99999"
fails my-game 1 "is still" "wait 5" "expect-changed x"
fails my-game 1 "not the" "key ArrowRight 20" "wait 5" "expect-unchanged x"
fails my-game 1 "does not match ^zzz" "expect-match x ^zzz"
fails my-game 1 "at least 100000" "expect-at-least x 100000"
fails my-game 1 'no value "nosuch", only walking, x, y' "expect nosuch 1"
fails my-game 1 "want at least 1000000" "expect-tick-at-least 1000000"
fails my-game 1 "is not 99999" "pinch 60 60 10 40" "expect x 99999"
fails my-game 1 "not the" "key ArrowRight 20" "expect-changed x" reload "expect-unchanged x"
fails my-game 1 "is not seeded" "storage set goje/my-game/seed AQID" "expect x seeded"
fails my-game 2 "must come before every step that plays" "wait 1" "storage clear"
fails my-game 2 "not standard base64" "storage set k !!"
fails arcade 1 "publishes no value" "expect coins 0"
echo "smoke tool: ok"
