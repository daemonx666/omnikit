import { describe, expect, it } from "vitest";
import { safeFileName } from "./png";

describe("safeFileName", () => {
  it("replaces unsafe characters and trims", () => {
    expect(safeFileName('a/b:c*"d', "x")).toBe("a_b_c__d");
    expect(safeFileName("  ", "text")).toBe("text");
    expect(safeFileName("标题：副标题", "x")).toBe("标题：副标题");
    expect(safeFileName("x".repeat(100), "y")).toHaveLength(40);
  });
});
