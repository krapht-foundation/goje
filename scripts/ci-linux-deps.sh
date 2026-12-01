#!/usr/bin/env bash
# Install the system packages that the Ubuntu CI jobs need for cgo and the native smokes.
set -euo pipefail

# Install only the X11 headers GLFW uses, not the xorg-dev bundle.
packages=(xvfb xauth libgl1-mesa-dri libgl-dev libx11-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev)
missing=()
for package in "${packages[@]}"; do
  if [[ "$(dpkg-query -W -f='${db:Status-Status}' "$package" 2>/dev/null)" != installed ]]; then
    missing+=("$package")
  fi
done
if ((${#missing[@]})); then
  # Refresh package indexes only if the runner's indexes are stale.
  if ! sudo apt-get install -y --no-install-recommends "${missing[@]}"; then
    sudo apt-get update
    sudo apt-get install -y --no-install-recommends "${missing[@]}"
  fi
fi
