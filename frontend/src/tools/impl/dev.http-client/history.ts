// Stored document: history (last 50 requests), variables and the request being edited.
// Saved with secureSave("http-client", …) because headers and variables may hold tokens.
import { emptyRequest, type RequestModel } from "./request";
import type { VarRow } from "./vars";

export const HISTORY_MAX = 50;

export interface HistoryItem {
  id: string;
  at: number;
  /** Status code, 0 when the request failed. */
  status: number;
  ms: number;
  request: RequestModel;
}

export interface Doc {
  version: 1;
  history: HistoryItem[];
  vars: VarRow[];
  current: RequestModel;
}

export function emptyDoc(): Doc {
  return { version: 1, history: [], vars: [], current: emptyRequest() };
}

/** Put the newest first; an identical request (same method, URL and body) replaces its older entry. Keeps at most `max`. */
export function pushHistory(list: HistoryItem[], item: HistoryItem, max = HISTORY_MAX): HistoryItem[] {
  const key = (h: HistoryItem) => JSON.stringify([h.request.method, h.request.url, h.request.params, h.request.headers, h.request.body, h.request.auth]);
  const k = key(item);
  return [item, ...list.filter((h) => key(h) !== k)].slice(0, max);
}

/** Merge a stored request into a complete one, so older or damaged documents never break the editor. */
export function normalizeRequest(x: unknown): RequestModel {
  const base = emptyRequest();
  if (!x || typeof x !== "object") return base;
  const o = x as Partial<RequestModel>;
  const rows = <T>(v: unknown, fallback: T[]): T[] => (Array.isArray(v) ? (v as T[]) : fallback);
  return {
    ...base,
    ...o,
    params: rows(o.params, []),
    headers: rows(o.headers, []),
    auth: { ...base.auth, ...(o.auth ?? {}) },
    body: { ...base.body, ...(o.body ?? {}), form: rows(o.body?.form, []), parts: rows(o.body?.parts, []) },
  };
}

export function parseDoc(raw: string): Doc {
  const d = emptyDoc();
  if (!raw) return d;
  try {
    const x = JSON.parse(raw) as Partial<Doc>;
    d.history = (Array.isArray(x.history) ? x.history : []).slice(0, HISTORY_MAX).map((h) => ({ ...h, request: normalizeRequest(h.request) }));
    d.vars = Array.isArray(x.vars) ? x.vars : [];
    d.current = normalizeRequest(x.current);
  } catch {
    /* damaged: start empty */
  }
  return d;
}

export function serializeDoc(d: Doc): string {
  return JSON.stringify(d);
}
