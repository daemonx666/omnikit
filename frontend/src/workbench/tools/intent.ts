import { detect } from "../../lib/detect";
export const maxPaste = 2 * 1024 * 1024;
export type Intent = { kind: string; tools: string[] };
const text: Intent = { kind: "text", tools: ["text.diff", "text.batch", "text.counter", "text.find-replace", "dev.escape"] };
const matches: Record<string, string[]> = {
  json: ["dev.json-format", "data.json-query", "dev.json-convert", "text.diff"],
  color: ["design.color-convert", "design.contrast"],
  timestamp: ["dev.timestamp"],
  base64: ["dev.base64"],
  url: ["dev.url", "utilities.qr"],
  jwt: ["dev.jwt"],
};
export function intentFor(input: string): Intent {
  const sample = input.trim();
  if (!sample) return text;
  const hit = detect(input);
  if (hit) return { kind: hit.kind, tools: matches[hit.kind] ?? [hit.toolId] };
  // Explicit paste has a larger, byte-bounded budget than passive clipboard
  // detection. Validate the complete JSON; never infer it from a truncated prefix.
  if (
    sample.length <= maxPaste &&
    (sample.startsWith("{") || sample.startsWith("[")) &&
    (sample.endsWith("}") || sample.endsWith("]")) &&
    new TextEncoder().encode(sample).length <= maxPaste
  ) {
    try {
      JSON.parse(sample);
      return { kind: "json", tools: matches.json };
    } catch {
      /* Continue with ordinary text suggestions. */
    }
  }
  const assignments = sample
    .slice(0, 16384)
    .split(/\r?\n/, 32)
    .map((s) => s.trim())
    .filter((s) => s && !s.startsWith("#"));
  if (
    assignments.length &&
    assignments.every((l) => /^(?:export[ \t]+)?[a-zA-Z_]\w*[ \t]*=/.test(l)) &&
    (assignments.length >= 2 || /^(?:export\s+|[A-Z_][A-Z0-9_]*[ \t]*=)/.test(assignments[0]))
  )
    return { kind: "env", tools: ["dev.env"] };
  if (/^(?:\d{1,3}\.){3}\d{1,3}\/(?:\d{1,2}|(?:\d{1,3}\.){3}\d{1,3})$/.test(sample))
    return { kind: "cidr", tools: ["dev.cidr"] };
  if (sample.length <= 1024 && !/[\r\n]/.test(sample)) {
    const fields = sample.split(/\s+/);
    if (
      /^@(daily|midnight|hourly|weekly|monthly|annually|yearly)$/i.test(sample) ||
      (fields.length === 5 &&
        fields.slice(0, 3).every((f) => /^[*\d][*\d,/-]*$/.test(f)) &&
        fields.slice(3).every((f) => /^[\w*,/-]+$/.test(f)))
    )
      return { kind: "cron", tools: ["dev.cron"] };
  }
  if (/^(?:select|insert into|alter table|update|with\s+\w+\s+as|create table)\s/i.test(sample))
    return { kind: "sql", tools: ["dev.sql-format", "text.diff", "text.find-replace"] };
  if (sample.startsWith("<") && sample.endsWith(">"))
    return { kind: "xml", tools: ["dev.xml-format", "dev.escape", "text.diff"] };
  const lines = sample.slice(0, 32768).split(/\r?\n/, 6);
  if (lines.length > 1) {
    if (
      lines.some(
        (line) => /\b(?:ERROR|FATAL|INFO|WARN(?:ING)?|DEBUG|TRACE)\b/.test(line) || /"(?:level|severity)"\s*:/i.test(line),
      )
    )
      return { kind: "logs", tools: ["dev.log-viewer", "text.diff"] };
    for (const separator of ["\t", ",", ";"]) {
      const width = lines[0].split(separator).length;
      if (width > 1 && lines[1].split(separator).length === width)
        return { kind: "table", tools: ["data.clean", "data.table-diff", "text.batch", "text.diff"] };
    }
    return { kind: "lines", tools: ["text.batch", "text.diff", "text.list-compare", "text.find-replace", "text.counter"] };
  }
  return text;
}

// A pair can use a specialised comparison without saving a copy to disk.
export function pairedTool(left: string, right: string) {
  const a = intentFor(left).kind,
    b = intentFor(right).kind;
  if (a === "env" || b === "env") return "dev.env";
  if (a === "table" && b === "table") return "data.table-diff";
  return "text.diff";
}
