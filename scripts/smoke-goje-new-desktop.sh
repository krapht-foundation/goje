#!/usr/bin/env bash
# Create a game with `goje new`, and the top-down template, build each for the desktop with cmd/goje,
# check that the built program stays open, and run the game's own scene on the native host long
# enough to present frames, with Space pressed once, or for the template Enter and the right
# arrow, which leave the title and walk. Usage: scripts/smoke-goje-new-desktop.sh. On Linux wrap it in `xvfb-run -a`.
#
# What it shows: the template builds with `goje build`, opens a window with an OpenGL context,
# updates and draws the scene, and the host reports presented frames. What it does not show: sound.
# A game cannot select the Null audio device, which only the Goje repository's own smoke builds
# can, so the host opens the real device or, on a machine with none, logs "audio unavailable" and
# the game runs on silently. The script prints that log line, so a machine that did not open a
# device says so, and Space reaches the mixer either way. Nobody hears the pop.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
go=${GO:-go}
python=${PYTHON:-python3}
export GOWORK=off

mkdir -p .build
tmp=$(mktemp -d "$repo/.build/goje-new-desktop.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
"$go" build -o "$tmp/goje" ./cmd/goje
goos=$("$go" env GOOS)

# check_game NAME NATIVE_TEST [goje new flags...] creates the game, builds it for the desktop, runs
# the native host test in place of its tests, and then runs the built program, which must still be
# running when the limit ends it: a program that cannot open a window or a context exits at once.
check_game() {
  local name=$1 native=$2
  shift 2
  (
    cd "$tmp"
    ./goje new "$@" -replace "$repo" "$name"
    cd "$name"
    "$go" mod tidy
    "$tmp/goje" build -target desktop -o "$tmp/dist-$name"
    # A template that ships its own tests runs them first, because the native test replaces TestMain.
    if ls ./*_test.go > /dev/null 2>&1; then "$go" test -count=1 .; fi
    cp "$repo/scripts/$native" native_test.go
    "$go" test -v -count=1 . | tee "$tmp/native-$name.log"
    grep -q '^PASS ' "$tmp/native-$name.log"
  )
  local program=$tmp/dist-$name/desktop/$goos-$("$go" env GOARCH)/$name
  if [[ $goos == darwin ]]; then
    program=$program.app/Contents/MacOS/$name
  fi
  "$python" - "$program" <<'PY'
import subprocess, sys
process = subprocess.Popen([sys.argv[1]], stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
try:
    output, _ = process.communicate(timeout=5)
except subprocess.TimeoutExpired:
    process.kill()
    process.communicate()
    print("PASS the built game stayed open for 5 seconds")
else:
    sys.exit(f"the built game exited with status {process.returncode}:\n{output.decode()}")
PY
}

check_game my-game goje-new-native_test.go.txt
check_game arcade goje-new-topdown-native_test.go.txt -template topdown
