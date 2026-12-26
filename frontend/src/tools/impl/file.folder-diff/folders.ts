export type Status = "added" | "removed" | "same" | "changed" | "skipped";
export type Scope = Status | "all" | "different";
export type Reason =
  | "symlink"
  | "special"
  | "permission"
  | "unreadable"
  | "too_large"
  | "changed_during_scan"
  | "type_mismatch"
  | "counterpart_unreadable";
export interface FolderRow {
  path: string;
  status: Status;
  leftSize: number;
  rightSize: number;
  reason?: Reason;
}
export interface Comparison {
  rows: FolderRow[];
  skipped: number;
  bytesRead: number;
}
export interface LocalFolder {
  type: "local";
  name: string;
  files: ReadonlyMap<string, File>;
  example?: boolean;
}
export type Folder = LocalFolder | { type: "native"; name: string; root: string };

const MiB = 1024 * 1024;
const entryLimit = 20_000;
const maxFile = 64 * MiB;
const readLimit = 256 * MiB;
const ignored = new Set([".git", ".hg", ".svn", "node_modules", ".ds_store", "thumbs.db"]);
const isDifference = (s: Status) => s === "added" || s === "removed" || s === "changed";
const statusOrder: Record<Status, number> = { changed: 0, added: 1, removed: 2, skipped: 3, same: 4 };
export function sorted(rows: FolderRow[]) {
  return rows
    .slice()
    .sort((a, b) => statusOrder[a.status] - statusOrder[b.status] || (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
}
export function counts(rows: FolderRow[]) {
  const result = { all: rows.length, different: 0, added: 0, removed: 0, same: 0, changed: 0, skipped: 0 };
  for (const row of rows) {
    result[row.status]++;
    if (isDifference(row.status)) result.different++;
  }
  return result;
}
export function filterRows(rows: FolderRow[], scope: Scope, search: string) {
  const needle = search.trim().replaceAll("\\", "/").toLowerCase();
  return rows.filter(
    (r) =>
      (scope === "all" || (scope === "different" ? isDifference(r.status) : r.status === scope)) &&
      (!needle || r.path.toLowerCase().includes(needle)),
  );
}
export function report(rows: FolderRow[], ignoreCommon: boolean) {
  // Include relative paths only. Do not export the local workspace root or file contents.
  return JSON.stringify({ format: "omnikit.folder-diff.v1", ignoreCommon, counts: counts(rows), rows }, null, 2);
}
export function readableSize(n: number) {
  if (n < 0) return "—";
  if (n < 1024) return n + " B";
  const unit = Math.min(Math.floor(Math.log(n) / Math.log(1024)), 4);
  const size = n / 1024 ** unit;
  return Number(size.toFixed(size < 10 ? 2 : 1)) + " " + ["B", "KiB", "MiB", "GiB", "TiB"][unit];
}
const segment = (name: string) => name !== "" && name !== "." && name !== ".." && !/[\\/\0]/.test(name);
function pathParts(path: string) {
  const parts = path.split("/");
  if (parts.length > 32 || path.length > 4096) throw Error("FOLDER_LIMIT");
  if (!parts.every(segment)) throw Error("FOLDER_INVALID");
  return parts;
}
export function nativeFolder(root: string): Folder {
  const name =
    root
      .replace(/[\\/]+$/, "")
      .split(/[\\/]/)
      .pop() || root;
  return { type: "native", root, name };
}
export function resolveEntry(dir: Folder, path: string): string | File {
  const parts = pathParts(path);
  if (dir.type === "native") {
    const win = /^(?:[A-Za-z]:[\\/]|\\\\)/.test(dir.root);
    if (win && path.includes(":")) throw Error("FOLDER_INVALID");
    const sep = win ? "\\" : "/";
    return dir.root.replace(win ? /[\\/]+$/ : /\/+$/, "") + sep + parts.join(sep);
  }
  const file = dir.files.get(path);
  if (!file) throw Error("FOLDER_INVALID");
  return file;
}
export function uploadedFolder(files: File[]): LocalFolder {
  if (!files.length) throw Error("FOLDER_INVALID");
  if (files.length > entryLimit) throw Error("FOLDER_LIMIT");
  let name = "";
  const entries = new Map<string, File>();
  for (const file of files) {
    const full = file.webkitRelativePath;
    const slash = full.indexOf("/");
    const base = full.slice(0, slash),
      path = full.slice(slash + 1);
    if (slash < 1 || !segment(base) || (name && name !== base) || entries.has(path) || pathParts(path).at(-1) !== file.name)
      throw Error("FOLDER_INVALID");
    name = base;
    entries.set(path, file);
  }
  return { type: "local", name, files: entries };
}
function indexFiles(folder: LocalFolder, ignoreCommon: boolean, count: () => void) {
  const files = new Map<string, File>();
  const dirs = new Set<string>();
  for (const [path, file] of folder.files) {
    const parts = pathParts(path);
    if (ignoreCommon && parts.some((p) => ignored.has(p.toLowerCase()))) continue;
    count();
    if (dirs.has(path)) throw Error("FOLDER_INVALID");
    files.set(path, file);
    let prefix = "";
    for (const p of parts.slice(0, -1)) {
      prefix = prefix ? prefix + "/" + p : p;
      if (files.has(prefix)) throw Error("FOLDER_INVALID");
      if (!dirs.has(prefix)) {
        count();
        dirs.add(prefix);
      }
    }
  }
  return { files, dirs };
}

export async function compareLocal(
  left: LocalFolder,
  right: LocalFolder,
  ignoreCommon: boolean,
  signal: AbortSignal,
  progress?: (n: number, total: number) => void,
): Promise<Comparison> {
  const check = () => {
    if (signal.aborted) throw Error("FOLDER_CANCELLED");
  };
  check();
  let entries = 0,
    bytesRead = 0;
  const count = () => {
    if (++entries > entryLimit) throw Error("FOLDER_LIMIT");
  };
  const a = indexFiles(left, ignoreCommon, count),
    b = indexFiles(right, ignoreCommon, count);
  const paths = [...new Set([...a.files.keys(), ...b.files.keys()])].sort();
  const mismatches = new Set<string>();
  const rows: FolderRow[] = [];
  // Compare bounded slices so a large pair never loads both files into RAM.
  const read = async (file: File, start: number, length: number) => {
    const bytes = new Uint8Array(await file.slice(start, start + length).arrayBuffer());
    check();
    bytesRead += bytes.length;
    if (bytes.length !== length) throw Error("FOLDER_READ");
    return bytes;
  };
  for (const [i, path] of paths.entries()) {
    check();
    if (i % 100 === 0) {
      progress?.(i, paths.length);
      if (i > 0) await new Promise<void>((resolve) => setTimeout(resolve, 0));
      check();
    }
    const l = a.files.get(path),
      r = b.files.get(path);
    const row: FolderRow = { path, status: "skipped", leftSize: l?.size ?? -1, rightSize: r?.size ?? -1 };
    rows.push(row);
    if (a.dirs.has(path) || b.dirs.has(path)) {
      mismatches.add(path);
      row.reason = "type_mismatch";
      continue;
    }
    let parent = path;
    while (parent.includes("/") && !mismatches.has(parent)) parent = parent.slice(0, parent.lastIndexOf("/"));
    if (mismatches.has(parent)) {
      row.reason = "counterpart_unreadable";
      continue;
    }
    if ((l?.size ?? 0) > maxFile || (r?.size ?? 0) > maxFile) {
      row.reason = "too_large";
      continue;
    }
    if (!l || !r) {
      row.status = l ? "removed" : "added";
      continue;
    }
    if (l.size !== r.size) {
      row.status = "changed";
      continue;
    }
    row.status = "same";
    for (let n = 0; n < l.size; n += 65536) {
      const size = Math.min(65536, l.size - n);
      if (bytesRead + 2 * size > readLimit) throw Error("FOLDER_LIMIT");
      try {
        const [x, y] = await Promise.all([read(l, n, size), read(r, n, size)]);
        if (x.some((v, k) => v !== y[k])) {
          row.status = "changed";
          break;
        }
      } catch {
        check();
        row.status = "skipped";
        row.reason = "unreadable";
        break;
      }
    }
  }
  check();
  return { rows, skipped: rows.filter((r) => r.status === "skipped").length, bytesRead };
}
