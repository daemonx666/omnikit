import { describe, expect, it } from "vitest";
import { analyze, defaultSelection, detectHeader, parseNumber, parseTable } from "./table";
import { buildConfig, valueLabelsPlugin, type ChartSpec } from "./chart";

describe("parseNumber", () => {
  it("handles plain, signed, decimal and exponent numbers", () => {
    expect(parseNumber("42")).toBe(42);
    expect(parseNumber(" -3.5 ")).toBe(-3.5);
    expect(parseNumber("+7")).toBe(7);
    expect(parseNumber(".5")).toBe(0.5);
    expect(parseNumber("1e3")).toBe(1000);
  });
  it("strips thousands separators, percent, currency", () => {
    expect(parseNumber("1,234")).toBe(1234);
    expect(parseNumber("12,345,678.9")).toBe(12345678.9);
    expect(parseNumber("45.6%")).toBe(45.6);
    expect(parseNumber("$1,200")).toBe(1200);
    expect(parseNumber("-¥3,000")).toBe(-3000);
    expect(parseNumber("(45)")).toBe(-45);
    expect(parseNumber("1 234")).toBe(1234);
  });
  it("rejects non-numbers and ambiguous commas", () => {
    for (const s of ["", "abc", "12abc", "1,5", "1,23,456", "--1", "1.2.3", "NaN", "Infinity"]) expect(parseNumber(s), s).toBeNull();
  });
});

describe("parseTable", () => {
  it("parses CSV", () => {
    const r = parseTable("a,b\n1,2\n3,4\n");
    expect(r.delimiter).toBe(",");
    expect(r.rows).toEqual([["a", "b"], ["1", "2"], ["3", "4"]]);
  });
  it("parses TSV pasted from a spreadsheet even with commas inside numbers", () => {
    const r = parseTable("Name\tSales\nA\t1,200\nB\t3,400\n");
    expect(r.delimiter).toBe("\t");
    expect(r.rows[1]).toEqual(["A", "1,200"]);
  });
  it("handles quoted fields, semicolons, BOM, CRLF and ragged rows", () => {
    expect(parseTable('x,y\n"1,200","a ""q"""\r\n').rows[1]).toEqual(["1,200", 'a "q"']);
    expect(parseTable("a;b\n1;2").delimiter).toBe(";");
    expect(parseTable("﻿a,b\n1,2").rows[0]).toEqual(["a", "b"]);
    expect(parseTable("a,b,c\n1,2").rows[1]).toEqual(["1", "2", ""]);
  });
  it("returns nothing for blank input", () => {
    expect(parseTable("  \n ").rows).toEqual([]);
  });
});

describe("header and column detection", () => {
  it("detects headers", () => {
    expect(detectHeader([["Month", "Sales"], ["Jan", "10"]])).toBe(true);
    expect(detectHeader([["1", "2"], ["3", "4"]])).toBe(false);
    expect(detectHeader([["Jan", "10"], ["Feb", "20"]])).toBe(false);
    expect(detectHeader([["only"]])).toBe(false);
  });
  it("finds numeric columns and defaults", () => {
    const rows = parseTable("Month\tSales\tShare\tNote\nJan\t1,200\t10%\tx\nFeb\t900\t8.5%\ty\nMar\t\t7%\tz").rows;
    const a = analyze(rows, true);
    expect(a.rowCount).toBe(3);
    expect(a.columns.map((c) => c.numeric)).toEqual([false, true, true, false]);
    expect(a.columns[1].values).toEqual([1200, 900, null]);
    expect(a.columns[2].values).toEqual([10, 8.5, 7]);
    expect(defaultSelection(a)).toEqual({ label: 0, values: [1, 2] });
  });
  it("names columns when there is no header", () => {
    const a = analyze([["a", "1"], ["b", "2"]], false);
    expect(a.columns[0].name).toBe("Column 1");
    expect(a.rowCount).toBe(2);
  });
  it("uses column 0 as label when everything is numeric", () => {
    const a = analyze([["1", "2"], ["3", "4"]], false);
    expect(defaultSelection(a)).toEqual({ label: 0, values: [1] });
  });
});

describe("buildConfig", () => {
  const base: ChartSpec = {
    kind: "bar",
    labels: ["A", "B"],
    series: [{ name: "S1", values: [1, 2] }, { name: "S2", values: [3, null] }],
    title: "T",
    legend: true,
    dataLabels: false,
  };
  const theme = { text: "#111", grid: "#ddd" };
  it("maps kinds", () => {
    expect(buildConfig(base, theme).type).toBe("bar");
    expect(buildConfig({ ...base, kind: "barH" }, theme).options.indexAxis).toBe("y");
    const st = buildConfig({ ...base, kind: "stacked" }, theme);
    expect((st.options.scales as any).x.stacked).toBe(true);
    expect((st.options.scales as any).y.stacked).toBe(true);
    expect(buildConfig({ ...base, kind: "line" }, theme).type).toBe("line");
    const area = buildConfig({ ...base, kind: "area" }, theme);
    expect(area.type).toBe("line");
    expect((area.data.datasets[0] as any).fill).toBe("origin");
  });
  it("uses the first series only for pie and doughnut, with one color per slice", () => {
    const pie = buildConfig({ ...base, kind: "pie" }, theme);
    expect(pie.data.datasets).toHaveLength(1);
    expect((pie.data.datasets[0] as any).backgroundColor).toHaveLength(2);
    expect(buildConfig({ ...base, kind: "doughnut" }, theme).type).toBe("doughnut");
  });
  it("keeps gaps, title and legend", () => {
    const c = buildConfig(base, theme);
    expect((c.data.datasets[1] as any).data).toEqual([3, null]);
    expect(c.options.plugins.title.text).toBe("T");
    expect(c.options.plugins.legend.display).toBe(true);
    expect(buildConfig({ ...base, title: "", legend: false }, theme).options.plugins.legend.display).toBe(false);
  });
  it("exposes a label plugin", () => {
    expect(valueLabelsPlugin("#000", false, false).id).toBe("valueLabels");
  });
});
