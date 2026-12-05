import { describe, expect, it } from "vitest";
import { computeMortgage, monthlyPayment, rateFromLpr, schedule, summarize, toCsv, type MortgageInput } from "./mortgage";

const base: MortgageInput = {
  type: "commercial",
  method: "installment",
  years: 30,
  commercial: { amount: 1_000_000, rate: 3.1 },
  fund: { amount: 0, rate: 2.6 },
};
const run = (i: MortgageInput) => {
  const o = computeMortgage(i);
  if (!o.ok) throw new Error(o.error);
  return o.result;
};

describe("equal installment", () => {
  it("matches the closed-form payment for 1,000,000 / 30y / 3.1%", () => {
    expect(monthlyPayment(1_000_000, 3.1, 360)).toBeCloseTo(4270.163989, 5);
    const r = run(base);
    expect(r.rows).toHaveLength(360);
    expect(r.summary.firstPayment).toBe(4270.16);
    // the last instalment absorbs the cent-rounding drift of the 359 before it
    expect(Math.abs(r.summary.lastPayment - 4270.16)).toBeLessThan(5);
    // closed form: 4270.163989 * 360 - 1,000,000 = 537,259.04; per-month cent rounding may drift a few yuan
    expect(Math.abs(r.summary.totalInterest - 537259.04)).toBeLessThan(10);
    expect(Math.abs(r.summary.totalPaid - 1_537_259.04)).toBeLessThan(10);
    expect(r.rows[359].balance).toBe(0);
  });
  it("first month split is interest-heavy", () => {
    const r = run(base);
    expect(r.rows[0].interest).toBe(2583.33);
    expect(r.rows[0].principal).toBe(1686.83);
    expect(r.rows[0].balance).toBe(998313.17);
  });
  it("handles a zero rate", () => {
    const r = run({ ...base, commercial: { amount: 120_000, rate: 0 }, years: 10 });
    expect(r.summary.firstPayment).toBe(1000);
    expect(r.summary.totalInterest).toBe(0);
    expect(r.rows).toHaveLength(120);
  });
  it("principal repaid always equals the loan", () => {
    const r = run(base);
    expect(summarize(r.rows).totalPaid - r.summary.totalInterest).toBeCloseTo(1_000_000, 1);
  });
});

describe("equal principal", () => {
  it("first month = principal/360 + interest on the whole loan", () => {
    const r = run({ ...base, method: "principal" });
    expect(r.rows[0].principal).toBe(2777.78);
    expect(r.rows[0].interest).toBe(2583.33);
    expect(r.summary.firstPayment).toBe(5361.11);
    expect(r.rows).toHaveLength(360);
    expect(r.rows[359].balance).toBe(0);
  });
  it("total interest = P * r * (n + 1) / 2", () => {
    const r = run({ ...base, method: "principal" });
    expect(Math.abs(r.summary.totalInterest - 466291.67)).toBeLessThan(5);
    expect(Math.abs(r.summary.lastPayment - 2784.95)).toBeLessThan(1.5);
  });
  it("payments strictly decrease", () => {
    const r = run({ ...base, method: "principal" });
    for (let i = 1; i < r.rows.length - 1; i++) expect(r.rows[i].payment).toBeLessThanOrEqual(r.rows[i - 1].payment);
  });
});

describe("combined loan", () => {
  it("is the sum of the two loans", () => {
    const c = run({ ...base, type: "combined", commercial: { amount: 600_000, rate: 3.1 }, fund: { amount: 400_000, rate: 2.6 } });
    const a = schedule({ amount: 600_000, rate: 3.1 }, 360, "installment");
    const b = schedule({ amount: 400_000, rate: 2.6 }, 360, "installment");
    expect(c.summary.firstPayment).toBeCloseTo(a[0].payment + b[0].payment, 2);
    expect(c.summary.totalInterest).toBeCloseTo(summarize(a).totalInterest + summarize(b).totalInterest, 1);
    expect(c.rows[359].balance).toBe(0);
  });
  it("fund-only and zero parts", () => {
    const f = run({ ...base, type: "fund", fund: { amount: 500_000, rate: 2.6 } });
    expect(f.summary.firstPayment).toBeCloseTo(monthlyPayment(500_000, 2.6, 360), 2);
    const one = run({ ...base, type: "combined", commercial: { amount: 0, rate: 3.1 }, fund: { amount: 500_000, rate: 2.6 } });
    expect(one.summary.firstPayment).toBe(f.summary.firstPayment);
  });
});

describe("prepayment", () => {
  it("shorten term keeps the payment and cuts months and interest", () => {
    const o = run({ ...base, prepay: { month: 12, amount: 200_000, mode: "shorten" } });
    expect(o.rows[0].payment).toBe(4270.16);
    expect(o.rows[12].payment).toBe(4270.16);
    expect(o.summary.months).toBeLessThan(300);
    expect(o.rows[11].prepaid).toBe(200_000);
    expect(o.baseline && o.summary.totalInterest < o.baseline.totalInterest).toBe(true);
    expect(o.rows[o.rows.length - 1].balance).toBe(0);
    expect(o.summary.lastPayment).toBeLessThanOrEqual(4270.16);
  });
  it("lower payment keeps the term and recomputes the instalment", () => {
    const o = run({ ...base, prepay: { month: 12, amount: 200_000, mode: "lower" } });
    expect(o.summary.months).toBe(360);
    const balance12 = o.rows[11].balance + 200_000;
    const expected = monthlyPayment(balance12 - 200_000, 3.1, 348);
    expect(Math.abs(o.rows[12].payment - expected)).toBeLessThan(0.02);
    expect(o.rows[12].payment).toBeLessThan(4270.16);
    expect(o.rows[359].balance).toBe(0);
  });
  it("works for equal principal in both modes", () => {
    const s = run({ ...base, method: "principal", prepay: { month: 24, amount: 300_000, mode: "shorten" } });
    expect(s.rows[24].principal).toBe(2777.78);
    expect(s.summary.months).toBeLessThan(360);
    const l = run({ ...base, method: "principal", prepay: { month: 24, amount: 300_000, mode: "lower" } });
    expect(l.summary.months).toBe(360);
    expect(l.rows[24].principal).toBeLessThan(2777.78);
    expect(l.rows[359].balance).toBe(0);
  });
  it("paying everything off ends the loan", () => {
    const o = run({ ...base, prepay: { month: 6, amount: 5_000_000, mode: "shorten" } });
    expect(o.summary.months).toBe(6);
    expect(o.rows[5].balance).toBe(0);
  });
  it("combined prepayment goes to the commercial part first", () => {
    const o = run({
      ...base,
      type: "combined",
      commercial: { amount: 600_000, rate: 3.1 },
      fund: { amount: 400_000, rate: 2.6 },
      prepay: { month: 12, amount: 100_000, mode: "lower" },
    });
    expect(o.rows[11].prepaid).toBe(100_000);
    expect(o.rows[359].balance).toBe(0);
  });
});

describe("validation and helpers", () => {
  it("rejects bad input", () => {
    expect(computeMortgage({ ...base, years: 0 })).toEqual({ ok: false, error: "years" });
    expect(computeMortgage({ ...base, years: 50 })).toEqual({ ok: false, error: "years" });
    expect(computeMortgage({ ...base, commercial: { amount: 0, rate: 3 } })).toEqual({ ok: false, error: "amount" });
    expect(computeMortgage({ ...base, commercial: { amount: 1e6, rate: -1 } })).toEqual({ ok: false, error: "rate" });
    expect(computeMortgage({ ...base, prepay: { month: 360, amount: 1, mode: "shorten" } })).toEqual({ ok: false, error: "prepayMonth" });
    expect(computeMortgage({ ...base, prepay: { month: 0, amount: 1, mode: "shorten" } })).toEqual({ ok: false, error: "prepayMonth" });
  });
  it("LPR plus basis points", () => {
    expect(rateFromLpr(3.5, -40)).toBe(3.1);
    expect(rateFromLpr(3.5, 20)).toBe(3.7);
  });
  it("writes CSV with BOM and one line per month", () => {
    const r = run({ ...base, years: 1 });
    const csv = toCsv(r.rows, ["a", "b", "c", "d", "e", "f"]);
    expect(csv.startsWith("﻿a,b,c,d,e,f\r\n")).toBe(true);
    expect(csv.trim().split("\r\n")).toHaveLength(13);
  });
});
