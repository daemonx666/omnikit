#!/usr/bin/env bash
# Checks that every place that stores the app version agrees with frontend/package.json,
# and, given a tag such as v0.1.0, that the tag matches too.
#
#   scripts/release/check-version.sh [tag]
source "$(dirname "$0")/lib.sh"

v=$(app_version)
[[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "frontend/package.json version '$v' is not X.Y.Z"
fail=0
check() { # <file> <found>
  if [ "$2" != "$v" ]; then echo "version mismatch: $1 has '$2', package.json has '$v'" >&2; fail=1; fi
}
plist="$ROOT_DIR/build/darwin/Info.plist"
for key in CFBundleShortVersionString CFBundleVersion; do
  check "Info.plist $key" "$(grep -A1 "<key>$key</key>" "$plist" | sed -n 's/.*<string>\(.*\)<\/string>.*/\1/p')"
done
info="$ROOT_DIR/build/windows/info.json"
for key in file_version product_version FileVersion ProductVersion; do
  check "info.json $key" "$(sed -n "s/.*\"$key\": *\"\([^\"]*\)\".*/\1/p" "$info" | head -1)"
done
check "wails.exe.manifest" "$(sed -n 's/.*name="io.github.daemonx666.omnikit" version="\([0-9.]*\)\.0".*/\1/p' "$ROOT_DIR/build/windows/wails.exe.manifest")"
if [ -n "${1:-}" ] && [ "$1" != "v$v" ]; then
  echo "tag $1 does not match version v$v" >&2; fail=1
fi
[ "$fail" = 0 ] || exit 1
echo "version $v"
