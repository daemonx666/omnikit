import { describe, expect, it } from "vitest";
import Papa from "papaparse";
import { compareEnv, exportEnvReport, filterEnvRows, parseEnv } from "./logic";
describe("safe dotenv subset", () => {
  it("handles BOM, CRLF, export, empty strings, comments, quotes and equal signs", () => {
    const doc = parseEnv(
      "\uFEFF# demo\r\nexport API_URL = \"https://host/path?a=b#c\" # note\r\nEMPTY=\r\nRAW=0012 # comment\r\nSINGLE='a=b#c'",
    );
    expect([...doc.entries].map(([key, entries]) => [key, entries[0].value])).toEqual([
      ["API_URL", "https://host/path?a=b#c"],
      ["EMPTY", ""],
      ["RAW", "0012"],
      ["SINGLE", "a=b#c"],
    ]);
    expect(doc.entries.get("API_URL")![0].line).toBe(2);
  });
  it("decodes documented basic escapes without interpreting shell syntax", () => {
    const doc = parseEnv(String.raw`DOUBLE="line\nnext\t\"quoted\"\\end"
SINGLE='it\'s \\ literal\n'
REF=${"${TOKEN}"}
CMD=$(echo should_not_execute)`);
    expect(doc.entries.get("DOUBLE")![0].value).toBe('line\nnext\t"quoted"\\end');
    expect(doc.entries.get("SINGLE")![0].value).toBe("it's \\ literal\\n");
    expect(doc.entries.get("REF")![0].value).toBe("${TOKEN}");
    expect(doc.entries.get("CMD")![0].value).toBe("$(echo should_not_execute)");
    expect(doc.issues.filter((issue) => issue.code === "literalReference")).toHaveLength(2);
  });
  it("reports unsafe or unsupported syntax using codes and line numbers only", () => {
    const secret = "VERY_PRIVATE_EXAMPLE";
    const doc = parseEnv(
      `INVALID LINE ${secret}\nBAD-NAME=${secret}\nTRAIL="ok"${secret}\nESC="\\q${secret}"\nMULTI=\`${secret}\`\nBROKEN="${secret}`,
    );
    expect(doc.issues.map((issue) => issue.code)).toEqual([
      "syntax",
      "invalidKey",
      "trailingText",
      "unsupportedEscape",
      "unsupportedFormat",
      "unclosedQuote",
    ]);
    expect(JSON.stringify(doc.issues)).not.toContain(secret);
    expect(doc.issues.map((issue) => issue.line)).toEqual([1, 2, 3, 4, 5, 6]);
  });
  it("treats duplicates as ambiguous instead of silently overwriting a secret", () => {
    const a = parseEnv("TOKEN=first\nTOKEN=second"),
      b = parseEnv("TOKEN=second");
    expect(a.entries.get("TOKEN")).toHaveLength(2);
    expect(compareEnv(a, b).rows[0]).toMatchObject({
      name: "TOKEN",
      status: "duplicate",
      leftLines: [1, 2],
      rightLines: [1],
    });
  });
  it("ignores line order, distinguishes absence from emptiness and preserves case/zeroes", () => {
    const a = parseEnv("A=001\nEMPTY=\nSAME='x'\nOLD=x"),
      b = parseEnv('SAME="x"\nA=1\nNEW=\nEMPTY=');
    const compared = compareEnv(a, b);
    expect(compared.counts).toEqual({ added: 1, removed: 1, changed: 1, same: 2, duplicate: 0, invalid: 0 });
    expect(filterEnvRows(compared.rows, "changed", " a ").map((row) => row.name)).toEqual(["A"]);
    expect(filterEnvRows(compared.rows, "all", "001")).toEqual([]);
  });
  it("keeps invalid named definitions and anonymous syntax errors visible", () => {
    const result = compareEnv(parseEnv('not an assignment\nTOKEN="unclosed'), parseEnv("TOKEN=x"));
    expect(result.counts.invalid).toBe(2);
    expect(filterEnvRows(result.rows, "issues")).toHaveLength(2);
  });
  it("reports only allowlisted metadata, never values, paths, or unchanged variables", () => {
    const a = parseEnv("TOKEN=private-old\nSAME=unchanged-secret\nPATH=/Users/private/location"),
      b = parseEnv("TOKEN=private-new\nSAME=unchanged-secret\nNEW=hidden-new");
    const report = exportEnvReport(compareEnv(a, b).rows);
    for (const secret of ["private-old", "private-new", "unchanged-secret", "/Users/private/location", "hidden-new", "SAME"])
      expect(report).not.toContain(secret);
    const parsed = Papa.parse<string[]>(report.slice(1)).data;
    expect(parsed[0]).toEqual(["variable", "status", "baseline_lines", "incoming_lines"]);
    expect(parsed).toHaveLength(4);
  });
  it("bounds bytes, physical lines, definitions, individual lines and diagnostics", () => {
    expect(() => parseEnv("X=" + "a".repeat(2_000_000))).toThrow("tooLarge");
    expect(() => parseEnv("\n".repeat(50_000))).toThrow("tooManyLines");
    expect(() => parseEnv("X=" + "a".repeat(65_537))).toThrow("lineTooLong");
    expect(() => parseEnv(Array.from({ length: 20_001 }, (_, i) => `KEY_${i}=x`).join("\n"))).toThrow("tooManyVariables");
    expect(() => parseEnv("bad\n".repeat(501))).toThrow("tooManyIssues");
    expect(() => parseEnv("TOKEN=\0")).toThrow("invalidEncoding");
  });
});

describe("dotenv privacy boundaries", () => {
  it("never exposes quoted multiline value fragments as variable names", () => {
    const left = parseEnv('TOKEN="private-first-line\nSECRET_FRAGMENT=value\n"\nSAFE=yes');
    expect(left.entries.has("SECRET_FRAGMENT")).toBe(false);
    expect(left.entries.get("SAFE")![0].value).toBe("yes");
    expect(left.incomplete).toBe(true);
    const report = exportEnvReport(compareEnv(left, parseEnv("SAFE=yes\nOTHER=x")).rows);
    expect(report).not.toContain("SECRET_FRAGMENT");
    expect(report).not.toContain("private-first-line");
    expect(compareEnv(left, parseEnv("OTHER=x")).rows.find((row) => row.name === "OTHER")!.status).toBe("invalid");
  });
  it("skips unsupported continuation fragments and never echoes bare token lines", () => {
    const doc = parseEnv("TOKEN=first\\\nSECRET_FRAGMENT=value\nSAFE=yes\nMISSING");
    expect(doc.entries.has("SECRET_FRAGMENT")).toBe(false);
    expect(doc.issues.find((issue) => issue.code === "syntax")!.key).toBeUndefined();
  });
  it("bounds repetitive reference warnings without rejecting otherwise valid large inputs", () => {
    const doc = parseEnv(Array.from({ length: 600 }, (_, i) => `KEY_${i}=\${TOKEN}`).join("\n"));
    expect(doc.entries.size).toBe(600);
    expect(doc.issues).toHaveLength(100);
    expect(doc.warningsOmitted).toBe(500);
  });
});
