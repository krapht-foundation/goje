#!/usr/bin/env bash
# Check the installers of specs/installers-m54.md that need a container or a Mac.
#   test-installers.sh deb    Build beacon's .deb on linux/amd64 in a golang container, then install,
#                             list, remove, and purge it in a clean Debian container (needs Docker).
#   test-installers.sh macos  Build beacon's disk image, verify and mount it, and run scripts/sign/macos.sh
#                             with the identity "-" and with each half configuration (needs macOS).
# Signing with a real identity, notarization, and Authenticode are not exercised here.
set -euo pipefail
cd "$(dirname "$0")/.."

work=$(mktemp -d)
mounted=
cleanup() {
  [[ -n $mounted ]] && hdiutil detach -quiet "$mounted" || true
  rm -rf "$work"
}
trap cleanup EXIT

deb() {
  local build='set -eu
apt-get update -qq >/dev/null
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends gcc libgl-dev libx11-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev >/dev/null
cd /src
go run ./cmd/goje package -installer -name beacon -version 1.2.3-rc.1 -o /out ./examples/beacon'
  # The repository is read-only; the Go caches live in the volume that make test-linux-amd64 uses.
  docker run --rm --platform linux/amd64 -v "$PWD:/src:ro" -v "$work:/out" -v goje-linux-amd64-cache:/cache -w /src \
    -e CGO_ENABLED=1 -e GOTOOLCHAIN=auto -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -e GOFLAGS=-buildvcs=false \
    golang:1.27 sh -c "$build"
  local check='set -eu
export DEBIAN_FRONTEND=noninteractive
deb=/out/release/beacon-1.2.3-rc.1-linux-amd64.deb
dpkg-deb --info "$deb"
dpkg-deb --contents "$deb"
apt-get update -qq >/dev/null
apt-get install -y -qq "$deb" >/dev/null
dpkg -L beacon
ls -ld /usr/bin/beacon /usr/lib/beacon/beacon
missing=$(ldd /usr/lib/beacon/beacon | grep "not found" || true)
[ -z "$missing" ] || { echo "missing libraries: $missing" >&2; exit 1; }
dpkg -r beacon
leftover=$(find /usr/lib/beacon /usr/bin/beacon /usr/share/applications/beacon.desktop /usr/share/icons/hicolor/512x512/apps/beacon.png 2>/dev/null || true)
[ -z "$leftover" ] || { echo "files left after remove: $leftover" >&2; exit 1; }
dpkg --purge beacon
dpkg -s beacon 2>&1 | head -1'
  docker run --rm --platform linux/amd64 -v "$work:/out:ro" debian:stable-slim sh -c "$check"
}

# expect_failure MENTION COMMAND...: the command must fail and its output must name MENTION.
expect_failure() {
  local mention=$1 output
  shift
  if output=$(env "$@" 2>&1); then
    echo "expected a failure: $*" >&2
    return 1
  fi
  grep -q "$mention" <<<"$output" || { echo "the failure does not name $mention: $output" >&2; return 1; }
}

macos() {
  go run ./cmd/goje package -installer -name beacon -version 1.2.3 -o "$work/out" ./examples/beacon
  local image="$work/out/release/beacon-1.2.3-darwin-arm64.dmg"
  hdiutil verify "$image"
  mounted="$work/mount"
  mkdir "$mounted"
  hdiutil attach -nobrowse -readonly -mountpoint "$mounted" "$image" >/dev/null
  [[ -x $mounted/beacon.app/Contents/MacOS/beacon && -L $mounted/Applications ]]
  [[ $(readlink "$mounted/Applications") == /Applications ]]
  hdiutil detach -quiet "$mounted"
  mounted=

  local app="$work/out/desktop/darwin-arm64" sign=scripts/sign/macos.sh
  GOJE_CODESIGN_IDENTITY=- "$sign" "$app" darwin-arm64 beacon
  codesign --verify --deep --strict -vv "$app/beacon.app"
  codesign -dv "$app/beacon.app" 2>&1 | grep -q 'flags=.*runtime'
  "$sign" "$app" darwin-arm64 beacon | grep -q 'signing is off'
  expect_failure GOJE_NOTARY_APPLE_ID GOJE_CODESIGN_IDENTITY=fake "$sign" "$app" darwin-arm64 beacon
  expect_failure GOJE_CODESIGN_IDENTITY GOJE_NOTARY_APPLE_ID=a GOJE_NOTARY_TEAM_ID=b GOJE_NOTARY_PASSWORD=c \
    "$sign" "$app" darwin-arm64 beacon
  echo "macOS installer checks passed"
}

case ${1:-} in
deb) deb ;;
macos) macos ;;
*)
  echo "usage: test-installers.sh deb|macos" >&2
  exit 2
  ;;
esac
