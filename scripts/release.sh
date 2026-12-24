#!/bin/sh
# Build a signed, notarized stable release and publish it to GitHub Releases, where the app
# looks for updates. Bump app.version in electrobun.config.ts (and package.json) first.
# --no-publish stops after the checks and leaves the DMG in artifacts/ to try.
set -eu
cd "$(dirname "$0")/.."

publish=1
case "$*" in
  "") ;;
  --no-publish) publish= ;;
  *)
    echo "Usage: scripts/release.sh [--no-publish]" >&2
    exit 2
    ;;
esac

version=$(sed -n 's/^ *version: "\([^"]*\)".*/\1/p' electrobun.config.ts | head -1)
tag="v$version"

if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  echo "Commit your changes first." >&2
  exit 1
fi
if [ -n "$publish" ]; then
  git fetch --quiet
  if [ "$(git rev-parse HEAD)" != "$(git rev-parse '@{u}')" ]; then
    echo "Push (or pull) first: HEAD differs from its upstream." >&2
    exit 1
  fi
  if gh release view "$tag" >/dev/null 2>&1; then
    echo "Release $tag already exists. Bump app.version in electrobun.config.ts." >&2
    exit 1
  fi
fi

# Exits when something is missing; otherwise exports the signing variables for the build.
. scripts/sign-check.sh
unset ELECTROBUN_SKIP_NOTARIZATION

sh scripts/go.sh test ./...
rm -rf artifacts
hutch run build

# Don't leave a launchable copy of the app in the project: Spotlight finds it by name,
# and when started it registers itself as the installed app, which blocks updates to
# the copy in /Applications. The release files stay in artifacts/.
rm -rf build/stable-macos-arm64/*.app

work=$(mktemp -d)
cleanup() {
  if [ -d "$work/dmg" ]; then hdiutil detach -quiet "$work/dmg" 2>/dev/null || true; fi
  rm -rf "$work"
}
trap cleanup EXIT

# refuse <file> <reason> [<tool output>]
refuse() {
  echo "Not published: $1: $2" >&2
  if [ -n "${3:-}" ]; then echo "$3" >&2; fi
  exit 1
}

# check_signed <name to report> <path>: an intact signature by our identity, and a stapled ticket.
check_signed() {
  out=$(codesign --verify --deep --strict --verbose=2 "$2" 2>&1) || refuse "$1" "the signature does not verify" "$out"
  signature=$(codesign -dvv "$2" 2>&1) || refuse "$1" "can't read the signature" "$signature"
  echo "$signature" | grep -qxF "Authority=$ELECTROBUN_DEVELOPER_ID" || refuse "$1" "not signed with the Developer ID identity"
  out=$(xcrun stapler validate "$2" 2>&1) || refuse "$1" "no valid notarization ticket" "$out"
}

# check_app <name to report> <path>: also what Gatekeeper wants from code it launches.
check_app() {
  check_signed "$1" "$2"
  echo "$signature" | grep -q '^CodeDirectory .*flags=[^ ]*[(,]runtime[,)]' || refuse "$1" "no hardened runtime"
  out=$(spctl --assess --type execute --verbose=2 "$2" 2>&1) || refuse "$1" "Gatekeeper rejects it" "$out"
  # spctl also accepts everything when Gatekeeper is off, so check why it accepted.
  echo "$out" | grep -qx 'source=Notarized Developer ID' || refuse "$1" "Gatekeeper accepts it, but not as notarized" "$out"
  echo "Verified: $1"
}

# one <pattern matches...>: the single file or app a pattern found.
one() {
  [ -e "$1" ] || refuse "$1" "the build did not make it"
  [ $# -eq 1 ] || refuse "$1" "expected only this one, found $#"
  found=$1
}

# The disk image is not code, so it has a signature and a ticket but no hardened runtime.
one artifacts/*.dmg
dmg=$found
check_signed "$dmg" "$dmg"
echo "Verified: $dmg"

# The app in the disk image is Electrobun's self-extracting wrapper.
mkdir "$work/dmg"
out=$(hdiutil attach -readonly -nobrowse -mountpoint "$work/dmg" "$dmg" 2>&1) || refuse "$dmg" "can't open it" "$out"
one "$work"/dmg/*.app
check_app "the app in $dmg" "$found"

# The real app is in the update archive, and the wrapper installs its own copy of that archive.
# An archive can't carry a ticket: the app inside does.
one artifacts/*.app.tar.zst
archive=$found
one "$work"/dmg/*.app/Contents/Resources/*.tar.zst
cmp -s "$archive" "$found" || refuse "$dmg" "the archive inside differs from $archive"
zstd=$(ls -d "$HOME"/.hutch/releases/electrobun/*/*/zig-zstd 2>/dev/null | sort -V | tail -1)
[ -n "$zstd" ] || refuse "$archive" "can't unpack it: no zig-zstd in ~/.hutch"
out=$("$zstd" decompress -i "$archive" -o "$work/app.tar" --no-timing 2>&1) || refuse "$archive" "can't decompress it" "$out"
mkdir "$work/app"
out=$(tar -xf "$work/app.tar" -C "$work/app" 2>&1) || refuse "$archive" "can't unpack it" "$out"
one "$work"/app/*.app
check_app "the app in $archive" "$found"

if [ -z "$publish" ]; then
  echo "Not published. Try it: $dmg"
  exit 0
fi

gh release create "$tag" artifacts/* --target "$(git rev-parse HEAD)" --title "$tag" --generate-notes
echo "Published $tag"
