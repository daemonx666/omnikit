#!/usr/bin/env bash
# Build both Apple silicon and universal disk images from the same Wails build.
# scripts/release/package-macos.sh <tools-dir> <out-dir>
# The input contains darwin-arm64/ and darwin-amd64/ from our media builds.
source "$(dirname "$0")/lib.sh"

tools=${1:-}; out=${2:-}
[ -n "$tools" ] && [ -n "$out" ] || die "usage: $0 <tools-dir> <out-dir>"
[ "$(uname -s)" = Darwin ] || die "run on macOS"
[ "$(sysctl -in sysctl.proc_translated 2>/dev/null || true)" != 1 ] || die "Run the build from a native terminal"
host=$(uname -m)
tools=$(cd "$tools" && pwd); mkdir -p "$out"; out=$(cd "$out" && pwd)
version=$(app_version)
"$RELEASE_DIR/check-version.sh"

cd "$ROOT_DIR"
log "Building the universal app binary"
wails3 task darwin:build:universal
lipo bin/omnikit -verify_arch arm64 x86_64
stage=$(mktemp -d "$WORK_DIR/macos.XXXXXXXX")
"$RELEASE_DIR/third-party-notices.sh" "$stage/THIRD_PARTY_NOTICES.txt"

sign=(codesign --force --sign -)
if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  sign=(codesign --force --timestamp --options runtime --sign "$MACOS_SIGN_IDENTITY")
fi

# Validate both slices statically. Never force execution of an Intel slice on
# Apple silicon: doing that even for --help triggers a Rosetta system alert.
verify_binary() {
  local binary=$1 flavor=$2
  [ -x "$binary" ] || die "not executable: $binary"
  if [ "$flavor" = arm64 ]; then
    [ "$(lipo -archs "$binary")" = arm64 ] || die "expected only arm64: $binary"
  else
    lipo "$binary" -verify_arch arm64 x86_64 || die "missing universal slice: $binary"
  fi
}

package_image() {
  local flavor=$1 root app res prog f dmg
  local -a notices
  root="$stage/$flavor"
  app="$root/OmniKit.app"
  res="$app/Contents/Resources"
  mkdir -p "$app/Contents/MacOS" "$res/bin"
  cp build/darwin/Info.plist "$app/Contents/Info.plist"
  [ "$(plutil -extract LSRequiresNativeExecution raw -o - "$app/Contents/Info.plist")" = true ] ||
    die "Info.plist must require native execution"
  cp build/darwin/icons.icns "$res/"
  [ ! -f build/darwin/Assets.car ] || cp build/darwin/Assets.car "$res/"
  cp LICENSE "$res/LICENSE.txt"
  cp "$stage/THIRD_PARTY_NOTICES.txt" "$res/"

  log "Preparing $flavor app and media programs"
  notices=("$tools"/darwin-arm64/*.txt)
  if [ "$flavor" = arm64 ]; then
    lipo bin/omnikit -thin arm64 -output "$app/Contents/MacOS/omnikit"
    for prog in ffmpeg whisper-cli; do
      cp "$tools/darwin-arm64/$prog" "$res/bin/$prog"
    done
  else
    cp bin/omnikit "$app/Contents/MacOS/omnikit"
    notices+=("$tools"/darwin-amd64/*.txt)
    for prog in ffmpeg whisper-cli; do
      lipo -create -output "$res/bin/$prog" "$tools/darwin-arm64/$prog" "$tools/darwin-amd64/$prog"
    done
  fi
  chmod 755 "$app/Contents/MacOS/omnikit" "$res/bin/ffmpeg" "$res/bin/whisper-cli"
  {
    echo "Programs bundled with OmniKit $version. Each runs as a separate executable."
    for f in "${notices[@]}"; do echo; cat "$f"; done
  } >"$res/bin/NOTICES.txt"
  for f in "$app/Contents/MacOS/omnikit" "$res/bin/ffmpeg" "$res/bin/whisper-cli"; do
    verify_binary "$f" "$flavor"
  done

  xattr -cr "$app"
  "${sign[@]}" "$res/bin/ffmpeg" "$res/bin/whisper-cli"
  "${sign[@]}" --entitlements build/darwin/entitlements.plist "$app"
  codesign --verify --deep --strict --all-architectures "$app"
  if [ "$host" = arm64 ] || [ "$flavor" = universal ]; then
    "$res/bin/ffmpeg" -hide_banner -version | sed -n '1p'
    "$res/bin/whisper-cli" --help >/dev/null 2>&1 || die "whisper-cli does not start"
  fi

  dmg="$out/OmniKit-$version-macos-$flavor.dmg"
  ln -s /Applications "$root/Applications"
  hdiutil create -volname "OmniKit $version" -srcfolder "$root" -fs HFS+ -format UDZO -ov "$dmg" >/dev/null
  if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
    codesign --force --timestamp --sign "$MACOS_SIGN_IDENTITY" "$dmg"
    if [ -n "${APPLE_ID:-}" ] && [ -n "${APPLE_TEAM_ID:-}" ] && [ -n "${APPLE_APP_PASSWORD:-}" ]; then
      xcrun notarytool submit "$dmg" --apple-id "$APPLE_ID" --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD" --wait
      xcrun stapler staple "$dmg"
    fi
  fi
  hdiutil verify "$dmg" >/dev/null
  log "Built $dmg"
}

package_image arm64
package_image universal
