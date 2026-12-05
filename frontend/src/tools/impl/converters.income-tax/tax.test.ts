import { describe, expect, it } from "vitest";
import {
  annualTax,
  bonusSeparateTax,
  bonusTrapRanges,
  compareBonus,
  inTrap,
  monthlyWithholding,
  socialFromBase,
  DEFAULT_SOCIAL_RATES,
  specialDeductionMonthly,
  type SpecialInput,
} from "./tax";

describe("annual brackets", () => {
  it("applies rate and quick deduction at the boundaries", () => {
    expect(annualTax(0)).toBe(0);
    expect(annualTax(-100)).toBe(0);
    expect(annualTax(36000)).toBe(1080);
    expect(annualTax(36001)).toBe(1080.1);
    expect(annualTax(144000)).toBe(11880);
    expect(annualTax(144001)).toBe(11880.2);
    expect(annualTax(300000)).toBe(43080);
    expect(annualTax(420000)).toBe(73080);
    expect(annualTax(660000)).toBe(145080);
    expect(annualTax(960000)).toBe(250080);
    expect(annualTax(960001)).toBe(250080.45);
    expect(annualTax(1_000_000)).toBe(268080);
  });
  it("is continuous across brackets", () => {
    for (const t of [36000, 144000, 300000, 420000, 660000, 960000]) {
      expect(annualTax(t + 1) - annualTax(t)).toBeLessThan(0.5);
    }
  });
});

describe("monthly cumulative withholding", () => {
  const input = { salary: 20000, social: 3000, special: 2000, pensionAnnual: 0 };
  it("matches the worked example", () => {
    const r = monthlyWithholding(input);
    expect(r.rows.map((x) => x.tax).slice(0, 5)).toEqual([300, 300, 300, 580, 1000]);
    expect(r.rows[3].cumTaxable).toBe(40000);
    expect(r.rows[3].cumTax).toBe(1480);
    expect(r.rows[11].cumTaxable).toBe(120000);
    expect(r.rows[11].cumTax).toBe(9480);
    expect(r.totalTax).toBe(9480);
    expect(r.taxable).toBe(120000);
    expect(r.rows.reduce((s, x) => s + x.tax, 0)).toBeCloseTo(9480, 6);
    expect(r.rows[0].takeHome).toBe(16700);
    expect(r.totalTakeHome).toBe(12 * 17000 - 9480);
  });
  it("pays nothing when under the threshold", () => {
    const r = monthlyWithholding({ salary: 8000, social: 1000, special: 2000, pensionAnnual: 0 });
    expect(r.totalTax).toBe(0);
    expect(r.rows.every((x) => x.tax === 0)).toBe(true);
  });
  it("personal pension reduces tax: 12000 per year", () => {
    const a = monthlyWithholding(input);
    const b = monthlyWithholding({ ...input, pensionAnnual: 12000 });
    expect(b.taxable).toBe(108000);
    expect(b.totalTax).toBe(8280);
    expect(a.totalTax - b.totalTax).toBe(1200);
    // contribution above the cap is ignored
    expect(monthlyWithholding({ ...input, pensionAnnual: 50000 }).totalTax).toBe(8280);
  });
  it("stays on brackets as the cumulative amount climbs (high salary)", () => {
    const r = monthlyWithholding({ salary: 100000, social: 0, special: 0, pensionAnnual: 0 });
    expect(r.rows[0].tax).toBe(6980); // 95000 * 10% - 2520
    expect(r.rows[1].cumTax).toBe(21080); // 190000 * 20% - 16920
    expect(r.totalTax).toBe(annualTax(1_140_000));
    for (const row of r.rows) expect(row.tax).toBeGreaterThanOrEqual(0);
  });
});

describe("inputs", () => {
  it("computes social insurance from the base", () => {
    const s = socialFromBase(20000, 20000, DEFAULT_SOCIAL_RATES);
    expect(s).toEqual({ pension: 1600, medical: 400, unemployment: 100, fund: 2400, total: 4500 });
    expect(socialFromBase(10000, 10000, { ...DEFAULT_SOCIAL_RATES, fund: 5 }).total).toBe(1050 + 500);
  });
  it("sums special additional deductions", () => {
    const base: SpecialInput = { children: 0, infants: 0, continuing: false, housing: "none", elderly: "none", elderlyShare: 0 };
    expect(specialDeductionMonthly(base)).toBe(0);
    expect(specialDeductionMonthly({ ...base, children: 2, infants: 1, continuing: true, housing: "rent1500", elderly: "only" })).toBe(4000 + 2000 + 400 + 1500 + 3000);
    expect(specialDeductionMonthly({ ...base, housing: "loan" })).toBe(1000);
    expect(specialDeductionMonthly({ ...base, housing: "rent800" })).toBe(800);
    expect(specialDeductionMonthly({ ...base, housing: "rent1100" })).toBe(1100);
    expect(specialDeductionMonthly({ ...base, elderly: "shared", elderlyShare: 1000 })).toBe(1000);
    expect(specialDeductionMonthly({ ...base, elderly: "shared", elderlyShare: 2500 })).toBe(1500);
    expect(specialDeductionMonthly({ ...base, children: -3 })).toBe(0);
  });
});

describe("annual bonus", () => {
  it("separate tax uses the monthly-converted table", () => {
    expect(bonusSeparateTax(36000)).toBe(1080);
    expect(bonusSeparateTax(36001)).toBe(3390.1);
    expect(bonusSeparateTax(144000)).toBe(14190); // 12000 per month is still the 10% bracket
    expect(bonusSeparateTax(0)).toBe(0);
    expect(bonusSeparateTax(100000)).toBe(9790); // 8333/month -> 10%, 210
  });
  it("recommends separate taxation for a typical salary", () => {
    const c = compareBonus({ salary: 20000, social: 3000, special: 2000, pensionAnnual: 0 }, 36000);
    expect(c.separateBonusTax).toBe(1080);
    expect(c.separateTotal).toBe(9480 + 1080);
    expect(c.combinedTotal).toBe(14280 + 9480 - 9480);
    expect(c.combinedBonusTax).toBe(4800);
    expect(c.best).toBe("separate");
    expect(c.saving).toBe(3720);
  });
  it("recommends combining when the salary leaves unused deductions", () => {
    const c = compareBonus({ salary: 5000, social: 0, special: 0, pensionAnnual: 0 }, 40000);
    expect(c.separateTotal).toBe(3790);
    expect(c.combinedTotal).toBe(1480);
    expect(c.best).toBe("combined");
    expect(c.saving).toBe(2310);
  });
  it("breaks ties in favour of separate taxation", () => {
    const c = compareBonus({ salary: 5000, social: 0, special: 0, pensionAnnual: 0 }, 36000);
    expect(c.separateTotal).toBe(1080);
    expect(c.combinedTotal).toBe(1080);
    expect(c.best).toBe("separate");
  });
  it("lists the bonus trap ranges", () => {
    expect(bonusTrapRanges()).toEqual([
      { from: 36000, to: 38566.67 },
      { from: 144000, to: 160500 },
      { from: 300000, to: 318333.33 },
      { from: 420000, to: 447500 },
      { from: 660000, to: 706538.46 },
      { from: 960000, to: 1120000 },
    ]);
    expect(inTrap(37000)).toEqual({ from: 36000, to: 38566.67 });
    expect(inTrap(36000)).toBeNull();
    expect(inTrap(50000)).toBeNull();
    // inside the trap you really do keep less than at the threshold
    const net = (b: number) => b - bonusSeparateTax(b);
    expect(net(38000)).toBeLessThan(net(36000));
    expect(net(38566.67)).toBeCloseTo(net(36000), 0);
    expect(net(39000)).toBeGreaterThan(net(36000));
  });
});
