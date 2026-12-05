// Pure helpers for the invoice results table: money in integer cents, duplicate detection, TSV for the clipboard.

export interface Invoice {
  file: string;
  source: string;
  type: string;
  code: string;
  number: string;
  date: string;
  checkCode: string;
  buyerName: string;
  buyerTaxId: string;
  sellerName: string;
  sellerTaxId: string;
  amount: string;
  tax: string;
  total: string;
  warnings: string[];
}

/** "1,234.50" → 123450. Empty / invalid → 0. */
export function toCents(s: string): number {
  const v = (s ?? "").replace(/[,¥￥\s]/g, "");
  if (!/^-?\d+(\.\d{1,2})?$/.test(v)) return 0;
  const neg = v.startsWith("-");
  const [int, frac = ""] = v.replace("-", "").split(".");
  const cents = Number(int) * 100 + Number(frac.padEnd(2, "0"));
  return neg ? -cents : cents;
}

export function formatCents(c: number, locale = "en"): string {
  return (c / 100).toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

export function sumCents(items: Invoice[], field: "amount" | "tax" | "total"): number {
  return items.reduce((s, x) => s + toCents(x[field]), 0);
}

/** Two invoices are the same when code + number match (the number alone for 20-digit e-invoices). */
export function invoiceKey(x: Invoice): string {
  return x.number ? `${x.code}|${x.number}` : "";
}

/** Indexes of invoices whose key appears more than once. */
export function duplicateIndexes(items: Invoice[]): Set<number> {
  const seen = new Map<string, number[]>();
  items.forEach((x, i) => {
    const k = invoiceKey(x);
    if (!k) return;
    seen.set(k, [...(seen.get(k) ?? []), i]);
  });
  const out = new Set<number>();
  for (const idx of seen.values()) if (idx.length > 1) idx.forEach((i) => out.add(i));
  return out;
}

export const COLUMNS = ["file", "type", "code", "number", "date", "checkCode", "buyerName", "buyerTaxId", "sellerName", "sellerTaxId", "amount", "tax", "total"] as const;

/** Tab-separated text (header + rows + totals) for pasting into a spreadsheet. */
export function toTsv(items: Invoice[], headers: string[], totalLabel: string): string {
  const clean = (s: string) => (s ?? "").replace(/[\t\r\n]+/g, " ");
  const lines = [headers.map(clean).join("\t")];
  for (const x of items) lines.push(COLUMNS.map((c) => clean(x[c] as string)).join("\t"));
  const total = Array(13).fill("");
  total[0] = totalLabel;
  total[10] = (sumCents(items, "amount") / 100).toFixed(2);
  total[11] = (sumCents(items, "tax") / 100).toFixed(2);
  total[12] = (sumCents(items, "total") / 100).toFixed(2);
  lines.push(total.join("\t"));
  return lines.join("\n") + "\n";
}
