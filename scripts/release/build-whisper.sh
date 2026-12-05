#!/usr/bin/env bash
# Gets the whisper-cli that release builds bundle (whisper.cpp, MIT).
#
#   scripts/release/build-whisper.sh <darwin-arm64|darwin-amd64|windows-amd64> <out-dir>
#
# macOS: builds a static whisper-cli from source with Metal (shader embedded),
# needs cmake. Windows: unpacks the upstream CPU build of the same tag:
# whisper-cli.exe plus the DLLs it loads (ggml picks the best ggml-cpu-*.dll for the CPU).
source "$(dirname "$0")/lib.sh"

target=${1:-}; out=${2:-}
[ -n "$target" ] && [ -n "$out" ] || die "usage: $0 <darwin-arm64|darwin-amd64|windows-amd64> <out-dir>"
mkdir -p "$out"; out=$(cd "$out" && pwd)
work="$WORK_DIR/whisper-$target"

case "$target" in
  darwin-arm64 | darwin-amd64)
    [ "$(uname -s)" = Darwin ] || die "$target builds on macOS"
    command -v cmake >/dev/null || die "cmake is required"
    arch=arm64; [ "$target" = darwin-amd64 ] && arch=x86_64
    log "whisper.cpp $WHISPER_VERSION ($target)"
    src=$(fetch "whisper.cpp-$WHISPER_VERSION.tar.gz" "$WHISPER_URL" "$WHISPER_SHA256")
    unpack "$src" "$work/src"
    opts=(-DCMAKE_BUILD_TYPE=Release -DCMAKE_OSX_ARCHITECTURES="$arch" -DCMAKE_OSX_DEPLOYMENT_TARGET=12.0
      -DBUILD_SHARED_LIBS=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_SDL2=OFF
      -DWHISPER_CURL=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_METAL=ON -DGGML_METAL_EMBED_LIBRARY=ON
      -DGGML_BLAS=ON -DGGML_BLAS_VENDOR=Apple)
    # Intel Macs: a static build cannot pick CPU features at run time, so target AVX2
    # (Haswell). Every Intel Mac that runs macOS 12 has it except the 2013 Mac Pro.
    [ "$arch" = x86_64 ] && opts+=(-DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON)
    cmake -S "$work/src" -B "$work/build" "${opts[@]}"
    cmake --build "$work/build" --config Release -j"$JOBS" --target whisper-cli
    cp "$work/build/bin/whisper-cli" "$out/whisper-cli"
    bad=$(otool -L "$out/whisper-cli" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/|/System/Library/)' || true)
    [ -z "$bad" ] || die "whisper-cli links non-system libraries: $bad"
    strip -x "$out/whisper-cli"
    ;;
  windows-amd64)
    log "whisper.cpp $WHISPER_VERSION (upstream Windows build)"
    zip=$(fetch "whisper-bin-x64-$WHISPER_VERSION.zip" "$WHISPER_WIN_URL" "$WHISPER_WIN_SHA256")
    rm -rf "$work"; mkdir -p "$work"
    unzip -q "$zip" -d "$work"
    rel="$work/Release"
    [ -f "$rel/whisper-cli.exe" ] || die "whisper-cli.exe missing from $WHISPER_WIN_URL"
    cp "$rel/whisper-cli.exe" "$rel/whisper.dll" "$rel"/ggml*.dll "$out/"
    ;;
  *) die "unknown target $target" ;;
esac

{
  echo "whisper.cpp $WHISPER_VERSION built for OmniKit ($target). License: MIT."
  echo "Source code: $WHISPER_URL"
} >"$out/whisper-$target.txt"
log "whisper-cli ready in $out"
