import { describe, expect, it } from "vitest";
import { cleanHistory, contrastRows, describe as describeColor, parseHex, readableOn } from "./picker";

describe("describe", () => {
  it("formats HEX, RGB, HSL and OKLCH", () => {
    const d = describeColor("#ff0000")!;
    expect(d.hex).toBe("#FF0000");
    expect(d.rgb).toBe("rgb(255, 0, 0)");
    expect(d.hsl).toBe("hsl(0, 100%, 50%)");
    expect(d.oklch).toMatch(/^oklch\(62\.8\d?%/);
  });
  it("rejects non-colors and short hex", () => {
    expect(describeColor("red")).toBeNull();
    expect(describeColor("#fff")).toBeNull();
    expect(parseHex("#12345g")).toBeNull();
    expect(parseHex(" #00ff00 ")).not.toBeNull();
  });
});

describe("contrast", () => {
  it("black on white is 21:1 AAA, white on white is 1:1", () => {
    const [onWhite, onBlack] = contrastRows("#000000");
    expect(onWhite).toMatchObject({ against: "#FFFFFF", ratio: "21.00", level: "AAA", large: true });
    expect(onBlack).toMatchObject({ against: "#000000", ratio: "1.00", level: "", large: false });
  });
  it("mid grey #767676 just passes AA on white", () => {
    expect(contrastRows("#767676")[0]).toMatchObject({ level: "AA" });
    expect(contrastRows("#777777")[0].level).toBe("");
  });
  it("is empty for invalid input", () => {
    expect(contrastRows("nope")).toEqual([]);
  });
});

describe("readableOn", () => {
  it("picks white on dark and black on light", () => {
    expect(readableOn("#112233")).toBe("#FFFFFF");
    expect(readableOn("#FFEE88")).toBe("#000000");
  });
});

describe("cleanHistory", () => {
  it("drops invalid and duplicate entries, upper-cases and caps", () => {
    const out = cleanHistory([
      { hex: "#aabbcc", at: 3 },
      { hex: "bad", at: 2 },
      { hex: "#AABBCC", at: 1 },
      { hex: "#000000", at: 0 },
    ]);
    expect(out).toEqual([
      { hex: "#AABBCC", at: 3 },
      { hex: "#000000", at: 0 },
    ]);
    expect(cleanHistory(null)).toEqual([]);
    expect(cleanHistory([{ hex: "#000000", at: 1 }, { hex: "#111111", at: 2 }], 1)).toHaveLength(1);
  });
});
