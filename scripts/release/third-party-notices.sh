#!/usr/bin/env bash
# Writes THIRD_PARTY_NOTICES.txt: the license text of every Go module compiled
# into the app (for GOOS/GOARCH as set) and every npm package in the front-end
# bundle. Bundled programs (FFmpeg, whisper-cli) have their own NOTICES.txt.
#
#   scripts/release/third-party-notices.sh <out-file>
source "$(dirname "$0")/lib.sh"

out=${1:-}; [ -n "$out" ] || die "usage: $0 <out-file>"
cd "$ROOT_DIR"

license_file() { # <dir>: prints the first license-like file in dir
  find "$1" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) 2>/dev/null | sort | head -1
}

{
  echo "OmniKit $(app_version) includes the following third-party software."
  echo "OmniKit itself is MIT-licensed: https://github.com/daemonx666/omnikit"
  echo

  echo "==================== Go modules ===================="
  go list -tags production -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}	{{.Version}}	{{.Dir}}{{end}}{{end}}' . | sort -u |
    while IFS=$'\t' read -r path version dir; do
      [ -n "$path" ] || continue
      f=$(license_file "$dir")
      # Modules in a sub-folder of a repository keep the license at the root.
      d=$dir
      while [ -z "$f" ] && [ "$d" != "/" ] && [[ "$d" == *@* ]]; do d=$(dirname "$d"); f=$(license_file "$d"); done
      echo
      echo "---------------------------------------------------"
      echo "$path $version"
      echo "---------------------------------------------------"
      if [ -n "$f" ]; then cat "$f"; else echo "(license file not found; see https://pkg.go.dev/$path?tab=licenses)"; fi
    done

  echo
  echo "==================== JavaScript packages ===================="
  (cd frontend && pnpm licenses list --prod --json) | node -e '
    const fs = require("fs"), path = require("path");
    const data = JSON.parse(fs.readFileSync(0, "utf8"));
    for (const [license, pkgs] of Object.entries(data)) {
      for (const p of pkgs) {
        for (const dir of p.paths ?? [p.path]) {
          if (!dir) continue;
          const f = fs.readdirSync(dir).find((n) => /^(licen[cs]e|copying|notice)/i.test(n));
          console.log("\n---------------------------------------------------");
          console.log(`${p.name} ${(p.versions ?? [p.version]).join(", ")} (${license})`);
          console.log("---------------------------------------------------");
          console.log(f ? fs.readFileSync(path.join(dir, f), "utf8") : `(license text not included; ${license})`);
          break;
        }
      }
    }'
} >"$out"
echo "wrote $out ($(wc -l <"$out" | tr -d ' ') lines)"
