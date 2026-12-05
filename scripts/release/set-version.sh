#!/usr/bin/env bash
# Sets the app version everywhere it is stored.
#
#   scripts/release/set-version.sh 0.2.0
source "$(dirname "$0")/lib.sh"

new=${1:-}
[[ "$new" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "usage: $0 X.Y.Z"
old=$(app_version)

edit() { # <file> <sed expression>; portable in-place edit
  sed -e "$2" "$1" >"$1.tmp" && mv "$1.tmp" "$1"
}
edit "$ROOT_DIR/frontend/package.json" "s/^  \"version\": \"$old\"/  \"version\": \"$new\"/"
edit "$ROOT_DIR/build/darwin/Info.plist" "/<key>CFBundle\(Short\)\{0,1\}Version\(String\)\{0,1\}<\/key>/{n;s/<string>[^<]*<\/string>/<string>$new<\/string>/;}"
edit "$ROOT_DIR/build/windows/info.json" "s/\(\"[A-Za-z_]*[vV]ersion\": *\"\)[^\"]*\"/\1$new\"/"
edit "$ROOT_DIR/build/windows/wails.exe.manifest" "s/\(name=\"io.github.daemonx666.omnikit\" version=\"\)[0-9.]*\"/\1$new.0\"/"
edit "$ROOT_DIR/build/config.yml" "s/^\(  version: \"\)[^\"]*\"/\1$new\"/"
"$RELEASE_DIR/check-version.sh"
echo "Set version $old -> $new. Add a section for $new to CHANGELOG.md."
