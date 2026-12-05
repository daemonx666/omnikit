import { describe, expect, it } from "vitest";
import { FORM_KEYS, hasChinese, lines, parsePos, progressFraction, sortTags, stars, TAG_KEYS } from "./dict";
import messages from "./messages";

describe("dictionary helpers", () => {
  it("detects Chinese input", () => {
    expect(hasChinese("放弃")).toBe(true);
    expect(hasChinese("give up 放弃")).toBe(true);
    expect(hasChinese("abandon")).toBe(false);
    expect(hasChinese("")).toBe(false);
    expect(hasChinese("こんにちは")).toBe(false);
  });
  it("splits translation lines", () => {
    expect(lines("vt. 放弃\r\n\n n. 放任 \n")).toEqual(["vt. 放弃", "n. 放任"]);
    expect(lines("")).toEqual([]);
  });
  it("parses the part-of-speech share", () => {
    expect(parsePos("n:46/v:54")).toEqual([
      { pos: "n", pct: 46 },
      { pos: "v", pct: 54 },
    ]);
    expect(parsePos("")).toEqual([]);
    expect(parsePos("junk/x:y")).toEqual([]);
  });
  it("draws Collins stars", () => {
    expect(stars(3)).toBe("★★★☆☆");
    expect(stars(0)).toBe("");
    expect(stars(9)).toBe("★★★★★");
    expect(stars(-1)).toBe("");
  });
  it("orders exam tags", () => {
    expect(sortTags(["gre", "xx", "cet4", "zk", "ky"])).toEqual(["zk", "cet4", "ky", "gre", "xx"]);
  });
  it("computes progress", () => {
    expect(progressFraction(50, 200)).toBe(0.25);
    expect(progressFraction(300, 200)).toBe(1);
    expect(progressFraction(5, 0)).toBe(-1);
    expect(progressFraction(5, -1)).toBe(-1);
  });
  it("has a message for every tag and form kind in both languages", () => {
    for (const k of [...Object.values(TAG_KEYS), ...Object.values(FORM_KEYS)]) {
      expect(messages.en[k as keyof typeof messages.en], k).toBeTruthy();
      expect(messages["zh-CN"][k as keyof (typeof messages)["zh-CN"]], k).toBeTruthy();
    }
  });
});
