#!/bin/bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
update=false
if [[ "${1:-}" == --update ]]; then update=true; shift; fi
if [[ "$#" -gt 1 || "${1:-}" == --* ]]; then
    printf 'Usage: %s [--update] [output-directory]\n' "$0" >&2
    exit 2
fi
out="${1:-$root/dist/macos}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
if [[ -e "$out/GitFS.app" && "$update" != true ]]; then
    printf 'Refusing to overwrite an existing app: %s/GitFS.app\n' "$out" >&2
    exit 1
fi
if [[ -e "$out/gitfs" || -L "$out/gitfs" ]]; then
    if [[ ! -L "$out/gitfs" || "$(readlink "$out/gitfs")" != GitFS.app/Contents/MacOS/GitFS ]]; then
        printf 'Refusing to overwrite an unrelated command: %s/gitfs\n' "$out" >&2
        exit 1
    fi
fi
build="$(mktemp -d "$out/.gitfs-build.XXXXXX")"
trap 'rm -rf "$build"' EXIT
app="$build/GitFS.app"
mkdir -p "$app/Contents/MacOS"

export GOMAXPROCS="${GOMAXPROCS:-2}"
export MACOSX_DEPLOYMENT_TARGET=26.0
export CGO_ENABLED=1
export CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} -mmacosx-version-min=26.0"
export CGO_CXXFLAGS="${CGO_CXXFLAGS:--O2 -g} -mmacosx-version-min=26.0"
export CGO_LDFLAGS="${CGO_LDFLAGS:--O2 -g} -mmacosx-version-min=26.0"
(cd "$root/macos/App" && go build -p "$GOMAXPROCS" -tags production -o "$app/Contents/MacOS/GitFS" .)
cp "$root/macos/App/Info.plist" "$app/Contents/Info.plist"
codesign --force --sign - -r='designated => identifier "com.dsxack.gitfs"' "$app"
codesign --verify --strict "$app"
dest="$out/GitFS.app"
if [[ -e "$dest" ]]; then
    previous_id="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$dest/Contents/Info.plist")"
    if [[ "$previous_id" != com.dsxack.gitfs ]]; then
        printf 'The existing app is not GitFS: %s\n' "$dest" >&2
        exit 1
    fi
    mv "$dest" "$build/previous.app"
    if ! mv "$app" "$dest"; then
        mv "$build/previous.app" "$dest"
        exit 1
    fi
else
    mv "$app" "$dest"
fi
if [[ ! -L "$out/gitfs" ]]; then
    ln -s GitFS.app/Contents/MacOS/GitFS "$out/gitfs"
fi
printf '%s\n' "$out/GitFS.app"
