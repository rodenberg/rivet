#!/bin/bash
# Builds Rivet for Windows from macOS or Linux (no Windows machine needed).
#
#   ./build-windows.sh                 64-bit Intel/AMD: bin/Rivet.exe and bin/Rivet-windows-amd64.zip
#   ./build-windows.sh --arm64         Windows on Arm: bin/Rivet.exe and bin/Rivet-windows-arm64.zip
#   ./build-windows.sh --installer     also build the NSIS installer (needs makensis: brew install makensis)
#
# On Windows itself, run `wails3 task windows:build` (or `wails3 task windows:package` for the
# installer) from a terminal with Go, Node and wails3 installed.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
export PATH="$PATH:$HOME/go/bin"

architecture="amd64"
installer=false

fail() {
  echo "error: $*" >&2
  exit 1
}

for argument in "$@"; do
  case "$argument" in
    --arm64) architecture="arm64" ;;
    --installer) installer=true ;;
    -h | --help)
      sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *) fail "unknown option: $argument" ;;
  esac
done

command -v wails3 >/dev/null || fail "wails3 not found. Install it with: go install github.com/wailsapp/wails/v3/cmd/wails3@latest"

echo "Building Rivet.exe ($architecture)..."
wails3 task windows:build ARCH="$architecture"

archive="bin/Rivet-windows-$architecture.zip"
rm -f "$archive"
(cd bin && zip -q "../$archive" Rivet.exe)
echo "Wrote bin/Rivet.exe and $archive"

if [ "$installer" = true ]; then
  command -v makensis >/dev/null || fail "makensis not found. Install it with: brew install makensis"
  echo "Building the installer..."
  wails3 task windows:package ARCH="$architecture"
  ls bin/*installer.exe 2>/dev/null || true
fi
