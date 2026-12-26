import Papa from "papaparse";
export const MAX_BYTES = 2_000_000;
export type Side = "left" | "right";
export type EnvStatus = "added" | "removed" | "changed" | "same" | "duplicate" | "invalid";
export type StatusFilter = "all" | "changes" | "issues" | EnvStatus;
export type IssueCode =
  | "syntax"
  | "invalidKey"
  | "unclosedQuote"
  | "trailingText"
  | "unsupportedEscape"
  | "unsupportedFormat"
  | "duplicateKey"
  | "literalReference";
export interface EnvIssue {
  line: number;
  key?: string;
  code: IssueCode;
  severity: "error" | "warning";
}
export interface EnvEntry {
  key: string;
  value: string;
  line: number;
}
export interface EnvDocument {
  entries: Map<string, EnvEntry[]>;
  issues: EnvIssue[];
  lines: number;
  assignments: number;
  incomplete: boolean;
  warningsOmitted: number;
}
export class EnvError extends Error {
  constructor(
    public code: "tooLarge" | "tooManyLines" | "tooManyVariables" | "lineTooLong" | "tooManyIssues" | "invalidEncoding",
  ) {
    super(code);
  }
}
const keyPattern = /^[A-Za-z_][A-Za-z0-9_]*$/;
function decodeValue(source: string): { value?: string; code?: IssueCode } {
  const text = source.trim();
  if (!text || text.startsWith("#")) return { value: "" };
  const quote = text[0];
  if (quote === "`") return { code: "unsupportedFormat" };
  if (quote !== "'" && quote !== '"') {
    const value = text.split("#", 1)[0].trim();
    if (value.endsWith("\\")) return { code: "unsupportedFormat" };
    return { value };
  }
  let value = "";
  for (let i = 1; i < text.length; i++) {
    const char = text[i];
    if (char === quote) {
      const tail = text.slice(i + 1).trim();
      return tail && !tail.startsWith("#") ? { code: "trailingText" } : { value };
    }
    if (char !== "\\") {
      value += char;
      continue;
    }
    const next = text[++i];
    if (next === undefined) return { code: "unclosedQuote" };
    if (quote === "'") {
      value += next === "'" || next === "\\" ? next : "\\" + next;
      continue;
    }
    const escapes: Record<string, string> = { n: "\n", r: "\r", t: "\t", '"': '"', "\\": "\\", $: "$" };
    if (!Object.prototype.hasOwnProperty.call(escapes, next)) return { code: "unsupportedEscape" };
    value += escapes[next];
  }
  return { code: "unclosedQuote" };
}
/** A deliberately small dotenv dialect. No interpolation, shell evaluation or multiline values. */
export function parseEnv(source: string): EnvDocument {
  if (source.length > MAX_BYTES || new TextEncoder().encode(source).length > MAX_BYTES) throw new EnvError("tooLarge");
  if (source.includes("\0")) throw new EnvError("invalidEncoding");
  const lines = source.replace(/^\uFEFF/, "").split(/\r\n|\r|\n/);
  if (lines.length > 50_000) throw new EnvError("tooManyLines");
  const result: EnvDocument = {
    entries: new Map(),
    issues: [],
    lines: source ? lines.length : 0,
    assignments: 0,
    incomplete: false,
    warningsOmitted: 0,
  };
  let errors = 0,
    warnings = 0,
    blockedQuote = "",
    continuation = false;
  const addIssue = (issue: EnvIssue) => {
    if (issue.severity === "warning") {
      if (++warnings > 100) {
        result.warningsOmitted++;
        return;
      }
    } else if (++errors > 500) throw new EnvError("tooManyIssues");
    result.issues.push(issue);
  };
  lines.forEach((raw, i) => {
    if (raw.length > 65_536) throw new EnvError("lineTooLong");
    if (blockedQuote) {
      for (let j = 0; j < raw.length; j++) {
        if (raw[j] === "\\") {
          j++;
          continue;
        }
        if (raw[j] === blockedQuote) {
          blockedQuote = "";
          break;
        }
      }
      return;
    }
    if (continuation) {
      continuation = raw.trimEnd().endsWith("\\");
      return;
    }
    let line = raw.trim();
    if (!line || line.startsWith("#")) return;
    if (/^export[\t ]+/.test(line)) line = line.replace(/^export[\t ]+/, "");
    const equal = line.indexOf("=");
    if (equal < 0) {
      addIssue({ line: i + 1, code: "syntax", severity: "error" });
      return;
    }
    const key = line.slice(0, equal).trim();
    if (key.length > 256 || !keyPattern.test(key)) {
      addIssue({ line: i + 1, code: "invalidKey", severity: "error" });
      return;
    }
    const decoded = decodeValue(line.slice(equal + 1));
    if (decoded.code) {
      const value = line.slice(equal + 1).trim();
      if (["'", '\"', "`"].includes(value[0])) {
        let closed = false;
        for (let j = 1; j < value.length; j++) {
          if (value[j] === "\\") {
            j++;
            continue;
          }
          if (value[j] === value[0]) {
            closed = true;
            break;
          }
        }
        if (!closed) {
          blockedQuote = value[0];
          result.incomplete = true;
        }
      } else if (decoded.code === "unsupportedFormat" && value.endsWith("\\")) {
        continuation = true;
        result.incomplete = true;
      }
      addIssue({ line: i + 1, key, code: decoded.code, severity: "error" });
      return;
    }
    if (++result.assignments > 20_000) throw new EnvError("tooManyVariables");
    const entry: EnvEntry = { key, value: decoded.value!, line: i + 1 };
    const previous = result.entries.get(key);
    if (previous) {
      previous.push(entry);
      addIssue({ line: i + 1, key, code: "duplicateKey", severity: "error" });
    } else result.entries.set(key, [entry]);
    if (/\$\{|\$\(|`/.test(entry.value)) addIssue({ line: i + 1, key, code: "literalReference", severity: "warning" });
  });
  return result;
}
export interface EnvRow {
  id: string;
  name: string;
  status: EnvStatus;
  left: EnvEntry[];
  right: EnvEntry[];
  leftLines: number[];
  rightLines: number[];
}
export interface EnvComparison {
  rows: EnvRow[];
  counts: Record<EnvStatus, number>;
}
export function compareEnv(left: EnvDocument, right: EnvDocument): EnvComparison {
  const result: EnvComparison = {
    rows: [],
    counts: { added: 0, removed: 0, changed: 0, same: 0, duplicate: 0, invalid: 0 },
  };
  const invalidLeft = new Map<string, number[]>(),
    invalidRight = new Map<string, number[]>();
  const add = (row: EnvRow) => {
    result.rows.push(row);
    result.counts[row.status]++;
  };
  for (const [side, document, invalid] of [
    ["left", left, invalidLeft],
    ["right", right, invalidRight],
  ] as const) {
    for (const issue of document.issues) {
      if (issue.severity !== "error" || issue.code === "duplicateKey") continue;
      if (issue.key) {
        const rows = invalid.get(issue.key);
        if (rows) rows.push(issue.line);
        else invalid.set(issue.key, [issue.line]);
      } else
        add({
          id: `syntax:${side}:${issue.line}`,
          name: "",
          status: "invalid",
          left: [],
          right: [],
          leftLines: side === "left" ? [issue.line] : [],
          rightLines: side === "right" ? [issue.line] : [],
        });
    }
  }
  const names = new Set([...left.entries.keys(), ...right.entries.keys(), ...invalidLeft.keys(), ...invalidRight.keys()]);
  for (const name of names) {
    const a = left.entries.get(name) ?? [],
      b = right.entries.get(name) ?? [];
    const status: EnvStatus =
      a.length > 1 || b.length > 1
        ? "duplicate"
        : invalidLeft.has(name) || invalidRight.has(name)
          ? "invalid"
          : !a.length
            ? left.incomplete
              ? "invalid"
              : "added"
            : !b.length
              ? right.incomplete
                ? "invalid"
                : "removed"
              : a[0].value === b[0].value
                ? "same"
                : "changed";
    add({
      id: "key:" + name,
      name,
      status,
      left: a,
      right: b,
      leftLines: [...a.map((entry) => entry.line), ...(invalidLeft.get(name) ?? [])].sort((x, y) => x - y),
      rightLines: [...b.map((entry) => entry.line), ...(invalidRight.get(name) ?? [])].sort((x, y) => x - y),
    });
  }
  return result;
}
export function filterEnvRows(rows: EnvRow[], status: StatusFilter = "changes", query = ""): EnvRow[] {
  const key = query.trim().toLowerCase();
  return rows.filter(
    (row) =>
      (status === "all" ||
        (status === "changes" && row.status !== "same") ||
        (status === "issues" && ["duplicate", "invalid"].includes(row.status)) ||
        row.status === status) &&
      (!key || row.name.toLowerCase().includes(key)),
  );
}
/** Only explicitly allowlisted metadata enters reports. Values, source text and file names never do. */
export function exportEnvReport(rows: EnvRow[]): string {
  const records = [
    ["variable", "status", "baseline_lines", "incoming_lines"],
    ...rows
      .filter((row) => row.status !== "same")
      .map((row) => [row.name, row.status, row.leftLines.join(";"), row.rightLines.join(";")]),
  ];
  return "\uFEFF" + Papa.unparse(records, { quotes: true, escapeFormulae: true, newline: "\r\n" });
}
