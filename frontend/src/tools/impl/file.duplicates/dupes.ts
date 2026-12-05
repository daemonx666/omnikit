// Selection rules for the duplicate finder. A group always keeps at least one copy:
// every rule marks all copies except one, and manual toggles are refused for the last kept copy.

export interface DupeFile {
  path: string;
  size: number;
  /** Unix ms */
  modTime: number;
}

export interface DupeGroup {
  size: number;
  hash: string;
  files: DupeFile[];
}

export type KeepRule = "newest" | "oldest" | "shortest" | "folder";

const sepOf = (p: string) => (p.includes("\\") && !p.includes("/") ? "\\" : "/");

/** Is `path` inside `folder` (case-insensitive on the prefix, either separator)? */
export function isInFolder(path: string, folder: string): boolean {
  if (!folder) return false;
  const norm = (s: string) => s.replace(/\\/g, "/").replace(/\/+$/, "").toLowerCase();
  const f = norm(folder);
  const p = norm(path);
  return p.startsWith(f + "/");
}

function byPath(a: DupeFile, b: DupeFile): number {
  return a.path.length - b.path.length || (a.path < b.path ? -1 : a.path > b.path ? 1 : 0);
}

/** Index of the copy to keep for a rule. `folder` is used by the "folder" rule. */
export function pickKeep(files: DupeFile[], rule: KeepRule, folder = ""): number {
  if (files.length === 0) return -1;
  const order = files.map((f, i) => ({ f, i }));
  let pool = order;
  if (rule === "folder") {
    const inside = order.filter((x) => isInFolder(x.f.path, folder));
    if (inside.length) pool = inside;
  }
  const cmp = (a: { f: DupeFile }, b: { f: DupeFile }) => {
    if (rule === "newest") return b.f.modTime - a.f.modTime || byPath(a.f, b.f);
    if (rule === "oldest") return a.f.modTime - b.f.modTime || byPath(a.f, b.f);
    return byPath(a.f, b.f);
  };
  return [...pool].sort(cmp)[0].i;
}

/** Paths to delete under a rule: every copy except the one kept, in every group. */
export function autoSelect(groups: DupeGroup[], rule: KeepRule, folder = ""): Set<string> {
  const out = new Set<string>();
  for (const g of groups) {
    const keep = pickKeep(g.files, rule, folder);
    g.files.forEach((f, i) => i !== keep && out.add(f.path));
  }
  return out;
}

/** Can this copy be ticked without selecting the whole group? */
export function canSelect(group: DupeGroup, selected: Set<string>, path: string): boolean {
  if (selected.has(path)) return true; // un-ticking is always allowed
  const remaining = group.files.filter((f) => f.path !== path && !selected.has(f.path)).length;
  return remaining >= 1;
}

/** Make a selection safe: if a group has every copy selected, keep its first copy. */
export function enforceKeepOne(groups: DupeGroup[], selected: Set<string>): Set<string> {
  const out = new Set(selected);
  for (const g of groups) {
    if (g.files.length && g.files.every((f) => out.has(f.path))) out.delete(g.files[0].path);
  }
  return out;
}

export function summarize(groups: DupeGroup[], selected: Set<string>): { count: number; bytes: number } {
  let count = 0;
  let bytes = 0;
  for (const g of groups) {
    for (const f of g.files) {
      if (selected.has(f.path)) {
        count++;
        bytes += f.size;
      }
    }
  }
  return { count, bytes };
}

/** Wasted bytes of a group: all copies but one. */
export const wasted = (g: DupeGroup) => g.size * Math.max(0, g.files.length - 1);

/** The shape Go's TrashDuplicates wants, only for groups that have something selected. */
export function trashRequest(groups: DupeGroup[], selected: Set<string>): { all: string[]; delete: string[] }[] {
  const out: { all: string[]; delete: string[] }[] = [];
  for (const g of groups) {
    const del = g.files.filter((f) => selected.has(f.path)).map((f) => f.path);
    if (del.length) out.push({ all: g.files.map((f) => f.path), delete: del });
  }
  return out;
}

/** Remove deleted paths; a group with fewer than two copies is no longer a duplicate. */
export function withoutPaths(groups: DupeGroup[], gone: Set<string>): DupeGroup[] {
  return groups
    .map((g) => ({ ...g, files: g.files.filter((f) => !gone.has(f.path)) }))
    .filter((g) => g.files.length > 1);
}

export const EXT_PRESETS: Record<string, string> = {
  images: "jpg,jpeg,png,gif,webp,heic,bmp,tiff,raw,cr2,nef,arw",
  video: "mp4,mov,mkv,avi,wmv,flv,webm,m4v",
  audio: "mp3,flac,wav,m4a,aac,ogg,wma",
  docs: "pdf,doc,docx,xls,xlsx,ppt,pptx,txt,md,csv,odt",
  archives: "zip,rar,7z,tar,gz,bz2,xz,dmg,iso",
};

/** "jpg, .PNG ,,x" → ["jpg","png","x"] */
export function parseExts(text: string): string[] {
  return [...new Set(text.split(/[,\s;]+/).map((s) => s.trim().replace(/^\./, "").toLowerCase()).filter(Boolean))];
}

export function parentOf(path: string): string {
  const s = sepOf(path);
  const i = path.lastIndexOf(s);
  return i <= 0 ? path : path.slice(0, i);
}
