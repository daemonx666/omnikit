// Small pure helpers for the SQL tool.

export const HISTORY_MAX = 30;

/** Put `query` at the front of the history, without duplicates, at most `max` entries. */
export function pushHistory(list: string[], query: string, max = HISTORY_MAX): string[] {
  const q = query.trim();
  if (!q) return list;
  return [q, ...list.filter((x) => x !== q)].slice(0, max);
}

export function quoteIdent(name: string): string {
  return `"${name.replace(/"/g, '""')}"`;
}

export function defaultSelect(table: string): string {
  return `SELECT * FROM ${quoteIdent(table)} LIMIT 100;`;
}

/** The part of the editor to run: the selection when there is one, else everything. */
export function textToRun(text: string, selStart: number, selEnd: number): string {
  const sel = selEnd > selStart ? text.slice(selStart, selEnd) : "";
  return (sel.trim() ? sel : text).trim();
}

export interface PageInfo {
  from: number;
  to: number;
  pages: number;
}

export function pageInfo(page: number, size: number, total: number): PageInfo {
  const pages = Math.max(1, Math.ceil(total / size));
  const p = Math.min(Math.max(0, page), pages - 1);
  return { from: total === 0 ? 0 : p * size + 1, to: Math.min(total, (p + 1) * size), pages };
}

/** One-line single-sheet label for a single-line first statement, used in the history list. */
export function oneLine(q: string, max = 80): string {
  const s = q.replace(/\s+/g, " ").trim();
  return s.length > max ? s.slice(0, max - 1) + "…" : s;
}

/** Display text for a result cell. null → "", numbers as-is. */
export function cellText(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "string") return v;
  return String(v);
}
