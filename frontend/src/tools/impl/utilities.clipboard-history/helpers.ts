// Pure helpers for the clipboard history page and its floating picker.

export type AgoUnit = "now" | "minutes" | "hours" | "days" | "date";

/** How long ago `ms` was, as a unit and count (the page turns it into text). */
export function ago(ms: number, now: number): { unit: AgoUnit; n: number } {
  const s = Math.max(0, Math.floor((now - ms) / 1000));
  if (s < 45) return { unit: "now", n: 0 };
  if (s < 3600) return { unit: "minutes", n: Math.max(1, Math.round(s / 60)) };
  if (s < 86400) return { unit: "hours", n: Math.round(s / 3600) };
  if (s < 7 * 86400) return { unit: "days", n: Math.round(s / 86400) };
  return { unit: "date", n: 0 };
}

/** Move a selection by `delta`, wrapping around; -1 when the list is empty. */
export function moveIndex(cur: number, delta: number, len: number): number {
  if (len <= 0) return -1;
  if (cur < 0) return delta >= 0 ? 0 : len - 1;
  return (((cur + delta) % len) + len) % len;
}

/** 0-based index for Cmd+1…9 (macOS) or Ctrl+1…9 (elsewhere), else null. */
export function quickPickIndex(
  e: { key: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean },
  isMac: boolean,
): number | null {
  if (e.altKey || e.shiftKey) return null;
  if (isMac ? !e.metaKey || e.ctrlKey : !e.ctrlKey || e.metaKey) return null;
  return /^[1-9]$/.test(e.key) ? Number(e.key) - 1 : null;
}

/** Clamp a typed number into [min, max]; falls back to `fallback` for NaN. */
export function clampInt(v: unknown, min: number, max: number, fallback: number): number {
  const n = Math.round(Number(v));
  if (!Number.isFinite(n)) return fallback;
  return Math.min(max, Math.max(min, n));
}

/** Last path segment, for both / and \ separators. */
export function fileName(p: string): string {
  const parts = p.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] ?? p;
}

/** Cut a long text for display, reporting whether it was cut. */
export function clipDisplay(s: string, max: number): { text: string; cut: boolean } {
  if (s.length <= max) return { text: s, cut: false };
  return { text: s.slice(0, max), cut: true };
}
