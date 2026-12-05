import { describe, expect, it } from "vitest";
import { encodingLabel, prettyNote, SOURCE_IDS, TARGET_IDS, targetLabel } from "./encodings";

describe("encoding labels", () => {
  it("has a readable label for every id", () => {
    for (const id of [...SOURCE_IDS, ...TARGET_IDS]) expect(encodingLabel(id).length).toBeGreaterThan(0);
    expect(encodingLabel("shift_jis")).toBe("Shift_JIS");
    expect(encodingLabel("unknown-x")).toBe("unknown-x");
  });
  it("mentions the BOM for UTF-16", () => {
    expect(targetLabel("utf-16le")).toContain("BOM");
  });
  it("prettifies a Go note", () => {
    expect(prettyNote("gb18030 → utf-8")).toBe("GB18030 / GBK → UTF-8");
    expect(prettyNote("")).toBe("");
    expect(prettyNote("something")).toBe("something");
  });
});
