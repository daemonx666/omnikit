#!/usr/bin/env bash
# Builds the macOS release: a universal (Apple silicon + Intel) OmniKit.app with
# FFmpeg and whisper-cli in Contents/Resources/bin, packed in a .dmg.
#
#   scripts/release/package-macos.sh <tools-dir> <out-dir>
#
# <tools-dir> holds darwin-arm64/ and darwin-amd64/ from build-ffmpeg.sh and
# build-whisper.sh. Signing:
#   - MACOS_SIGN_IDENTITY set ("Developer ID Application: …", certificate in the
#     keychain): signs with the hardened runtime; with APPLE_ID, APPLE_TEAM_ID and
#     APPLE_APP_PASSWORD also set, notarizes and staples the .dmg.
#   - otherwise: ad-hoc signature (Apple silicon requires one). Users then open the
#     app once from System Settings → Privacy & Security → Open Anyway.
source "$(dirname "$0")/lib.sh"

tools=${1:-}; out=${2:-}
[ -n "$tools" ] && [ -n "$out" ] || die "usage: $0 <tools-dir> <out-dir>"
[ "$(uname -s)" = Darwin ] || die "run on macOS"
tools=$(cd "$tools" && pwd); mkdir -p "$out"; out=$(cd "$out" && pwd)
version=$(app_version)
"$RELEASE_DIR/check-version.sh"

cd "$ROOT_DIR"
log "Building the universal app binary"
wails3 task darwin:build:universal

stage="$WORK_DIR/macos"
app="$stage/OmniKit.app"
rm -rf "$stage"; mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources/bin"
cp bin/omnikit "$app/Contents/MacOS/omnikit"
cp build/darwin/Info.plist "$app/Contents/Info.plist"
cp build/darwin/icons.icns "$app/Contents/Resources/"
[ -f build/darwin/Assets.car ] && cp build/darwin/Assets.car "$app/Contents/Resources/"

log "Adding FFmpeg and whisper-cli"
for prog in ffmpeg whisper-cli; do
  lipo -create -output "$app/Contents/Resources/bin/$prog" "$tools/darwin-arm64/$prog" "$tools/darwin-amd64/$prog"
  chmod 755 "$app/Contents/Resources/bin/$prog"
done
notices="$app/Contents/Resources/bin/NOTICES.txt"
{
  echo "Programs bundled with OmniKit $version. Each runs as a separate executable."
  for f in "$tools"/darwin-arm64/*.txt "$tools"/darwin-amd64/*.txt; do echo; cat "$f"; done
} >"$notices"
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
"$RELEASE_DIR/third-party-notices.sh" "$app/Contents/Resources/THIRD_PARTY_NOTICES.txt"

xattr -cr "$app"
if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  log "Signing with $MACOS_SIGN_IDENTITY"
  sign=(codesign --force --timestamp --options runtime --sign "$MACOS_SIGN_IDENTITY")
  "${sign[@]}" "$app/Contents/Resources/bin/ffmpeg" "$app/Contents/Resources/bin/whisper-cli"
  "${sign[@]}" --entitlements build/darwin/entitlements.plist "$app"
else
  log "Ad-hoc signing (no Developer ID)"
  codesign --force --sign - "$app/Contents/Resources/bin/ffmpeg" "$app/Contents/Resources/bin/whisper-cli"
  codesign --force --sign - --entitlements build/darwin/entitlements.plist "$app"
fi
codesign --verify --deep --strict "$app"

# Quick check that the bundled programs run on this Mac.
"$app/Contents/Resources/bin/ffmpeg" -hide_banner -version | sed -n '1p'
"$app/Contents/Resources/bin/whisper-cli" --help >/dev/null 2>&1 || die "whisper-cli does not start"

log "Creating the disk image"
dmg="$out/OmniKit-$version-macos-universal.dmg"
dmgdir="$stage/dmg"
mkdir -p "$dmgdir"
ditto "$app" "$dmgdir/OmniKit.app"
ln -s /Applications "$dmgdir/Applications"
rm -f "$dmg"
hdiutil create -volname "OmniKit $version" -srcfolder "$dmgdir" -fs HFS+ -format UDZO -ov "$dmg" >/dev/null

if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  codesign --force --timestamp --sign "$MACOS_SIGN_IDENTITY" "$dmg"
  if [ -n "${APPLE_ID:-}" ] && [ -n "${APPLE_TEAM_ID:-}" ] && [ -n "${APPLE_APP_PASSWORD:-}" ]; then
    log "Notarizing"
    xcrun notarytool submit "$dmg" --apple-id "$APPLE_ID" --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD" --wait
    xcrun stapler staple "$dmg"
  fi
fi

log "Built $dmg"
