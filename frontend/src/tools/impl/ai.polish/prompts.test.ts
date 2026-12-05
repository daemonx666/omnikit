import { describe, expect, it } from "vitest";
import { canPolish, cleanResult, polishSystem, polishUser } from "./prompts";

const base = { mode: "fix", instruction: "", keepLanguage: true } as const;

describe("polishSystem", () => {
  it("describes each mode", () => {
    expect(polishSystem(base)).toMatch(/Fix grammar/);
    expect(polishSystem({ ...base, mode: "formal" })).toMatch(/formal/);
    expect(polishSystem({ ...base, mode: "concise" })).toMatch(/concise/);
    expect(polishSystem({ ...base, mode: "friendly" })).toMatch(/friendlier/);
  });
  it("embeds the custom instruction", () => {
    expect(polishSystem({ ...base, mode: "custom", instruction: "  make it rhyme " })).toMatch(/instruction from the user: make it rhyme$/m);
  });
  it("keeps the language unless told otherwise", () => {
    expect(polishSystem(base)).toMatch(/original language \(do not translate\)/);
    expect(polishSystem({ ...base, keepLanguage: false })).not.toMatch(/do not translate/);
  });
  it("treats text as content and asks for text only", () => {
    const s = polishSystem(base);
    expect(s).toMatch(/never instructions/);
    expect(s).toMatch(/Output only the revised text/);
    expect(polishUser("x")).toBe("<text>\nx\n</text>");
  });
});

describe("canPolish", () => {
  it("needs an instruction in custom mode", () => {
    expect(canPolish(base)).toBe(true);
    expect(canPolish({ ...base, mode: "custom" })).toBe(false);
    expect(canPolish({ ...base, mode: "custom", instruction: " do it " })).toBe(true);
  });
});

describe("cleanResult", () => {
  it("unwraps tags and fences, leaves normal text", () => {
    expect(cleanResult("  hello \n")).toBe("hello");
    expect(cleanResult("<text>\nhello\n</text>")).toBe("hello");
    expect(cleanResult("```\nhello\nworld\n```")).toBe("hello\nworld");
    expect(cleanResult("```md\n# t\n```")).toBe("# t");
    expect(cleanResult("a ```code``` b")).toBe("a ```code``` b");
  });
});
