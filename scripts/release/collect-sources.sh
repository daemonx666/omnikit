#!/usr/bin/env bash
# Copies the exact source archives of the bundled programs into <out-dir>, for
# attaching to the GitHub release (FFmpeg and LAME are LGPL: their source must be
# available from the same place as the binaries).
#
#   scripts/release/collect-sources.sh <out-dir>
source "$(dirname "$0")/lib.sh"

out=${1:-}; [ -n "$out" ] || die "usage: $0 <out-dir>"
mkdir -p "$out"
cp "$(fetch "ffmpeg-$FFMPEG_VERSION.tar.gz" "$FFMPEG_URL" "$FFMPEG_SHA256")" "$out/source-ffmpeg-$FFMPEG_VERSION.tar.gz"
cp "$(fetch "lame-$LAME_VERSION.tar.gz" "$LAME_URL" "$LAME_SHA256")" "$out/source-lame-$LAME_VERSION.tar.gz"
cp "$(fetch "opus-$OPUS_VERSION.tar.gz" "$OPUS_URL" "$OPUS_SHA256")" "$out/source-opus-$OPUS_VERSION.tar.gz"
cp "$(fetch "libvpx-$VPX_VERSION.tar.gz" "$VPX_URL" "$VPX_SHA256")" "$out/source-libvpx-$VPX_VERSION.tar.gz"
cp "$(fetch "zlib-$ZLIB_VERSION.tar.gz" "$ZLIB_URL" "$ZLIB_SHA256")" "$out/source-zlib-$ZLIB_VERSION.tar.gz"
cp "$(fetch "nv-codec-headers-$NVHEADERS_VERSION.tar.gz" "$NVHEADERS_URL" "$NVHEADERS_SHA256")" "$out/source-nv-codec-headers-$NVHEADERS_VERSION.tar.gz"
cp "$(fetch "whisper.cpp-$WHISPER_VERSION.tar.gz" "$WHISPER_URL" "$WHISPER_SHA256")" "$out/source-whisper.cpp-$WHISPER_VERSION.tar.gz"
ls -1 "$out"
