// pnpm groups versions and paths under a single name. Read each installed
// manifest so an older release's license is never attached to a newer one.
const fs = require("node:fs");
const path = require("node:path");
const fallbacks = require("./npm-notices.json");
const groups = JSON.parse(fs.readFileSync(0, "utf8"));
const seen = new Set();
const rule = "---------------------------------------------------";

for (const [license, packages] of Object.entries(groups)) {
  for (const pkg of packages) {
    for (const dir of pkg.paths ?? [pkg.path]) {
      if (!dir) throw new Error(`Missing package path for ${pkg.name}`);
      const manifest = JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8"));
      const id = `${manifest.name}@${manifest.version}`;
      if (seen.has(id)) continue;
      seen.add(id);
      const files = fs.readdirSync(dir, { withFileTypes: true })
        .filter((f) => f.isFile() && /^(licen[cs]e|copying|notice)/i.test(f.name))
        .map((f) => f.name).sort();
      const file = files.find((n) => /^licen[cs]e(?:\.\w+)?$/i.test(n)) ?? files[0];
      console.log(`\n${rule}\n${manifest.name} ${manifest.version} (${license})\n${rule}`);
      if (file) {
        console.log(fs.readFileSync(path.join(dir, file), "utf8"));
        continue;
      }
      // Some npm tarballs leave the license in the upstream repository.
      const record = fallbacks.find((r) => r.license === license && r.packages.includes(id));
      if (!record) {
        console.warn(`No bundled license text for ${id} (${license})`);
        console.log(`Package metadata: https://registry.npmjs.org/${manifest.name}/${manifest.version}`);
        continue;
      }
      console.log(`Source: ${record.source}`);
      if (record.note) console.log(record.note);
      console.log("\n" + record.lines.join("\n"));
    }
  }
}
