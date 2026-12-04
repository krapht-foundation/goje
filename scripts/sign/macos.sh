#!/usr/bin/env bash
# Sign, and optionally notarize, the macOS app that "goje package -after-build" has built.
# Usage: macos.sh DIR PLATFORM NAME, where DIR holds NAME.app.
# Reads GOJE_CODESIGN_IDENTITY and, to notarize, GOJE_NOTARY_APPLE_ID, GOJE_NOTARY_TEAM_ID,
# and GOJE_NOTARY_PASSWORD, or GOJE_NOTARY_KEYCHAIN_PROFILE. It never prints or stores a credential.
# See specs/installers-m54.md.
set -euo pipefail

if (($# != 3)); then
  echo "usage: macos.sh DIR PLATFORM NAME" >&2
  exit 2
fi
dir=$1 name=$3
app="$dir/$name.app"

identity=${GOJE_CODESIGN_IDENTITY:-}
apple_id=${GOJE_NOTARY_APPLE_ID:-}
team_id=${GOJE_NOTARY_TEAM_ID:-}
password=${GOJE_NOTARY_PASSWORD:-}
profile=${GOJE_NOTARY_KEYCHAIN_PROFILE:-}

if [[ -z $identity$apple_id$team_id$password$profile ]]; then
  echo "macOS signing is off: GOJE_CODESIGN_IDENTITY is not set"
  exit 0
fi
if [[ -z $identity ]]; then
  echo "macos.sh: GOJE_CODESIGN_IDENTITY is not set, but notarization variables are" >&2
  exit 1
fi

# The notarytool credentials: a keychain profile, or the Apple ID, team ID, and password together.
notary=()
if [[ $identity != - ]]; then
  if [[ -n $profile ]]; then
    notary=(--keychain-profile "$profile")
  else
    for variable in GOJE_NOTARY_APPLE_ID GOJE_NOTARY_TEAM_ID GOJE_NOTARY_PASSWORD; do
      if [[ -z ${!variable:-} ]]; then
        echo "macos.sh: $variable is not set; set it, or set GOJE_NOTARY_KEYCHAIN_PROFILE" >&2
        exit 1
      fi
    done
    notary=(--apple-id "$apple_id" --team-id "$team_id" --password "$password")
  fi
fi

# Ad-hoc signatures have no timestamp authority. The expansion form below is for bash 3.2 on macOS.
timestamp=(--timestamp)
[[ $identity == - ]] && timestamp=()

codesign --force ${timestamp[@]+"${timestamp[@]}"} --options runtime -s "$identity" "$app/Contents/MacOS/$name"
codesign --force ${timestamp[@]+"${timestamp[@]}"} --options runtime -s "$identity" "$app"
codesign --verify --deep --strict "$app"

if [[ $identity == - ]]; then
  echo "signed $app ad hoc with the hardened runtime; notarization is skipped"
  exit 0
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ditto -c -k --keepParent "$app" "$work/$name.zip"
xcrun notarytool submit "$work/$name.zip" --wait --output-format json "${notary[@]}" >"$work/result.json"
id=$(plutil -extract id raw -o - "$work/result.json" 2>/dev/null || true)
status=$(plutil -extract status raw -o - "$work/result.json" 2>/dev/null || true)
if [[ $status != Accepted ]]; then
  echo "macos.sh: notarization status is '${status:-unknown}', not Accepted" >&2
  [[ -n $id ]] && xcrun notarytool log "$id" "${notary[@]}" >&2
  exit 1
fi
xcrun stapler staple "$app"
xcrun stapler validate "$app"
