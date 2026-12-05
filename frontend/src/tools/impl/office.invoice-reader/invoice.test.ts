import { describe, expect, it } from "vitest";
import { duplicateIndexes, formatCents, sumCents, toCents, toTsv, type Invoice } from "./invoice";

const inv = (o: Partial<Invoice>): Invoice => ({
  file: "", source: "pdf", type: "", code: "", number: "", date: "", checkCode: "", buyerName: "", buyerTaxId: "", sellerName: "", sellerTaxId: "",
  amount: "", tax: "", total: "", warnings: [], ...o,
});

describe("invoice helpers", () => {
  it("parses money to cents without float drift", () => {
    expect(toCents("1,234.50")).toBe(123450);
    expect(toCents("0.1")).toBe(10);
    expect(toCents("¥ 19.99")).toBe(1999);
    expect(toCents("-5.5")).toBe(-550);
    expect(toCents("")).toBe(0);
    expect(toCents("abc")).toBe(0);
  });
  it("sums exactly", () => {
    const items = [inv({ total: "0.10" }), inv({ total: "0.20" }), inv({ total: "" })];
    expect(sumCents(items, "total")).toBe(30);
    expect(formatCents(30, "en")).toBe("0.30");
    expect(formatCents(123456789, "en")).toBe("1,234,567.89");
  });
  it("finds duplicate invoice numbers", () => {
    const items = [inv({ code: "A", number: "1" }), inv({ code: "A", number: "2" }), inv({ code: "A", number: "1" }), inv({ code: "B", number: "1" }), inv({})];
    expect([...duplicateIndexes(items)].sort()).toEqual([0, 2]);
  });
  it("builds TSV with totals", () => {
    const items = [inv({ file: "a.pdf", number: "1", amount: "10.00", tax: "0.60", total: "10.60" }), inv({ file: "b\t.pdf", total: "1.00" })];
    const tsv = toTsv(items, Array(13).fill("h"), "Total");
    const lines = tsv.trimEnd().split("\n");
    expect(lines).toHaveLength(4);
    expect(lines[2].split("\t")[0]).toBe("b .pdf");
    expect(lines[3].split("\t").slice(10)).toEqual(["10.00", "0.60", "11.60"]);
  });
});
