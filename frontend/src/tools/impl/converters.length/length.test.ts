import { describe, expect, it } from "vitest";
import { LENGTH_UNITS } from "./length";
import { clean, convertAll, formatQuantity, parseNumber } from "./units";

describe("length units", () => {
  it("converts between metric and imperial", () => {
    const r = convertAll(1, "mi", LENGTH_UNITS);
    expect(r.m).toBe(1609.344);
    expect(r.km).toBeCloseTo(1.609344, 12);
    expect(r.ft).toBe(5280);
    expect(r.yd).toBe(1760);
    expect(r.in).toBe(63360);
    expect(r.nmi).toBeCloseTo(0.868976, 6);
  });
  it("converts traditional Chinese units with modern definitions", () => {
    const r = convertAll(1, "chi", LENGTH_UNITS);
    expect(r.m).toBeCloseTo(1 / 3, 14);
    expect(r.cun).toBe(10);
    expect(r.fen).toBe(100);
    expect(r.lii).toBe(1000);
    expect(r.hao).toBe(10000);
    expect(r.zhang).toBeCloseTo(0.1, 14);
    expect(convertAll(1, "li", LENGTH_UNITS).m).toBe(500);
    expect(convertAll(1, "li", LENGTH_UNITS).zhang).toBe(150);
    expect(convertAll(1, "m", LENGTH_UNITS).chi).toBe(3);
  });
  it("handles astronomical units", () => {
    const r = convertAll(1, "ly", LENGTH_UNITS);
    expect(r.m).toBe(9460730472580800);
    expect(r.au).toBeCloseTo(63241.0771, 3);
    expect(r.pc).toBeCloseTo(0.306601, 6);
    expect(convertAll(1, "pc", LENGTH_UNITS).ly).toBeCloseTo(3.26156, 4);
    expect(convertAll(1, "au", LENGTH_UNITS).km).toBeCloseTo(149597870.7, 6);
  });
  it("round trips and is clean of float noise", () => {
    expect(convertAll(0.1, "m", LENGTH_UNITS).cm).toBe(10);
    expect(convertAll(1, "nm", LENGTH_UNITS).m).toBe(1e-9);
    expect(clean(0.1 + 0.2)).toBe(0.3);
  });
  it("parses numbers", () => {
    expect(parseNumber("1,234.5")).toBe(1234.5);
    expect(parseNumber("−3")).toBe(-3);
    expect(parseNumber("1e3")).toBe(1000);
    expect(parseNumber("")).toBeNull();
    expect(parseNumber("1.2.3")).toBeNull();
    expect(parseNumber("abc")).toBeNull();
  });
  it("formats quantities", () => {
    expect(formatQuantity(1234.56789, 6, "en")).toBe("1,234.57");
    expect(formatQuantity(1234.56789, 6, "en", false)).toBe("1234.57");
    expect(formatQuantity(9460730472580800000000000, 6, "en")).toBe("9.46073e24");
    expect(formatQuantity(1e-9, 6, "en")).toBe("1e-9");
    expect(formatQuantity(0, 6, "en")).toBe("0");
    expect(formatQuantity(-0.5, 6, "en")).toBe("-0.5");
  });
});
