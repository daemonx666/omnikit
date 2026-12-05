#!/usr/bin/env bash
# Builds the FFmpeg that release builds bundle: one static executable, licensed
# LGPL-2.1-or-later (no --enable-gpl, --enable-nonfree or --enable-version3), with
# LAME (MP3), Opus and libvpx (VP9) compiled in and the system hardware encoders
# (VideoToolbox / AudioToolbox on macOS; Media Foundation, NVENC, D3D11 on Windows).
# Networking is disabled: OmniKit only ever gives FFmpeg local files.
#
#   scripts/release/build-ffmpeg.sh <darwin-arm64|darwin-amd64|windows-amd64> <out-dir>
#
# macOS targets build on macOS (either CPU; Intel needs nasm). The Windows target
# cross-compiles on Linux with mingw-w64 (apt: mingw-w64 nasm make pkg-config).
source "$(dirname "$0")/lib.sh"

target=${1:-}; out=${2:-}
[ -n "$target" ] && [ -n "$out" ] || die "usage: $0 <darwin-arm64|darwin-amd64|windows-amd64> <out-dir>"
mkdir -p "$out"; out=$(cd "$out" && pwd)

work="$WORK_DIR/ffmpeg-$target"
prefix="$work/prefix"
rm -rf "$prefix"; mkdir -p "$prefix/include" "$prefix/lib"
export PKG_CONFIG_PATH="$prefix/lib/pkgconfig" PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig"

case "$target" in
  darwin-arm64 | darwin-amd64)
    [ "$(uname -s)" = Darwin ] || die "$target builds on macOS"
    if [ "$target" = darwin-arm64 ]; then arch=arm64; host=aarch64-apple-darwin; vpx_target=arm64-darwin21-gcc
    else arch=x86_64; host=x86_64-apple-darwin; vpx_target=x86_64-darwin21-gcc; fi
    min="-mmacosx-version-min=12.0"
    export MACOSX_DEPLOYMENT_TARGET=12.0
    cc="clang -arch $arch"
    export CC="$cc" CXX="clang++ -arch $arch" CFLAGS="-O2 $min" CXXFLAGS="-O2 $min" LDFLAGS="-arch $arch $min"
    exe=ffmpeg
    ;;
  windows-amd64)
    cross=x86_64-w64-mingw32-
    command -v "${cross}gcc" >/dev/null || die "install mingw-w64 (x86_64-w64-mingw32-gcc)"
    arch=x86_64; host=x86_64-w64-mingw32; vpx_target=x86_64-win64-gcc
    export CC="${cross}gcc" CXX="${cross}g++" AR="${cross}ar" RANLIB="${cross}ranlib" CFLAGS="-O2" CXXFLAGS="-O2" LDFLAGS="-static"
    exe=ffmpeg.exe
    ;;
  *) die "unknown target $target" ;;
esac
if [ "$arch" = x86_64 ]; then command -v nasm >/dev/null || die "nasm is required for x86_64 builds"; fi

autotools() { # <src dir> <configure args...>
  local dir=$1; shift
  (cd "$dir" && ./configure --host="$host" --prefix="$prefix" --disable-shared --enable-static "$@" && make -j"$JOBS" && make install)
}

# --- LAME (MP3) ---
log "LAME $LAME_VERSION ($target)"
src=$(fetch "lame-$LAME_VERSION.tar.gz" "$LAME_URL" "$LAME_SHA256")
unpack "$src" "$work/lame"
# 3.100 exports a symbol that no longer exists, which breaks the macOS link.
sed -i.bak '/lame_init_old/d' "$work/lame/include/libmp3lame.sym"
autotools "$work/lame" --disable-frontend --disable-decoder --disable-gtktest --enable-nasm=no

# --- Opus ---
log "Opus $OPUS_VERSION ($target)"
src=$(fetch "opus-$OPUS_VERSION.tar.gz" "$OPUS_URL" "$OPUS_SHA256")
unpack "$src" "$work/opus"
autotools "$work/opus" --disable-doc --disable-extra-programs

# --- libvpx (VP8/VP9) ---
log "libvpx $VPX_VERSION ($target)"
src=$(fetch "libvpx-$VPX_VERSION.tar.gz" "$VPX_URL" "$VPX_SHA256")
unpack "$src" "$work/vpx"
(
  cd "$work/vpx"
  vpx_env=(LD="$CC")
  [ "$target" = windows-amd64 ] && vpx_env=(CROSS="$cross")
  [ "$arch" = x86_64 ] && vpx_env+=(AS=nasm)
  env "${vpx_env[@]}" ./configure --target="$vpx_target" --prefix="$prefix" \
    --disable-shared --enable-static --enable-pic --enable-vp9-highbitdepth \
    --disable-examples --disable-tools --disable-docs --disable-unit-tests
  make -j"$JOBS"
  make install
)

extra=()
if [ "$target" = windows-amd64 ]; then
  # --- zlib (macOS has it in the system) ---
  log "zlib $ZLIB_VERSION"
  src=$(fetch "zlib-$ZLIB_VERSION.tar.gz" "$ZLIB_URL" "$ZLIB_SHA256")
  unpack "$src" "$work/zlib"
  (cd "$work/zlib" && make -f win32/Makefile.gcc PREFIX="$cross" BINARY_PATH="$prefix/bin" \
    INCLUDE_PATH="$prefix/include" LIBRARY_PATH="$prefix/lib" -j"$JOBS" install)
  # --- NVENC headers ---
  log "nv-codec-headers $NVHEADERS_VERSION"
  src=$(fetch "nv-codec-headers-$NVHEADERS_VERSION.tar.gz" "$NVHEADERS_URL" "$NVHEADERS_SHA256")
  unpack "$src" "$work/nvheaders"
  make -C "$work/nvheaders" PREFIX="$prefix" install
  extra=(--target-os=mingw32 --cross-prefix="$cross" --enable-zlib
    --enable-mediafoundation --enable-d3d11va --enable-dxva2 --enable-ffnvcodec --enable-nvenc
    --extra-ldflags="-static -L$prefix/lib")
else
  extra=(--target-os=darwin --cc="$cc" --enable-zlib --enable-bzlib --enable-iconv
    --enable-videotoolbox --enable-audiotoolbox --enable-avfoundation
    --extra-ldflags="$LDFLAGS -L$prefix/lib" --extra-libs=-liconv)
fi

# --- FFmpeg ---
log "FFmpeg $FFMPEG_VERSION ($target)"
src=$(fetch "ffmpeg-$FFMPEG_VERSION.tar.gz" "$FFMPEG_URL" "$FFMPEG_SHA256")
unpack "$src" "$work/ffmpeg"
# The GitHub archive has no FF_VERSION file; without one FFmpeg names itself after
# the git commit of whatever repository it sits in (OmniKit's).
echo "$FFMPEG_VERSION" >"$work/ffmpeg/FF_VERSION"
# The cross-compile flags keep configure from probing the build machine.
unset CC CXX AR RANLIB CFLAGS CXXFLAGS LDFLAGS
configure_args=(
  --prefix="$work/ffmpeg-install" --enable-cross-compile --arch="$arch"
  --pkg-config=pkg-config --pkg-config-flags=--static
  --extra-cflags="-I$prefix/include ${min:-}" --extra-version=omnikit
  --disable-autodetect --disable-shared --enable-static --disable-debug --disable-doc
  --disable-ffplay --disable-ffprobe --disable-network
  --enable-libmp3lame --enable-libopus --enable-libvpx
  "${extra[@]}"
)
(cd "$work/ffmpeg" && ./configure "${configure_args[@]}" && make -j"$JOBS")

# The license is decided by configure; refuse anything but LGPL v2.1+.
for flag in GPL NONFREE VERSION3; do
  grep -q "^#define CONFIG_$flag 0" "$work/ffmpeg/config.h" || die "FFmpeg was configured with $flag"
done

cp "$work/ffmpeg/$exe" "$out/$exe"
case "$target" in
  darwin-*)
    # Only system libraries may be linked dynamically.
    bad=$(otool -L "$out/$exe" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/|/System/Library/)' || true)
    [ -z "$bad" ] || die "ffmpeg links non-system libraries: $bad"
    strip -x "$out/$exe"
    ;;
  windows-*)
    bad=$("${cross}objdump" -p "$out/$exe" | sed -n 's/^\s*DLL Name: //p' | grep -viE '^(kernel32|user32|gdi32|advapi32|ole32|oleaut32|shell32|shlwapi|ws2_32|bcrypt|secur32|psapi|mfplat|mfuuid|strmiids|d3d11|dxgi|d3d9|dxva2|msvcrt|ucrtbase|api-ms-win-.*|vfw32|avicap32|mf|mfreadwrite|evr|ntdll|winmm|uuid|crypt32)\.dll$' || true)
    [ -z "$bad" ] || die "ffmpeg.exe needs non-system DLLs: $bad"
    "${cross}strip" "$out/$exe"
    ;;
esac

# Record exactly how it was built, for the LGPL notice shipped next to it.
{
  echo "FFmpeg $FFMPEG_VERSION built for OmniKit ($target)."
  echo "License: LGPL-2.1-or-later. Source code: $FFMPEG_URL"
  echo "Libraries: LAME $LAME_VERSION (LGPL-2.0-or-later), Opus $OPUS_VERSION (BSD-3-Clause), libvpx $VPX_VERSION (BSD-3-Clause)$([ "$target" = windows-amd64 ] && echo ", zlib $ZLIB_VERSION (zlib), nv-codec-headers $NVHEADERS_VERSION (MIT)")."
  echo "The same source archives are attached to every OmniKit release on GitHub."
  echo "You may replace this program with your own FFmpeg build (Settings -> Components)."
  echo
  echo "configure ${configure_args[*]}"
} >"$out/ffmpeg-$target.txt"

log "Built $out/$exe"
