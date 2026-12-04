#!/usr/bin/env bash
# Compare the exported API of every Stable package in docs/stability.md between BASE and the working tree.
# Usage: scripts/api-check.sh BASE   (BASE is a tag or any commit; APIDIFF names the apidiff binary).
# Exits 1 when an incompatible change exists, unless API_BREAK_OK is set.
set -euo pipefail

base=${1:-${BASE:-}}
if [[ -z $base ]]; then
  echo "usage: scripts/api-check.sh BASE   (for example: make api-check BASE=v0.1.0)" >&2
  exit 2
fi
repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
apidiff=${APIDIFF:-apidiff}
module=$(go list -m)

mkdir -p .build
scratch=$(mktemp -d "$repo/.build/api-check.XXXXXX")
trap 'git worktree remove --force "$scratch/base" 2>/dev/null || true; rm -rf "$scratch"' EXIT
git worktree add --detach "$scratch/base" "$base" >/dev/null

# The Stable rows of the table under "## Packages". A package of kind main has a command line, not an API.
stable_packages() {
  python3 - <<'PY'
import re
rows = open("docs/stability.md").read().split("\n## Packages\n", 1)[1]
for line in rows.splitlines():
    cells = [c.strip() for c in line.strip().strip("|").split("|")]
    if len(cells) >= 2 and cells[1] == "Stable" and re.fullmatch(r"`[^`]+`", cells[0]) and not cells[0].endswith("...`"):
        print(cells[0].strip("`"))
PY
}
packages=$(stable_packages)

# exports DIR PKG FILE writes the export data of PKG as DIR has it. It fails when DIR has no such library
# package; a package that exists but does not build stops the check.
exports() {
  local name
  name=$(cd "$1" && go list -e -f '{{.Name}}' "$module/$2")
  [[ -n $name && $name != main ]] || return 1
  (cd "$1" && "$apidiff" -w "$3" "$module/$2") || { echo "api-check: apidiff failed on $2 in $1" >&2; exit 3; }
}

incompatible=() compatible=()
while read -r pkg; do
  [[ -n $pkg ]] || continue
  have_old=0 have_new=0
  exports "$scratch/base" "$pkg" "$scratch/old.api" && have_old=1
  exports "$repo" "$pkg" "$scratch/new.api" && have_new=1
  if ((have_old && !have_new)); then
    incompatible+=("$pkg: package removed")
  elif ((!have_old && have_new)); then
    compatible+=("$pkg: package added")
  elif ((have_old && have_new)); then
    out=$("$apidiff" "$scratch/old.api" "$scratch/new.api")
    section=
    while IFS= read -r line; do
      case $line in
        "Incompatible changes:") section=i ;;
        "Compatible changes:") section=c ;;
        "- "*)
          if [[ $section == i ]]; then incompatible+=("$pkg: ${line#- }"); else compatible+=("$pkg: ${line#- }"); fi ;;
      esac
    done <<<"$out"
  fi
done <<<"$packages"

echo "Incompatible changes since $base:"
printf '  %s\n' "${incompatible[@]:-(none)}"
echo "Compatible changes since $base:"
printf '  %s\n' "${compatible[@]:-(none)}"
if ((${#incompatible[@]})) && [[ -z ${API_BREAK_OK:-} ]]; then
  echo "api-check: incompatible changes found; list them in the release notes and set API_BREAK_OK to accept" >&2
  exit 1
fi
