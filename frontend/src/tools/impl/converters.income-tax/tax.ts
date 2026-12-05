/**
 * China individual income tax, comprehensive income (wages) with the cumulative withholding method,
 * and the annual lump-sum bonus (separate vs combined). Follows the rules in force at the time of writing;
 * check the latest policy before relying on it.
 */

export interface Bracket {
  /** Upper bound of the taxable amount (inclusive). */
  upTo: number;
  rate: number;
  quick: number;
}

/** Annual comprehensive income brackets. */
export const ANNUAL_BRACKETS: Bracket[] = [
  { upTo: 36000, rate: 0.03, quick: 0 },
  { upTo: 144000, rate: 0.1, quick: 2520 },
  { upTo: 300000, rate: 0.2, quick: 16920 },
  { upTo: 420000, rate: 0.25, quick: 31920 },
  { upTo: 660000, rate: 0.3, quick: 52920 },
  { upTo: 960000, rate: 0.35, quick: 85920 },
  { upTo: Infinity, rate: 0.45, quick: 181920 },
];

/** Monthly-converted brackets for the separately taxed annual bonus. */
export const BONUS_BRACKETS: Bracket[] = [
  { upTo: 3000, rate: 0.03, quick: 0 },
  { upTo: 12000, rate: 0.1, quick: 210 },
  { upTo: 25000, rate: 0.2, quick: 1410 },
  { upTo: 35000, rate: 0.25, quick: 2660 },
  { upTo: 55000, rate: 0.3, quick: 4410 },
  { upTo: 80000, rate: 0.35, quick: 7160 },
  { upTo: Infinity, rate: 0.45, quick: 15160 },
];

export const BASIC_DEDUCTION_MONTHLY = 5000;
export const PERSONAL_PENSION_MAX = 12000;

export const r2 = (x: number) => Math.round((x + Number.EPSILON) * 100) / 100;

export function bracketFor(table: Bracket[], amount: number): Bracket {
  return table.find((b) => amount <= b.upTo) ?? table[table.length - 1];
}

/** Tax on an annual taxable amount (comprehensive income). */
export function annualTax(taxable: number): number {
  if (taxable <= 0) return 0;
  const b = bracketFor(ANNUAL_BRACKETS, taxable);
  return r2(taxable * b.rate - b.quick);
}

/** Tax on a bonus taxed separately: bracket picked by bonus / 12. */
export function bonusSeparateTax(bonus: number): number {
  if (bonus <= 0) return 0;
  const b = bracketFor(BONUS_BRACKETS, bonus / 12);
  return r2(bonus * b.rate - b.quick);
}

// ---- Inputs: social insurance and housing fund ----

export interface SocialRates {
  pension: number; // percent
  medical: number;
  unemployment: number;
  fund: number; // housing fund, percent (5–12)
}
export const DEFAULT_SOCIAL_RATES: SocialRates = { pension: 8, medical: 2, unemployment: 0.5, fund: 12 };

export interface SocialBreakdown {
  pension: number;
  medical: number;
  unemployment: number;
  fund: number;
  total: number;
}

/** Monthly personal contributions from the contribution base(s). */
export function socialFromBase(base: number, fundBase: number, rates: SocialRates): SocialBreakdown {
  const pension = r2((base * rates.pension) / 100);
  const medical = r2((base * rates.medical) / 100);
  const unemployment = r2((base * rates.unemployment) / 100);
  const fund = r2((fundBase * rates.fund) / 100);
  return { pension, medical, unemployment, fund, total: r2(pension + medical + unemployment + fund) };
}

// ---- Special additional deductions ----

export type Housing = "none" | "loan" | "rent1500" | "rent1100" | "rent800";
export type Elderly = "none" | "only" | "shared";

export interface SpecialInput {
  children: number; // 子女教育, 2000 per child per month
  infants: number; // 3 岁以下婴幼儿照护, 2000 per child per month
  continuing: boolean; // 继续教育 400
  housing: Housing; // 住房贷款利息 1000 or 住房租金 800/1100/1500 (mutually exclusive)
  elderly: Elderly; // 赡养老人 3000 (only child) / share up to 1500
  elderlyShare: number; // monthly amount when shared (0–1500)
}

export const SPECIAL_RATES = { child: 2000, infant: 2000, continuing: 400, loan: 1000, elderlyOnly: 3000, elderlySharedMax: 1500 };

export function specialDeductionMonthly(s: SpecialInput): number {
  const housing = s.housing === "loan" ? 1000 : s.housing === "rent1500" ? 1500 : s.housing === "rent1100" ? 1100 : s.housing === "rent800" ? 800 : 0;
  const elderly =
    s.elderly === "only" ? SPECIAL_RATES.elderlyOnly : s.elderly === "shared" ? Math.min(Math.max(0, s.elderlyShare), SPECIAL_RATES.elderlySharedMax) : 0;
  return (
    Math.max(0, Math.floor(s.children)) * SPECIAL_RATES.child +
    Math.max(0, Math.floor(s.infants)) * SPECIAL_RATES.infant +
    (s.continuing ? SPECIAL_RATES.continuing : 0) +
    housing +
    elderly
  );
}

// ---- Monthly withholding (cumulative method) ----

export interface TaxInput {
  /** Monthly pre-tax salary. */
  salary: number;
  /** Monthly personal social insurance + housing fund. */
  social: number;
  /** Monthly special additional deductions. */
  special: number;
  /** Personal pension contribution per year (capped at 12,000). */
  pensionAnnual: number;
}

export interface MonthRow {
  month: number;
  cumIncome: number;
  cumDeduction: number;
  cumTaxable: number;
  rate: number;
  cumTax: number;
  tax: number;
  takeHome: number;
}

export interface AnnualResult {
  rows: MonthRow[];
  totalTax: number;
  totalTakeHome: number;
  /** Annual taxable income from wages. */
  taxable: number;
}

export function monthlyWithholding(input: TaxInput): AnnualResult {
  const pension = Math.min(Math.max(0, input.pensionAnnual), PERSONAL_PENSION_MAX);
  const perMonthDeduction = BASIC_DEDUCTION_MONTHLY + input.social + input.special + pension / 12;
  const rows: MonthRow[] = [];
  let prevCum = 0;
  let totalTax = 0;
  let totalTakeHome = 0;
  for (let m = 1; m <= 12; m++) {
    const cumIncome = r2(input.salary * m);
    const cumDeduction = r2(perMonthDeduction * m);
    const cumTaxable = Math.max(0, r2(cumIncome - cumDeduction));
    const cumTax = annualTax(cumTaxable);
    const tax = Math.max(0, r2(cumTax - prevCum));
    prevCum = Math.max(prevCum, cumTax);
    const takeHome = r2(input.salary - input.social - tax);
    totalTax = r2(totalTax + tax);
    totalTakeHome = r2(totalTakeHome + takeHome);
    rows.push({ month: m, cumIncome, cumDeduction, cumTaxable, rate: cumTaxable > 0 ? bracketFor(ANNUAL_BRACKETS, cumTaxable).rate : 0, cumTax, tax, takeHome });
  }
  const taxable = Math.max(0, r2(input.salary * 12 - perMonthDeduction * 12));
  return { rows, totalTax, totalTakeHome, taxable };
}

// ---- Annual bonus ----

export interface BonusComparison {
  bonus: number;
  /** Salary tax for the year without the bonus. */
  salaryTax: number;
  separateBonusTax: number;
  /** Total annual tax with the bonus taxed separately. */
  separateTotal: number;
  /** Extra tax caused by merging the bonus into comprehensive income. */
  combinedBonusTax: number;
  /** Total annual tax with the bonus merged. */
  combinedTotal: number;
  best: "separate" | "combined";
  saving: number;
  separateRate: number;
}

export function compareBonus(input: TaxInput, bonus: number): BonusComparison {
  const base = monthlyWithholding(input);
  const salaryTax = annualTax(base.taxable);
  const separateBonusTax = bonusSeparateTax(bonus);
  const combinedTotal = annualTax(base.taxable + Math.max(0, bonus));
  const combinedBonusTax = r2(combinedTotal - salaryTax);
  const separateTotal = r2(salaryTax + separateBonusTax);
  const best = combinedTotal < separateTotal ? "combined" : "separate";
  return {
    bonus,
    salaryTax,
    separateBonusTax,
    separateTotal,
    combinedBonusTax,
    combinedTotal,
    best,
    saving: r2(Math.abs(separateTotal - combinedTotal)),
    separateRate: bonus > 0 ? bracketFor(BONUS_BRACKETS, bonus / 12).rate : 0,
  };
}

/**
 * "Bonus trap" ranges: just above each threshold, a larger separately-taxed bonus leaves you with
 * less (or the same) net money than the threshold itself. Returns [threshold, breakEven] pairs.
 */
export function bonusTrapRanges(): { from: number; to: number }[] {
  const out: { from: number; to: number }[] = [];
  for (let i = 0; i < BONUS_BRACKETS.length - 1; i++) {
    const lo = BONUS_BRACKETS[i];
    const hi = BONUS_BRACKETS[i + 1];
    const T = lo.upTo * 12;
    const netAtT = T * (1 - lo.rate) + lo.quick;
    const to = (netAtT - hi.quick) / (1 - hi.rate);
    out.push({ from: T, to: Math.round(to * 100) / 100 });
  }
  return out;
}

export function inTrap(bonus: number): { from: number; to: number } | null {
  return bonusTrapRanges().find((r) => bonus > r.from && bonus <= r.to) ?? null;
}
