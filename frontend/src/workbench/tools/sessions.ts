import type { WorkingDocument } from "./workingDocument";
// Only local editors that do not own long-running media, account, or network sessions.
const retainable = new Set([
  "text.diff",
  "dev.json-format",
  "dev.json-convert",
  "dev.cron",
  "dev.cidr",
  "dev.escape",
  "dev.url",
  "dev.sql-format",
  "dev.xml-format",
  "dev.code-format",
  "dev.log-viewer",
  "data.json-query",
  "data.table-diff",
  "file.folder-diff",
  "text.list-compare",
  "data.clean",
  "text.batch",
]);
export const canRetain = (id: string) => retainable.has(id);
export const sessionLimit = 5;
export interface Editor extends WorkingDocument {
  id: string;
  key: number;
}
export function selectEditor(kept: Editor[], id: string, slot: string, incoming: boolean): Editor | undefined {
  if (incoming) return;
  return kept.find((item) => item.id === id && String(item.key) === slot) ?? kept.find((item) => item.id === id);
}

export const undoWindowMs = 15_000;
export type LeavePlan = "release" | "keep" | "ask";
export function leavePlan(item: Editor | undefined, retained: Editor[], automatic: boolean): LeavePlan {
  if (!item || !automatic || !canRetain(item.id) || retained.includes(item)) return "release";
  const active = item.hasWork ? item.hasWork() : !!(item.edited || item.incoming);
  if (!active) return "release";
  return retained.length >= sessionLimit ? "ask" : "keep";
}
export function restoreEditor(kept: Editor[], item: Editor, index: number) {
  if (kept.length >= sessionLimit || kept.includes(item)) return kept;
  const result = kept.slice();
  result.splice(Math.max(0, Math.min(index, result.length)), 0, item);
  return result;
}
