#!/usr/bin/env bash
# Builds the Windows x64 release on Linux (the app needs no cgo on Windows):
#   OmniKit-<v>-windows-x64-setup.exe  per-user installer, no administrator rights
#   OmniKit-<v>-windows-x64.zip        unzip and run, no installer
# Both carry FFmpeg and whisper-cli in a bin folder next to omnikit.exe.
# The files are not code-signed, so Windows SmartScreen warns on first run.
#
#   scripts/release/package-windows.sh <tools-dir> <out-dir>
#
# <tools-dir> holds windows-amd64/ from build-ffmpeg.sh and build-whisper.sh.
# Needs: wails3, makensis (apt: nsis), zip.
source "$(dirname "$0")/lib.sh"

tools=${1:-}; out=${2:-}
[ -n "$tools" ] && [ -n "$out" ] || die "usage: $0 <tools-dir> <out-dir>"
tools=$(cd "$tools/windows-amd64" && pwd); mkdir -p "$out"; out=$(cd "$out" && pwd)
version=$(app_version)
"$RELEASE_DIR/check-version.sh"
command -v makensis >/dev/null || die "makensis (NSIS) is required"

cd "$ROOT_DIR"
log "Building omnikit.exe"
GOOS=windows wails3 task windows:build ARCH=amd64

stage="$WORK_DIR/windows/OmniKit"
rm -rf "$WORK_DIR/windows"; mkdir -p "$stage/bin"
cp bin/omnikit.exe "$stage/omnikit.exe"
cp "$tools"/ffmpeg.exe "$tools"/whisper-cli.exe "$tools"/*.dll "$stage/bin/"
{
  echo "Programs bundled with OmniKit $version. Each runs as a separate executable."
  for f in "$tools"/*.txt; do echo; cat "$f"; done
} >"$stage/bin/NOTICES.txt"
cp LICENSE "$stage/LICENSE.txt"
GOOS=windows GOARCH=amd64 "$RELEASE_DIR/third-party-notices.sh" "$stage/THIRD_PARTY_NOTICES.txt"

log "Creating the zip"
zipfile="$out/OmniKit-$version-windows-x64.zip"
rm -f "$zipfile"
(cd "$WORK_DIR/windows" && zip -qr9 "$zipfile" OmniKit)

log "Creating the installer"
nsis=build/windows/nsis
wails3 generate webview2bootstrapper -dir "$nsis"
makensis -V2 \
  -DWAILS_INSTALL_SCOPE=user -DREQUEST_EXECUTION_LEVEL=user \
  -DINFO_PRODUCTVERSION="$version" \
  -DARG_WAILS_AMD64_BINARY="$stage/omnikit.exe" \
  -DARG_EXTRA_BIN_DIR="$stage/bin" \
  -DARG_NOTICES_DIR="$stage" \
  -DARG_OUTFILE="$out/OmniKit-$version-windows-x64-setup.exe" \
  "$nsis/project.nsi"

log "Built $zipfile and the installer"
