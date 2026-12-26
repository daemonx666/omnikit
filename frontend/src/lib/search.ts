import { pinyin } from "pinyin-pro";
import type { Locale, ToolManifest } from "../tools/types";

/** Precomputed lowercase search strings for one tool. */
export interface SearchEntry {
  tool: ToolManifest;
  names: string[]; // zh name, en name
  words: string[]; // en words, keywords
  pinyinFull: string; // "jsongeshihua"
  pinyinInitials: string; // "jsongsh"
}

const norm = (s: string) =>
  s
    .normalize("NFKC")
    .toLowerCase()
    .replace(/[\s_.-]+/g, "");

function pinyinOf(zh: string): { full: string; initials: string } {
  const opts = { toneType: "none", type: "array", nonZh: "consecutive" } as const;
  const full = pinyin(zh, opts) as string[];
  const initials = pinyin(zh, { ...opts, pattern: "first" }) as string[];
  // Non-Chinese runs (e.g. "JSON") come back whole in both forms, so "jsongsh" works.
  return { full: norm(full.join("")), initials: norm(initials.join("")) };
}

export function buildIndex(tools: ToolManifest[]): SearchEntry[] {
  return tools.map((tool) => {
    const { full, initials } = pinyinOf(tool.name["zh-CN"]);
    const words = [
      ...tool.name.en.toLowerCase().split(/[^a-z0-9]+/),
      ...(tool.keywords ?? []).map(norm),
      norm(tool.id),
    ].filter(Boolean);
    return {
      tool,
      names: [norm(tool.name["zh-CN"]), norm(tool.name.en)],
      words,
      pinyinFull: full,
      pinyinInitials: initials,
    };
  });
}

/** Score one entry for a query; 0 means no match. */
export function score(e: SearchEntry, rawQuery: string): number {
  const q = norm(rawQuery);
  if (!q) return 0;
  let best = 0;
  const bump = (v: number) => {
    if (v > best) best = v;
  };
  for (const n of e.names) {
    if (n === q) bump(100);
    else if (n.startsWith(q)) bump(80);
    else if (n.includes(q)) bump(50);
  }
  for (const w of e.words) {
    if (w === q) bump(70);
    else if (w.startsWith(q)) bump(60);
  }
  if (q.length >= 2) {
    if (e.pinyinFull === q || e.pinyinInitials === q) bump(75);
    else if (e.pinyinFull.startsWith(q) || e.pinyinInitials.startsWith(q)) bump(55);
    else if (e.pinyinInitials.includes(q) || e.pinyinFull.includes(q)) bump(35);
  }
  // Match reordered and bilingual terms, e.g. "diff JSON" or "csv 对账".
  if (!best) {
    const terms = rawQuery
      .trim()
      .split(/[\s_.-]+/)
      .filter(Boolean);
    if (terms.length > 1 && terms.length <= 8 && terms.every((term) => score(e, term) > 0)) bump(45);
  }
  return best;
}

export interface SearchOptions {
  recent?: string[];
  limit?: number;
}

/** Rank tools for a query. Recently used tools get a small boost. */
export function search(index: SearchEntry[], query: string, opts: SearchOptions = {}): ToolManifest[] {
  const recent = opts.recent ?? [];
  return index
    .map((e) => {
      const s = score(e, query);
      const r = recent.indexOf(e.tool.id);
      return { e, s: s && (r >= 0 ? s + 10 - Math.min(r, 9) : s) };
    })
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s)
    .slice(0, opts.limit ?? 30)
    .map((x) => x.e.tool);
}

/** The name in the current UI language, and the other one as a subtitle. */
export function toolName(t: ToolManifest, locale: Locale) {
  return { primary: t.name[locale], secondary: t.name[locale === "en" ? "zh-CN" : "en"] };
}

export interface LatestSearchOptions<T> {
  delay: number;
  search: (query: string) => Promise<T>;
  result: (value: T, query: string) => void;
  pending?: (value: boolean) => void;
  error?: (error: unknown, query: string) => void;
}

/** Debounced, single-flight search. In-flight work may finish, but only the latest
 * query can publish; superseded queued queries never reach the backend. Providers
 * own independent instances so a slow source cannot block local results.
 */
export function createLatestSearch<T>(options: LatestSearchOptions<T>) {
  let revision = 0,
    running = false,
    disposed = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let queued: { query: string; revision: number; ready: boolean } | undefined;
  async function drain() {
    if (disposed || running || !queued?.ready) return;
    const request = queued;
    queued = undefined;
    running = true;
    try {
      const value = await options.search(request.query);
      if (!disposed && request.revision === revision) options.result(value, request.query);
    } catch (error) {
      if (!disposed && request.revision === revision) options.error?.(error, request.query);
    } finally {
      running = false;
      if (!disposed && request.revision === revision) options.pending?.(false);
      void drain();
    }
  }
  return {
    update(query: string) {
      if (disposed) return;
      clearTimeout(timer);
      const current = ++revision;
      queued = undefined;
      const term = query.trim();
      options.pending?.(!!term);
      if (!term) return;
      queued = { query: term, revision: current, ready: false };
      timer = setTimeout(
        () => {
          if (disposed || queued?.revision !== current) return;
          queued.ready = true;
          void drain();
        },
        Math.max(0, options.delay),
      );
    },
    dispose() {
      disposed = true;
      revision++;
      queued = undefined;
      clearTimeout(timer);
    },
  };
}

/** Preserve already visible result order as another provider fills in details. */
export function stableSearchResults<T extends { id: string }>(
  previous: readonly string[],
  incoming: readonly T[],
  limit = 10,
): T[] {
  if (limit < 1) return [];
  const remaining = new Map(incoming.map((value) => [value.id, value]));
  const result: T[] = [];
  for (const id of previous) {
    const value = remaining.get(id);
    if (value) {
      result.push(value);
      remaining.delete(id);
    }
    if (result.length >= limit) return result;
  }
  for (const value of remaining.values()) {
    result.push(value);
    if (result.length >= limit) break;
  }
  return result;
}
