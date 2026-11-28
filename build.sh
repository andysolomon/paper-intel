#!/bin/bash
# Build an Intel (x86_64) Paper.app from Paper's official Apple Silicon release.
#
# Paper Desktop is an Electron shell around the Paper web app and ships no native Node
# modules, so its app bundle runs unchanged on the stock x64 build of the same Electron
# version. The arm64 Go CLI behind `paper mcp` is replaced by the relay in ./relay.
#
# Re-run this after Paper raises its minimum desktop version: the build cannot
# auto-update, because Paper only publishes arm64 updates.
#
# usage: build.sh [--no-install]
#   PAPER_DMG=/path/to.dmg    use an already-downloaded disk image instead of the latest
#   PAPER_DEST=/path/App.app  install somewhere other than /Applications/Paper.app
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work="$here/build"
cache="$work/cache"
dest="${PAPER_DEST:-/Applications/Paper.app}"
dmg="${PAPER_DMG:-$cache/Paper-arm64.dmg}"
team_id=PA579U484X # Paper's Developer ID team; the source bundle must be signed by it
marker=PaperIntelRebuild
cli_path=dist/cli-bin/darwin-x64/paper

install=1
[ "${1:-}" = "--no-install" ] && install=0

fail() {
  echo "build.sh: $*" >&2
  exit 1
}

plist() {
  /usr/libexec/PlistBuddy -c "$1" "$2"
}

# fetch <url> <file>, with a progress bar only when someone is watching
fetch() {
  if [ -t 2 ]; then
    /usr/bin/curl -fL --progress-bar -o "$2" "$1"
  else
    /usr/bin/curl -fsSL -o "$2" "$1"
  fi
}

for tool in hdiutil ditto codesign lipo shasum go python3; do
  command -v "$tool" >/dev/null || fail "missing required tool: $tool"
done

rm -rf "$work/src" "$work/electron" "$work/out"
mkdir -p "$cache" "$work/src" "$work/electron" "$work/out"

if [ -z "${PAPER_DMG:-}" ]; then
  echo "==> Downloading Paper (arm64)"
  fetch https://download.paper.design/mac/dmg/arm64 "$dmg"
fi

echo "==> Copying Paper.app out of the disk image"
mnt=$(mktemp -d "$work/mnt.XXXXXX")
cleanup() {
  hdiutil detach "$mnt" -quiet 2>/dev/null || true
  rmdir "$mnt" 2>/dev/null || true
}
trap cleanup EXIT
hdiutil attach -nobrowse -readonly -noautoopen -quiet -mountpoint "$mnt" "$dmg"
src="$work/src/Paper.app"
ditto "$mnt/Paper.app" "$src"
hdiutil detach "$mnt" -quiet

codesign --verify --deep --strict "$src" || fail "source Paper.app has an invalid signature"
signer=$(codesign -dv "$src" 2>&1 | sed -n 's/^TeamIdentifier=//p')
[ "$signer" = "$team_id" ] || fail "source Paper.app is signed by '$signer', not Paper ($team_id)"

framework="Contents/Frameworks/Electron Framework.framework"
electron_version=$(plist 'Print :CFBundleVersion' "$src/$framework/Versions/A/Resources/Info.plist")
paper_version=$(plist 'Print :CFBundleShortVersionString' "$src/Contents/Info.plist")
echo "    Paper $paper_version on Electron $electron_version"

echo "==> Fetching Electron $electron_version (x64)"
zip="electron-v$electron_version-darwin-x64.zip"
release="https://github.com/electron/electron/releases/download/v$electron_version"
if [ ! -f "$cache/$zip" ]; then
  fetch "$release/$zip" "$cache/$zip.part"
  mv "$cache/$zip.part" "$cache/$zip"
fi
fetch "$release/SHASUMS256.txt" "$cache/SHASUMS256-$electron_version.txt"
want=$(awk -v name="*$zip" '$2 == name { print $1 }' "$cache/SHASUMS256-$electron_version.txt")
got=$(shasum -a 256 "$cache/$zip" | awk '{ print $1 }')
if [ -z "$want" ] || [ "$want" != "$got" ]; then
  rm -f "$cache/$zip"
  fail "checksum mismatch for $zip"
fi
ditto -x -k "$cache/$zip" "$work/electron"
x64="$work/electron/Electron.app"

echo "==> Swapping in x64 binaries"
out="$work/out/Paper.app"
ditto "$src" "$out"
cp "$x64/Contents/MacOS/Electron" "$out/Contents/MacOS/Paper"
for bundle in "$x64/Contents/Frameworks/"*.framework; do
  name=$(basename "$bundle")
  rm -rf "$out/Contents/Frameworks/$name"
  ditto "$bundle" "$out/Contents/Frameworks/$name"
done
for kind in "" " (GPU)" " (Plugin)" " (Renderer)"; do
  cp "$x64/Contents/Frameworks/Electron Helper$kind.app/Contents/MacOS/Electron Helper$kind" \
    "$out/Contents/Frameworks/Paper Helper$kind.app/Contents/MacOS/Paper Helper$kind"
done

# macOS loads this optional plug-in to customize the Dock tile while Paper is closed.
dock_framework="$out/Contents/Frameworks/PaperDockTile.framework"
dock_binary="$dock_framework/Contents/MacOS/PaperDockTile"
app_plist="$out/Contents/Info.plist"
if [ -f "$dock_binary" ] &&
   [ "$(plist 'Print :NSDockTilePlugIn' "$app_plist" 2>/dev/null)" = PaperDockTile.plugin ]; then
  dock_archs=$(lipo -archs "$dock_binary")
  if [ "$dock_archs" = arm64 ]; then
    echo "==> Removing the ARM-only Dock tile plug-in"
    plist 'Delete :NSDockTilePlugIn' "$app_plist"
    rm -f "$out/Contents/PlugIns/PaperDockTile.plugin"
    rm -rf "$dock_framework"
  fi
fi

echo "==> Building the x64 CLI relay"
res="$out/Contents/Resources"
rm -rf "$res/app.asar.unpacked/dist/cli-bin"
mkdir -p "$res/app.asar.unpacked/$(dirname "$cli_path")"
(cd "$here/relay" && GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=$paper_version-intel" -o "$res/app.asar.unpacked/$cli_path" .)

# The app looks its CLI up through the archive, so the x64 binary has to be listed in it.
python3 -I "$here/asar_patch.py" "$src/Contents/Resources/app.asar" "$res/app.asar" \
  --remove dist/cli-bin/darwin-arm64 \
  --add-unpacked "$cli_path" "$res/app.asar.unpacked/$cli_path"

# Stock Electron leaves ASAR integrity validation off; drop the hash of the original archive.
plist 'Delete :ElectronAsarIntegrity' "$app_plist"
plist "Add :$marker bool true" "$app_plist"

echo "==> Signing (ad hoc)"
find "$out" -name _CodeSignature -type d -prune -exec rm -rf {} +
xattr -cr "$out"
codesign --force --deep --sign - "$out" 2>/dev/null

echo "==> Verifying"
leftover=$(find "$out" -type f -exec sh -c '
  for f; do
    archs=$(lipo -archs "$f" 2>/dev/null) || continue
    [ "$archs" = x86_64 ] || echo "$archs  $f"
  done' sh {} +)
[ -z "$leftover" ] || fail "non-x86_64 binaries remain:"$'\n'"$leftover"
codesign --verify --deep --strict "$out" || fail "ad hoc signature did not verify"
runtime=$(ELECTRON_RUN_AS_NODE=1 "$out/Contents/MacOS/Paper" -p 'process.versions.electron + " " + process.arch')
[ "$runtime" = "$electron_version x64" ] || fail "unexpected runtime: $runtime"

if [ "$install" = 0 ]; then
  echo "==> Built $out"
  exit 0
fi

if [ -e "$dest" ]; then
  plist "Print :$marker" "$dest/Contents/Info.plist" >/dev/null 2>&1 ||
    fail "$dest exists and was not built by this script; move it aside first"
  if pgrep -f "$dest/Contents/MacOS/Paper" >/dev/null; then
    fail "Paper is running; quit it and run this again"
  fi
  rm -rf "$dest"
fi
ditto "$out" "$dest"
rm -rf "$work/src" "$work/electron" "$work/out"
echo "==> Installed $dest (Paper $paper_version, Electron $electron_version, x86_64)"
