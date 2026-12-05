/**
 * Mortgage calculator: 等额本息 (equal installment) and 等额本金 (equal principal),
 * commercial / 公积金 / combined loans, one-time prepayment.
 *
 * Money is rounded to cents each month the way banks do: the monthly interest is rounded,
 * and the last instalment absorbs the remainder so the balance ends at exactly 0.
 */

export type Method = "installment" | "principal";
export type LoanType = "commercial" | "fund" | "combined";
export type PrepayMode = "shorten" | "lower";

export interface Row {
  month: number;
  payment: number;
  principal: number;
  interest: number;
  /** Extra one-time prepayment made right after this month's instalment. */
  prepaid: number;
  balance: number;
}

export interface Summary {
  firstPayment: number;
  lastPayment: number;
  totalInterest: number;
  /** Instalments plus any prepayment. */
  totalPaid: number;
  months: number;
}

export interface Part {
  /** Loan amount in yuan. */
  amount: number;
  /** Annual rate in percent. */
  rate: number;
}

export interface Prepay {
  /** Prepay right after this month's instalment (1-based). */
  month: number;
  amount: number;
  mode: PrepayMode;
}

export const r2 = (x: number) => Math.round((x + Number.EPSILON) * 100) / 100;

export function monthlyPayment(principal: number, annualRatePct: number, months: number): number {
  const r = annualRatePct / 1200;
  if (months <= 0) return 0;
  if (r === 0) return principal / months;
  const f = Math.pow(1 + r, months);
  return (principal * r * f) / (f - 1);
}

export function rateFromLpr(lprPct: number, basisPoints: number): number {
  return Math.round((lprPct + basisPoints / 100) * 10000) / 10000;
}

/** Amortisation schedule of one loan. */
export function schedule(part: Part, months: number, method: Method, prepay?: Prepay): Row[] {
  const rate = part.rate / 1200;
  const rows: Row[] = [];
  if (part.amount <= 0 || months <= 0) return rows;
  let balance = r2(part.amount);
  let pmt = method === "installment" ? r2(monthlyPayment(balance, part.rate, months)) : 0;
  let principalPer = balance / months;
  let endMonth = months; // month on which the loan must be cleared (unbounded after "shorten")
  for (let month = 1; month <= 1200 && balance > 0.004; month++) {
    const interest = r2(balance * rate);
    let principal: number;
    if (method === "installment") {
      principal = r2(pmt - interest);
      if (month >= endMonth || principal >= balance) principal = balance;
    } else {
      principal = month >= endMonth ? balance : Math.min(r2(principalPer), balance);
    }
    const payment = r2(principal + interest);
    balance = r2(balance - principal);
    let prepaid = 0;
    if (prepay && prepay.month === month && prepay.amount > 0 && balance > 0) {
      prepaid = Math.min(r2(prepay.amount), balance);
      balance = r2(balance - prepaid);
      if (balance > 0.004) {
        const remaining = months - month;
        if (prepay.mode === "lower") {
          if (method === "installment") pmt = r2(monthlyPayment(balance, part.rate, remaining));
          else principalPer = balance / remaining;
        } else {
          endMonth = Infinity;
        }
      }
    }
    rows.push({ month, payment, principal, interest, prepaid, balance });
  }
  return rows;
}

export function summarize(rows: Row[]): Summary {
  let totalInterest = 0;
  let totalPaid = 0;
  for (const r of rows) {
    totalInterest += r.interest;
    totalPaid += r.payment + r.prepaid;
  }
  return {
    firstPayment: rows[0]?.payment ?? 0,
    lastPayment: rows[rows.length - 1]?.payment ?? 0,
    totalInterest: r2(totalInterest),
    totalPaid: r2(totalPaid),
    months: rows.length,
  };
}

/** Add two schedules month by month (combined loan). */
export function mergeSchedules(a: Row[], b: Row[]): Row[] {
  const n = Math.max(a.length, b.length);
  const out: Row[] = [];
  for (let i = 0; i < n; i++) {
    const x = a[i];
    const y = b[i];
    out.push({
      month: i + 1,
      payment: r2((x?.payment ?? 0) + (y?.payment ?? 0)),
      principal: r2((x?.principal ?? 0) + (y?.principal ?? 0)),
      interest: r2((x?.interest ?? 0) + (y?.interest ?? 0)),
      prepaid: r2((x?.prepaid ?? 0) + (y?.prepaid ?? 0)),
      balance: r2((x?.balance ?? 0) + (y?.balance ?? 0)),
    });
  }
  return out;
}

export interface MortgageInput {
  type: LoanType;
  method: Method;
  years: number;
  commercial: Part;
  fund: Part;
  prepay?: Prepay | null;
}

export type MortgageError = "amount" | "years" | "rate" | "prepayMonth" | "prepayAmount";

export interface MortgageResult {
  rows: Row[];
  summary: Summary;
  /** Same loan without the prepayment, for comparison. */
  baseline: Summary | null;
  months: number;
}

export type MortgageOutcome = { ok: true; result: MortgageResult } | { ok: false; error: MortgageError };

function parts(input: MortgageInput): Part[] {
  if (input.type === "commercial") return [input.commercial];
  if (input.type === "fund") return [input.fund];
  return [input.commercial, input.fund];
}

function build(input: MortgageInput, prepay?: Prepay | null): Row[] {
  const months = Math.round(input.years * 12);
  const ps = parts(input);
  if (!prepay || prepay.amount <= 0) {
    return ps.map((p) => schedule(p, months, input.method)).reduce((a, b) => mergeSchedules(a, b));
  }
  // Prepayment goes to the commercial loan first (higher rate), then the fund loan.
  const base = ps.map((p) => schedule(p, months, input.method));
  let left = prepay.amount;
  const out = ps.map((p, i) => {
    const bal = base[i][prepay.month - 1]?.balance ?? 0;
    const share = Math.min(left, bal);
    left -= share;
    return schedule(p, months, input.method, share > 0 ? { ...prepay, amount: share } : undefined);
  });
  return out.reduce((a, b) => mergeSchedules(a, b));
}

export function computeMortgage(input: MortgageInput): MortgageOutcome {
  const months = Math.round(input.years * 12);
  if (!(input.years >= 1 && input.years <= 40) || !Number.isFinite(input.years)) return { ok: false, error: "years" };
  const ps = parts(input);
  if (ps.some((p) => !(p.amount >= 0) || !Number.isFinite(p.amount)) || ps.every((p) => p.amount <= 0)) {
    return { ok: false, error: "amount" };
  }
  if (ps.some((p) => !(p.rate >= 0 && p.rate <= 30))) return { ok: false, error: "rate" };
  const active = ps.filter((p) => p.amount > 0);
  const norm: MortgageInput = { ...input };
  if (active.length < ps.length) {
    // Combined loan with one part empty behaves like a single loan.
    norm.commercial = ps[0].amount > 0 ? ps[0] : { amount: 0, rate: 0 };
    norm.fund = ps[1]?.amount > 0 ? ps[1] : { amount: 0, rate: 0 };
  }
  const pp = input.prepay ?? null;
  if (pp) {
    if (!Number.isInteger(pp.month) || pp.month < 1 || pp.month >= months) return { ok: false, error: "prepayMonth" };
    if (!(pp.amount >= 0) || !Number.isFinite(pp.amount)) return { ok: false, error: "prepayAmount" };
  }
  const baseRows = build(norm);
  const rows = pp && pp.amount > 0 ? build(norm, pp) : baseRows;
  return {
    ok: true,
    result: {
      rows,
      summary: summarize(rows),
      baseline: pp && pp.amount > 0 ? summarize(baseRows) : null,
      months,
    },
  };
}

/** CSV with a BOM so Excel opens Chinese headers correctly. */
export function toCsv(rows: Row[], headers: [string, string, string, string, string, string]): string {
  const lines = [headers.join(",")];
  for (const r of rows) {
    lines.push([r.month, r.payment.toFixed(2), r.principal.toFixed(2), r.interest.toFixed(2), r.prepaid.toFixed(2), r.balance.toFixed(2)].join(","));
  }
  return "﻿" + lines.join("\r\n") + "\r\n";
}
