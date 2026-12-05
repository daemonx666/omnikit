import { describe, expect, it } from "vitest";
import { cellText, defaultSelect, oneLine, pageInfo, pushHistory, quoteIdent, textToRun } from "./sql";

describe("sql helpers", () => {
  it("keeps the last 30 distinct queries, newest first", () => {
    let h: string[] = [];
    for (let i = 0; i < 40; i++) h = pushHistory(h, `SELECT ${i}`);
    expect(h).toHaveLength(30);
    expect(h[0]).toBe("SELECT 39");
    h = pushHistory(h, "  SELECT 20  ");
    expect(h[0]).toBe("SELECT 20");
    expect(h.filter((x) => x === "SELECT 20")).toHaveLength(1);
    expect(pushHistory(h, "   ")).toBe(h);
  });
  it("quotes identifiers, including Chinese and quotes", () => {
    expect(quoteIdent("订单")).toBe('"订单"');
    expect(quoteIdent('a"b')).toBe('"a""b"');
    expect(defaultSelect("t")).toBe('SELECT * FROM "t" LIMIT 100;');
  });
  it("runs the selection when present", () => {
    expect(textToRun("SELECT 1; SELECT 2", 0, 0)).toBe("SELECT 1; SELECT 2");
    expect(textToRun("SELECT 1; SELECT 2", 10, 18)).toBe("SELECT 2");
    expect(textToRun("abc", 1, 1)).toBe("abc");
  });
  it("computes pages", () => {
    expect(pageInfo(0, 100, 0)).toEqual({ from: 0, to: 0, pages: 1 });
    expect(pageInfo(0, 100, 250)).toEqual({ from: 1, to: 100, pages: 3 });
    expect(pageInfo(2, 100, 250)).toEqual({ from: 201, to: 250, pages: 3 });
    expect(pageInfo(9, 100, 250).from).toBe(201);
  });
  it("formats cells and history lines", () => {
    expect(cellText(null)).toBe("");
    expect(cellText(0)).toBe("0");
    expect(cellText("0123")).toBe("0123");
    expect(oneLine("SELECT *\n  FROM t")).toBe("SELECT * FROM t");
    expect(oneLine("x".repeat(100), 10)).toHaveLength(10);
  });
});
