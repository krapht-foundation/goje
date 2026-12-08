#!/usr/bin/env bash
# Create a game with `goje new`, build it for the desktop with cmd/goje, check that the built program
# stays open, and run the game's own scene on the native host long enough to present frames, with
# Space pressed once. Usage: scripts/smoke-goje-new-desktop.sh. On Linux wrap it in `xvfb-run -a`.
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
(
  cd "$tmp"
  ./goje new -replace "$repo" my-game
  cd my-game
  "$go" mod tidy
  "$tmp/goje" build -target desktop -o "$tmp/dist"
  cp "$repo/scripts/goje-new-native_test.go.txt" native_test.go
  "$go" test -v -count=1 . | tee "$tmp/native.log"
  grep -q '^PASS ' "$tmp/native.log"
)

goos=$("$go" env GOOS)
program=$tmp/dist/desktop/$goos-$("$go" env GOARCH)/my-game
if [[ $goos == darwin ]]; then
  program=$program.app/Contents/MacOS/my-game
fi
# The built game must still be running when the limit ends it: a program that cannot open a window
# or a context exits at once with an error.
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
