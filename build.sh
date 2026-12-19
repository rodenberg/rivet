#!/bin/bash
# Builds Rivet and moves Rivet.app into /Applications.
#
#   ./build.sh           build and install
#   ./build.sh --open    build, install and open it
#
# INSTALL_DIRECTORY=/some/folder installs somewhere else.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
export PATH="$PATH:$HOME/go/bin"

application="Rivet.app"
identifier="app.rivet.desktop"
built="bin/$application"
install_directory="${INSTALL_DIRECTORY:-/Applications}"
installed="$install_directory/$application"
previous="$install_directory/.Rivet.previous.app"
open_after=false

fail() {
  echo "error: $*" >&2
  exit 1
}

for argument in "$@"; do
  case "$argument" in
    --open) open_after=true ;;
    -h | --help)
      sed -n '2,7s/^# \{0,1\}//p' "${BASH_SOURCE[0]}"
      exit 0
      ;;
    *) fail "unknown option $argument (try --help)" ;;
  esac
done

[[ "$(uname)" == "Darwin" ]] || fail "this script builds the macOS app, so it needs a Mac"
for tool in go npm wails3; do
  command -v "$tool" >/dev/null || fail "$tool is not installed (see Requirements in README.md)"
done
[[ -d "$install_directory" && -w "$install_directory" ]] || fail "cannot write to $install_directory"

# Whether the installed copy is running. A development build does not count.
running() {
  pgrep -f "$installed/Contents/MacOS/Rivet" >/dev/null
}

echo "Building $application..."
wails3 task package
codesign --verify --deep --strict "$built" || fail "$built is not signed correctly, so it was not installed"

# Replacing an app while it runs can crash it. Unsaved edits are kept as
# drafts and come back when it starts again.
if running; then
  echo "Quitting the running Rivet..."
  osascript -e "tell application id \"$identifier\" to quit" >/dev/null 2>&1 || true
  for _ in $(seq 1 20); do
    running || break
    sleep 0.5
  done
  if running; then
    fail "Rivet is still running. Quit it and run this again; the new build is in $built"
  fi
fi

# The old app is only deleted once the new one is in place.
rm -rf "$previous"
if [[ -e "$installed" ]]; then
  mv "$installed" "$previous"
fi
if ! mv "$built" "$installed"; then
  rm -rf "$installed"
  if [[ -e "$previous" ]]; then
    mv "$previous" "$installed"
  fi
  fail "could not move $built to $install_directory; the old app is back in place"
fi
rm -rf "$previous"

echo "Installed $installed"
if $open_after; then
  open "$installed"
fi
