// Local file helpers for file tools. All of these need the desktop app (Go);
// in browser-only dev they degrade gracefully (see isInApp()).
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import * as FileService from "../../../bindings/github.com/daemonx666/omnikit/internal/filesvc/service";
import type { FileInfo } from "../../../bindings/github.com/daemonx666/omnikit/internal/filesvc/models";

export type { FileInfo };

export interface PickOptions {
  /** Extensions without dots, e.g. ["jpg", "png"]. Empty = any file. */
  exts?: string[];
  /** Label for the file type filter, e.g. "Images". */
  filterName?: string;
  multiple?: boolean;
  title?: string;
}

/** Native open dialog. Returns absolute paths, [] if cancelled. */
export async function pickFiles(opts: PickOptions = {}): Promise<string[]> {
  if (!isInApp()) return [];
  const filters = opts.exts?.length ? [{ name: opts.filterName ?? opts.exts.join(", ").toUpperCase(), exts: opts.exts }] : [];
  return (await FileService.OpenFiles({ title: opts.title ?? "", filters, multiple: opts.multiple ?? true })) ?? [];
}

/** Native folder picker. Returns "" if cancelled. */
export async function pickFolder(title = ""): Promise<string> {
  if (!isInApp()) return "";
  return (await FileService.SelectFolder(title)) ?? "";
}

/** Ask for a save location without writing (the Go tool writes the file). "" if cancelled. */
export async function pickSavePath(defaultName: string): Promise<string> {
  if (!isInApp()) return "";
  return (await FileService.SavePath(defaultName)) ?? "";
}

/**
 * Turn dropped / picked paths into files: walks folders (recursive by default),
 * skips hidden files, keeps only `exts` when given. With keepDirs, folders are returned as items.
 */
export async function expandPaths(paths: string[], exts: string[] = [], opts: { recursive?: boolean; keepDirs?: boolean } = {}): Promise<FileInfo[]> {
  if (!paths.length || !isInApp()) return [];
  return (await FileService.Expand(paths, exts, opts.recursive ?? true, opts.keepDirs ?? false)) ?? [];
}

export async function statFile(path: string): Promise<FileInfo> {
  return FileService.Stat(path);
}

/** Small JPEG data URL for an image file, or "" if it can't be decoded. */
export async function thumbnail(path: string, size = 96): Promise<string> {
  if (!isInApp()) return "";
  try {
    return await FileService.Thumbnail(path, size);
  } catch {
    return "";
  }
}

/** Show the file selected in Finder / Explorer. */
export function reveal(path: string) {
  if (isInApp() && path) void FileService.Reveal(path);
}

/** Open the file with its default app. */
export function openPath(path: string) {
  if (isInApp() && path) void FileService.Open(path);
}

/** Read a local file into memory (for editor tools working in the WebView). Default limit 200 MB. */
export async function readFileBytes(path: string, maxBytes = 0): Promise<Uint8Array> {
  const b64 = await FileService.ReadFile(path, maxBytes);
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

/** Move files to the Trash / Recycle Bin. Returns failures by path. */
export async function trashFiles(paths: string[]): Promise<Record<string, string>> {
  return ((await FileService.Trash(paths)) ?? {}) as Record<string, string>;
}

export interface DropPayload {
  paths: string[];
  /** id of the element with data-file-drop-target that got the drop ("" if none). */
  target: string;
}

/**
 * Listen for files dropped on the window. Give your drop zone
 * `data-file-drop-target` and an `id`, then filter on payload.target.
 * Returns an unsubscribe function (call it in onUnmounted).
 */
export function onFilesDropped(cb: (p: DropPayload) => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("files:dropped", (ev: { data: DropPayload }) => cb(ev.data));
}

/** "1.2 MB" style sizes (1024-based, the way Finder and Explorer differ, we pick KB = 1024). */
export function formatBytes(n: number, locale = "en"): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  const digits = i === 0 ? 0 : v < 10 ? 2 : v < 100 ? 1 : 0;
  return `${v.toLocaleString(locale, { maximumFractionDigits: digits, minimumFractionDigits: 0 })} ${units[i]}`;
}

/** File name from a path, on either OS. */
export function baseName(path: string): string {
  return path.split(/[\\/]/).pop() ?? path;
}
