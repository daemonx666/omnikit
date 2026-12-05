// Pure rename logic for the preview. Go validates again before it touches any file
// (internal/tools/filetools/rename.go); keep the two name checks in step.

export type CaseMode = "lower" | "upper" | "title" | "sentence";
export type Scope = "name" | "ext" | "all";

export type Rule =
  | { type: "replace"; find: string; with: string; regex: boolean; caseSensitive: boolean; all: boolean; scope: Scope }
  | { type: "insert"; text: string; where: "prefix" | "suffix" }
  | { type: "sequence"; start: number; step: number; pad: number; where: "prefix" | "suffix"; sep: string }
  | { type: "case"; mode: CaseMode; scope: Scope }
  | { type: "ext"; mode: "set" | "lower" | "upper" | "remove"; ext: string }
  | { type: "remove"; from: number; count: number; fromEnd: boolean }
  | { type: "date"; format: string; where: "prefix" | "suffix"; sep: string };

export interface RenameInput {
  /** Full path, used to place the new name next to the old one. */
  path: string;
  name: string;
  /** Modification time in Unix ms (for the date rule). */
  mtime: number;
  isDir?: boolean;
}

export function defaultRule(type: Rule["type"]): Rule {
  switch (type) {
    case "replace":
      return { type, find: "", with: "", regex: false, caseSensitive: false, all: true, scope: "name" };
    case "insert":
      return { type, text: "", where: "prefix" };
    case "sequence":
      return { type, start: 1, step: 1, pad: 2, where: "suffix", sep: "_" };
    case "case":
      return { type, mode: "lower", scope: "name" };
    case "ext":
      return { type, mode: "lower", ext: "" };
    case "remove":
      return { type, from: 0, count: 1, fromEnd: false };
    case "date":
      return { type, format: "YYYY-MM-DD", where: "prefix", sep: "_" };
  }
}

/** Split "a.tar.gz" into stem "a.tar" and ext ".gz". A leading dot alone ("." + "bashrc") is not an extension. */
export function splitName(name: string, isDir = false): { stem: string; ext: string } {
  if (isDir) return { stem: name, ext: "" };
  const i = name.lastIndexOf(".");
  if (i <= 0 || i === name.length - 1) return { stem: name, ext: "" };
  return { stem: name.slice(0, i), ext: name.slice(i) };
}

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

export function titleCase(s: string): string {
  return s.toLowerCase().replace(/(^|[^\p{L}\p{N}'])(\p{L})/gu, (_, a: string, b: string) => a + b.toUpperCase());
}

function changeCase(s: string, mode: CaseMode): string {
  switch (mode) {
    case "lower":
      return s.toLowerCase();
    case "upper":
      return s.toUpperCase();
    case "title":
      return titleCase(s);
    case "sentence": {
      const chars = Array.from(s.toLowerCase());
      if (chars.length) chars[0] = chars[0].toUpperCase();
      return chars.join("");
    }
  }
}

const p2 = (n: number) => String(n).padStart(2, "0");

/** Format a timestamp with YYYY YY MM DD HH mm ss tokens (local time). */
export function formatDate(ms: number, format: string): string {
  const d = new Date(ms);
  return format.replace(/YYYY|YY|MM|DD|HH|mm|ss/g, (tok) => {
    switch (tok) {
      case "YYYY":
        return String(d.getFullYear()).padStart(4, "0");
      case "YY":
        return p2(d.getFullYear() % 100);
      case "MM":
        return p2(d.getMonth() + 1);
      case "DD":
        return p2(d.getDate());
      case "HH":
        return p2(d.getHours());
      case "mm":
        return p2(d.getMinutes());
      default:
        return p2(d.getSeconds());
    }
  });
}

/** Compile the regex of a replace rule; returns an error message for an invalid pattern. */
export function compileReplace(r: Extract<Rule, { type: "replace" }>): RegExp | string | null {
  if (!r.find) return null;
  const flags = (r.all ? "g" : "") + (r.caseSensitive ? "" : "i") + "u";
  try {
    return new RegExp(r.regex ? r.find : escapeRe(r.find), flags);
  } catch (e) {
    return String((e as Error).message ?? e);
  }
}

interface Parts {
  stem: string;
  ext: string;
}

function applyRule(p: Parts, r: Rule, index: number, input: RenameInput): Parts {
  switch (r.type) {
    case "replace": {
      const re = compileReplace(r);
      if (!re || typeof re === "string") return p;
      const rep = (s: string) => (r.regex ? s.replace(re, r.with) : s.replace(re, () => r.with));
      if (r.scope === "name") return { ...p, stem: rep(p.stem) };
      if (r.scope === "ext") {
        const e = rep(p.ext.replace(/^\./, ""));
        return { ...p, ext: e ? "." + e : "" };
      }
      return splitName(rep(p.stem + p.ext), input.isDir);
    }
    case "insert":
      return r.where === "prefix" ? { ...p, stem: r.text + p.stem } : { ...p, stem: p.stem + r.text };
    case "sequence": {
      const n = String(Math.trunc(r.start) + index * Math.trunc(r.step)).padStart(Math.max(0, Math.min(12, Math.trunc(r.pad))), "0");
      return r.where === "prefix" ? { ...p, stem: n + r.sep + p.stem } : { ...p, stem: p.stem + r.sep + n };
    }
    case "case":
      if (r.scope === "name") return { ...p, stem: changeCase(p.stem, r.mode) };
      if (r.scope === "ext") return { ...p, ext: changeCase(p.ext, r.mode) };
      return { stem: changeCase(p.stem, r.mode), ext: changeCase(p.ext, r.mode) };
    case "ext": {
      if (input.isDir) return p;
      if (r.mode === "remove") return { ...p, ext: "" };
      if (r.mode === "lower") return { ...p, ext: p.ext.toLowerCase() };
      if (r.mode === "upper") return { ...p, ext: p.ext.toUpperCase() };
      const e = r.ext.trim().replace(/^\.+/, "");
      return { ...p, ext: e ? "." + e : "" };
    }
    case "remove": {
      const chars = Array.from(p.stem);
      const count = Math.max(0, Math.trunc(r.count));
      const from = Math.max(0, Math.trunc(r.from));
      const start = r.fromEnd ? Math.max(0, chars.length - from - count) : Math.min(from, chars.length);
      const end = r.fromEnd ? Math.max(0, chars.length - from) : start + count;
      chars.splice(start, Math.max(0, end - start));
      return { ...p, stem: chars.join("") };
    }
    case "date": {
      const d = formatDate(input.mtime, r.format);
      return r.where === "prefix" ? { ...p, stem: d + r.sep + p.stem } : { ...p, stem: p.stem + r.sep + d };
    }
  }
}

/** Apply the rules in order to one name. `index` is the file's position (for sequence numbers). */
export function renameOne(input: RenameInput, rules: Rule[], index: number): string {
  let p = splitName(input.name, input.isDir);
  for (const r of rules) p = applyRule(p, r, index, input);
  return p.stem + p.ext;
}

export function renameAll(inputs: RenameInput[], rules: Rule[]): string[] {
  return inputs.map((x, i) => renameOne(x, rules, i));
}

/** Problems with the rules themselves (shown above the rule, e.g. a broken regex). */
export function ruleError(r: Rule): string | null {
  if (r.type === "replace") {
    const re = compileReplace(r);
    if (typeof re === "string") return re;
  }
  return null;
}

// ---- name checks (same as Go's ValidateFileName) ----

export type NameProblem = "empty" | "illegal" | "control" | "trailing" | "reserved" | "long";

const RESERVED = new Set(["CON", "PRN", "AUX", "NUL", ...Array.from({ length: 9 }, (_, i) => `COM${i + 1}`), ...Array.from({ length: 9 }, (_, i) => `LPT${i + 1}`)]);

export function validateName(name: string): NameProblem | null {
  if (name === "" || name === "." || name === "..") return "empty";
  if (new TextEncoder().encode(name).length > 255) return "long";
  if (/[<>:"/\\|?*]/.test(name)) return "illegal";
  if (name.endsWith(".") || name.endsWith(" ")) return "trailing";
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f]/.test(name)) return "control";
  const stem = name.split(".")[0].replace(/ +$/, "");
  if (RESERVED.has(stem.toUpperCase())) return "reserved";
  return null;
}

export type RowProblem = NameProblem | "duplicate" | "exists";

export interface Row {
  path: string;
  oldName: string;
  newName: string;
  changed: boolean;
  problem: RowProblem | null;
}

const dirOf = (path: string) => path.replace(/[\\/][^\\/]*$/, "");
const keyOf = (path: string) => path.toLowerCase();

/**
 * Check a batch. `siblings` maps a folder path to the names that exist in it
 * (lower-case compare); a name that belongs to a file being renamed away does not conflict.
 */
export function analyze(inputs: RenameInput[], newNames: string[], siblings: Record<string, string[]> = {}): Row[] {
  const rows: Row[] = inputs.map((x, i) => ({
    path: x.path,
    oldName: x.name,
    newName: newNames[i],
    changed: newNames[i] !== x.name,
    problem: null,
  }));
  const moving = new Set(rows.filter((r) => r.changed).map((r) => keyOf(r.path)));
  const targets = new Map<string, number>();
  for (const r of rows) {
    if (!r.changed) continue;
    const k = keyOf(joinSibling(r.path, r.newName));
    targets.set(k, (targets.get(k) ?? 0) + 1);
  }
  for (const r of rows) {
    if (!r.changed) continue;
    const bad = validateName(r.newName);
    if (bad) {
      r.problem = bad;
      continue;
    }
    const target = keyOf(joinSibling(r.path, r.newName));
    if ((targets.get(target) ?? 0) > 1) {
      r.problem = "duplicate";
      continue;
    }
    const dir = dirOf(r.path);
    const exists = (siblings[dir] ?? []).some((n) => keyOf(joinSibling(r.path, n)) === target);
    if (exists && !moving.has(target)) r.problem = "exists";
  }
  return rows;
}

/** The path of `newName` in the same folder as `path` (keeps the separator style). */
export function joinSibling(path: string, newName: string): string {
  const i = Math.max(path.lastIndexOf("/"), path.lastIndexOf("\\"));
  return i < 0 ? newName : path.slice(0, i + 1) + newName;
}

export function naturalCompare(a: string, b: string): number {
  return a.localeCompare(b, undefined, { numeric: true, sensitivity: "base" });
}
