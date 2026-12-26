import { describe, expect, it } from "vitest";
import {
  BatchError,
  decodeFile,
  DEFAULT_OPTIONS,
  delimiterText,
  MAX_INPUT_BYTES,
  MAX_ITEMS,
  presetOptions,
  processBatch,
  utf8Length,
  type BatchOptions,
} from "./logic";
const options = (overrides: Partial<BatchOptions> = {}): BatchOptions => ({ ...DEFAULT_OPTIONS, ...overrides });
describe("composable batch text processing", () => {
  it("cleans, counts and deduplicates while keeping the first spelling and leading zeros", () => {
    const result = processBatch(
      " 001 \r\n001\r\n\r\nAPI-02\r\napi-02\r\n9007199254740993\r\n",
      options({ ignoreCase: true }),
    );
    expect(result.output).toBe("001\nAPI-02\n9007199254740993");
    expect(result).toMatchObject({ inputCount: 6, outputCount: 3, blankRemoved: 1, duplicatesRemoved: 2, trimmed: 1 });
  });
  it("preserves whitespace, empty items and duplicates when options are disabled", () => {
    const result = processBatch(" a \n\na\na\n", options({ trim: false, removeBlank: false, deduplicate: false }));
    expect(result.output).toBe(" a \n\na\na");
    expect(result.inputCount).toBe(4);
    expect(result.outputCount).toBe(4);
    expect(processBatch("", options({ format: "json" })).output).toBe("[]");
  });
  it("flattens quoted comma, semicolon, tab and custom rows without numeric coercion", () => {
    expect(processBatch('001,"a,b"\n"O""Brien",1e3\n', options({ split: "comma" })).output).toBe('001\na,b\nO"Brien\n1e3');
    expect(processBatch("a;b\r\nc;d", options({ split: "semicolon" })).output).toBe("a\nb\nc\nd");
    expect(processBatch("a\tb\nc\td", options({ split: "tab" })).output).toBe("a\nb\nc\nd");
    expect(processBatch('a||"b||c"||d', options({ split: "custom", inputDelimiter: "||" })).output).toBe("a\nb||c\nd");
    expect(processBatch(" a  b\t c\n", options({ split: "whitespace" })).output).toBe("a\nb\nc");
  });
  it("sorts naturally and stably without rewriting case or numeric text", () => {
    expect(processBatch("item10\nitem2\nitem001\nitem1", options({ sort: "asc" })).output).toBe(
      "item001\nitem1\nitem2\nitem10",
    );
    expect(processBatch("A2\na2\nA10", options({ sort: "desc", ignoreCase: true, deduplicate: false })).output).toBe(
      "A10\nA2\na2",
    );
  });
  it("composes numbering, affixes and escaped joining after cleaning and sorting", () => {
    expect(
      processBatch(
        "b\na\na",
        options({
          sort: "asc",
          prefix: "[",
          suffix: "]",
          numbered: true,
          numberStart: 7,
          numberWidth: 3,
          numberSeparator: ": ",
          format: "join",
          outputDelimiter: "\\t",
        }),
      ).output,
    ).toBe("007: [a]\t008: [b]");
    expect(delimiterText("\\\\n")).toBe("\\n");
  });
  it("emits JSON strings and standard SQL quoted text with exact IDs and apostrophes", () => {
    const input = "001\n9007199254740993\nO'Brien\n<admin>\n1e3";
    expect(JSON.parse(processBatch(input, options({ format: "json" })).output)).toEqual([
      "001",
      "9007199254740993",
      "O'Brien",
      "<admin>",
      "1e3",
    ]);
    expect(processBatch(input, options({ format: "sql" })).output).toBe(
      "IN ('001', '9007199254740993', 'O''Brien', '<admin>', '1e3')",
    );
    expect(processBatch("'); SELECT 1; --", options({ format: "sql" })).output).toBe("IN ('''); SELECT 1; --')");
    expect(() => processBatch("\n ", options({ format: "sql" }))).toThrow("emptySql");
  });
  it("ignores invalid hidden numbering and unused delimiter settings", () => {
    expect(
      processBatch(
        "a",
        options({ numbered: false, numberStart: NaN, inputDelimiter: "x".repeat(2000), outputDelimiter: "x".repeat(2000) }),
      ).output,
    ).toBe("a");
  });
  it("uses fresh presets and does not mutate input options", () => {
    const first = presetOptions("number");
    first.prefix = "x";
    expect(presetOptions("number").prefix).toBe("");
    expect(presetOptions("columns").split).toBe("comma");
    const config = options({ format: "json" });
    const before = JSON.stringify(config);
    processBatch("a\na", config);
    expect(JSON.stringify(config)).toBe(before);
    expect(DEFAULT_OPTIONS.prefix).toBe("");
  });
});
describe("bounded offline input and output", () => {
  it("decodes valid UTF-8, removes BOM and rejects binary content", () => {
    expect(decodeFile(new Uint8Array([0xef, 0xbb, 0xbf, 0xe4, 0xb8, 0xad]))).toBe("中");
    expect(() => decodeFile(new Uint8Array([0xff, 0xfe]))).toThrow("invalidUtf8");
    expect(() => decodeFile(new Uint8Array([97, 0, 98]))).toThrow("binary");
    expect(utf8Length("a中😀\ud800")).toBe(new TextEncoder().encode("a中😀\ud800").length);
  });
  it("throws structured errors for bytes, items, invalid CSV and invalid options", () => {
    expect(() => processBatch("x".repeat(MAX_INPUT_BYTES + 1))).toThrow("inputLimit");
    expect(() => processBatch("中".repeat(700_000))).toThrow("inputLimit");
    expect(() => processBatch("x\n".repeat(MAX_ITEMS + 1))).toThrow("itemLimit");
    expect(() => processBatch('"unclosed', options({ split: "comma" }))).toThrow("invalidDelimited");
    expect(() => processBatch("a,b", options({ split: "custom", inputDelimiter: "" }))).toThrow("invalidDelimiter");
    expect(() => processBatch("a", options({ numbered: true, numberStart: NaN }))).toThrow("invalidOptions");
    expect(() => processBatch("a", options({ prefix: "x".repeat(1025) }))).toThrow(BatchError);
  });
  it("checks decorated and JSON-escaped output before returning a partial result", () => {
    expect(() =>
      processBatch(Array.from({ length: 5000 }, (_, i) => String(i)).join("\n"), options({ prefix: "x".repeat(1024) })),
    ).toThrow("outputLimit");
    expect(() =>
      processBatch("\u0001".repeat(800_000), options({ trim: false, removeBlank: false, format: "json" })),
    ).toThrow("outputLimit");
  });
});
