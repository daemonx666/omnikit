import { describe, expect, it } from "vitest";
import { analyze, defaultRule, formatDate, joinSibling, renameAll, renameOne, splitName, titleCase, validateName, type Rule, type RenameInput } from "./rename";

const f = (name: string, extra: Partial<RenameInput> = {}): RenameInput => ({ path: "/d/" + name, name, mtime: new Date(2024, 2, 5, 9, 7, 3).getTime(), ...extra });
const rule = <T extends Rule["type"]>(type: T, patch: Partial<Extract<Rule, { type: T }>>): Rule => ({ ...defaultRule(type), ...patch }) as Rule;

describe("splitName", () => {
  it("splits on the last dot", () => {
    expect(splitName("a.tar.gz")).toEqual({ stem: "a.tar", ext: ".gz" });
    expect(splitName("README")).toEqual({ stem: "README", ext: "" });
    expect(splitName(".bashrc")).toEqual({ stem: ".bashrc", ext: "" });
    expect(splitName("trailing.")).toEqual({ stem: "trailing.", ext: "" });
    expect(splitName("v1.2", true)).toEqual({ stem: "v1.2", ext: "" });
  });
});

describe("replace", () => {
  it("replaces plain text, case-insensitive by default, without regex or $ expansion", () => {
    expect(renameOne(f("IMG (1).JPG"), [rule("replace", { find: "(1)", with: "$&x" })], 0)).toBe("IMG $&x.JPG");
    expect(renameOne(f("Photo photo.jpg"), [rule("replace", { find: "PHOTO", with: "p" })], 0)).toBe("p p.jpg");
    expect(renameOne(f("Photo photo.jpg"), [rule("replace", { find: "photo", with: "p", caseSensitive: true })], 0)).toBe("Photo p.jpg");
    expect(renameOne(f("a a a.txt"), [rule("replace", { find: "a", with: "b", all: false })], 0)).toBe("b a a.txt");
  });
  it("supports regex with groups", () => {
    expect(renameOne(f("IMG_2024_001.jpg"), [rule("replace", { find: "IMG_(\\d+)_(\\d+)", with: "$2-$1", regex: true })], 0)).toBe("001-2024.jpg");
  });
  it("scopes: extension and whole name", () => {
    expect(renameOne(f("a.jpeg"), [rule("replace", { find: "jpeg", with: "jpg", scope: "ext" })], 0)).toBe("a.jpg");
    expect(renameOne(f("a.txt"), [rule("replace", { find: "a.t", with: "b.", scope: "all" })], 0)).toBe("b.xt");
    expect(renameOne(f("a.txt"), [rule("replace", { find: "txt", with: "", scope: "ext" })], 0)).toBe("a");
  });
  it("ignores an empty or broken pattern", () => {
    expect(renameOne(f("a.txt"), [rule("replace", { find: "", with: "x" })], 0)).toBe("a.txt");
    expect(renameOne(f("a.txt"), [rule("replace", { find: "(", with: "x", regex: true })], 0)).toBe("a.txt");
  });
  it("handles Unicode", () => {
    expect(renameOne(f("照片 😀 1.jpg"), [rule("replace", { find: "😀", with: "smile" })], 0)).toBe("照片 smile 1.jpg");
  });
});

describe("insert / sequence / date", () => {
  it("adds prefix and suffix before the extension", () => {
    expect(renameOne(f("a.txt"), [rule("insert", { text: "pre_" }), rule("insert", { text: "_post", where: "suffix" })], 0)).toBe("pre_a_post.txt");
  });
  it("numbers files with start, step and padding", () => {
    const out = renameAll([f("a.txt"), f("b.txt"), f("c.txt")], [rule("sequence", { start: 10, step: 5, pad: 4, where: "prefix", sep: "-" })]);
    expect(out).toEqual(["0010-a.txt", "0015-b.txt", "0020-c.txt"]);
    expect(renameAll([f("a.txt"), f("b")], [rule("sequence", { start: 1, step: 1, pad: 2, where: "suffix", sep: "_" })])).toEqual(["a_01.txt", "b_02"]);
  });
  it("supports negative steps and clamps padding", () => {
    expect(renameAll([f("a"), f("b")], [rule("sequence", { start: 5, step: -1, pad: 0, where: "suffix", sep: "" })])).toEqual(["a5", "b4"]);
  });
  it("formats the modification date", () => {
    const ms = new Date(2024, 2, 5, 9, 7, 3).getTime();
    expect(formatDate(ms, "YYYY-MM-DD HH.mm.ss")).toBe("2024-03-05 09.07.03");
    expect(formatDate(ms, "YYMMDD")).toBe("240305");
    expect(renameOne(f("a.txt"), [rule("date", { format: "YYYYMMDD", where: "suffix", sep: "_" })], 0)).toBe("a_20240305.txt");
  });
});

describe("case / extension / remove", () => {
  it("changes case by scope", () => {
    expect(renameOne(f("My File.TXT"), [rule("case", { mode: "lower" })], 0)).toBe("my file.TXT");
    expect(renameOne(f("My File.TXT"), [rule("case", { mode: "lower", scope: "all" })], 0)).toBe("my file.txt");
    expect(renameOne(f("my file.txt"), [rule("case", { mode: "upper", scope: "ext" })], 0)).toBe("my file.TXT");
    expect(renameOne(f("hello wORLD-foo_bar.txt"), [rule("case", { mode: "title" })], 0)).toBe("Hello World-Foo_Bar.txt");
    expect(renameOne(f("hELLO wORLD.txt"), [rule("case", { mode: "sentence" })], 0)).toBe("Hello world.txt");
    expect(titleCase("don't stop")).toBe("Don't Stop");
  });
  it("changes the extension", () => {
    expect(renameOne(f("a.JPG"), [rule("ext", { mode: "lower" })], 0)).toBe("a.jpg");
    expect(renameOne(f("a.jpg"), [rule("ext", { mode: "set", ext: ".png" })], 0)).toBe("a.png");
    expect(renameOne(f("a"), [rule("ext", { mode: "set", ext: "txt" })], 0)).toBe("a.txt");
    expect(renameOne(f("a.jpg"), [rule("ext", { mode: "remove" })], 0)).toBe("a");
    expect(renameOne(f("v1.2", { isDir: true }), [rule("ext", { mode: "set", ext: "x" })], 0)).toBe("v1.2");
  });
  it("removes a character range from the start or the end", () => {
    expect(renameOne(f("abcdef.txt"), [rule("remove", { from: 1, count: 2 })], 0)).toBe("adef.txt");
    expect(renameOne(f("abcdef.txt"), [rule("remove", { from: 0, count: 3, fromEnd: true })], 0)).toBe("abc.txt");
    expect(renameOne(f("abcdef.txt"), [rule("remove", { from: 1, count: 2, fromEnd: true })], 0)).toBe("abcf.txt");
    expect(renameOne(f("abc.txt"), [rule("remove", { from: 10, count: 5 })], 0)).toBe("abc.txt");
    expect(renameOne(f("😀😀a.txt"), [rule("remove", { from: 0, count: 2 })], 0)).toBe("a.txt");
  });
  it("applies rules in order", () => {
    const rules = [rule("replace", { find: " ", with: "_", scope: "name" }), rule("case", { mode: "lower" }), rule("insert", { text: "x_" })];
    expect(renameOne(f("My Big File.PNG"), rules, 0)).toBe("x_my_big_file.PNG");
    expect(renameOne(f("a.txt"), [], 0)).toBe("a.txt");
  });
});

describe("validateName", () => {
  it("flags names Windows cannot store", () => {
    expect(validateName("")).toBe("empty");
    expect(validateName("..")).toBe("empty");
    expect(validateName("a?b")).toBe("illegal");
    expect(validateName("a/b")).toBe("illegal");
    expect(validateName("a:b")).toBe("illegal");
    expect(validateName("name.")).toBe("trailing");
    expect(validateName("name ")).toBe("trailing");
    expect(validateName("a\u0001b")).toBe("control");
    expect(validateName("CON")).toBe("reserved");
    expect(validateName("nul.txt")).toBe("reserved");
    expect(validateName("Com1.log")).toBe("reserved");
    expect(validateName("x".repeat(256))).toBe("long");
    expect(validateName("好".repeat(86))).toBe("long"); // 258 bytes
  });
  it("accepts ordinary names", () => {
    for (const n of ["a.txt", "照片 1.jpg", "CONSOLE.txt", ".hidden", "COM10", "emoji😀.png", "a b"]) expect(validateName(n), n).toBeNull();
  });
});

describe("analyze", () => {
  const inputs = [f("a.txt"), f("b.txt"), f("c.txt")];
  it("passes a clean batch and marks unchanged rows", () => {
    const rows = analyze(inputs, ["a.txt", "x.txt", "y.txt"]);
    expect(rows.map((r) => r.changed)).toEqual([false, true, true]);
    expect(rows.every((r) => r.problem === null)).toBe(true);
  });
  it("detects duplicate targets, case-insensitively", () => {
    const rows = analyze(inputs, ["a.txt", "Z.txt", "z.TXT"]);
    expect(rows.map((r) => r.problem)).toEqual([null, "duplicate", "duplicate"]);
  });
  it("allows swaps and chains because the sources move away", () => {
    const rows = analyze(inputs, ["b.txt", "a.txt", "c.txt"]);
    expect(rows.map((r) => r.problem)).toEqual([null, null, null]);
    expect(analyze(inputs, ["b.txt", "c.txt", "d.txt"]).every((r) => r.problem === null)).toBe(true);
  });
  it("detects existing files that stay in place", () => {
    const rows = analyze(inputs, ["a.txt", "b.txt", "keep.txt"], {});
    expect(rows[2].problem).toBeNull();
    const withSibling = analyze(inputs, ["a.txt", "b.txt", "Keep.txt"], { "/d": ["a.txt", "b.txt", "c.txt", "keep.txt"] });
    expect(withSibling[2].problem).toBe("exists");
    // a sibling that is itself being renamed away does not conflict
    expect(analyze(inputs, ["a.txt", "b.txt", "a2.txt"], { "/d": ["a.txt"] })[2].problem).toBeNull();
  });
  it("same name in different folders is fine", () => {
    const rows = analyze([f("a.txt", { path: "/x/a.txt" }), f("b.txt", { path: "/y/b.txt" })], ["n.txt", "n.txt"]);
    expect(rows.map((r) => r.problem)).toEqual([null, null]);
  });
  it("reports illegal names before conflicts", () => {
    const rows = analyze(inputs, ["a?.txt", "CON", "ok.txt"]);
    expect(rows.map((r) => r.problem)).toEqual(["illegal", "reserved", null]);
  });
  it("handles Windows paths", () => {
    expect(joinSibling("C:\\data\\a.txt", "b.txt")).toBe("C:\\data\\b.txt");
    expect(joinSibling("/data/a.txt", "b.txt")).toBe("/data/b.txt");
    expect(joinSibling("a.txt", "b.txt")).toBe("b.txt");
    const rows = analyze([f("a.txt", { path: "C:\\d\\a.txt" })], ["b.txt"], { "C:\\d": ["B.TXT"] });
    expect(rows[0].problem).toBe("exists");
  });
});
