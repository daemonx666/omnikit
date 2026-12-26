// Desktop integration: global shortcuts, floating windows and the main window.
// Everything is a no-op (or returns empty data) outside the desktop app.
import { Events } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import * as DesktopService from "../../../bindings/github.com/daemonx666/omnikit/internal/desktop/service";
import type { ShortcutStatus } from "../../../bindings/github.com/daemonx666/omnikit/internal/desktop/models";

export type { ShortcutStatus };

/** Actions that can have a global shortcut (mirrors settings.ShortcutActions in Go). */
export const SHORTCUT_ACTIONS = ["palette", "screenshot", "color-picker", "clipboard-history", "selection-translate", "ask-screen", "capture-inbox", "monitor", "workflows", "today"] as const;
export type ShortcutAction = (typeof SHORTCUT_ACTIONS)[number];

export async function shortcutStatus(): Promise<ShortcutStatus[]> {
  if (!isInApp()) return [];
  return (await DesktopService.DesktopShortcuts()) ?? [];
}

/** Listen for shortcut registration results (sent after each settings save). */
export function onShortcutStatus(cb: (s: ShortcutStatus[]) => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("shortcuts:status", (ev: { data: ShortcutStatus[] }) => cb(ev.data ?? []));
}

/** Run an action as if its global shortcut was pressed. */
export async function trigger(action: string): Promise<void> {
  if (isInApp()) await DesktopService.DesktopTrigger(action);
}

/** Bring the main window forward, optionally opening a route and handing text to a tool. */
export async function showMain(route = "", input?: { toolId: string; text: string }): Promise<void> {
  if (isInApp()) await DesktopService.DesktopShowMain(route, input?.toolId ?? "", input?.text ?? "");
}

/** Hide this floating window (pages under /float/<name>). */
export async function hideFloat(name: string): Promise<void> {
  if (isInApp()) await DesktopService.DesktopHideFloat(name);
}

/** Data last sent to a floating window (read it on mount; later shows arrive through onFloatShow). */
export async function floatData<T = unknown>(name: string): Promise<T | null> {
  if (!isInApp()) return null;
  return ((await DesktopService.DesktopFloatData(name)) as T) ?? null;
}

/** Called each time the floating window `name` is shown, with the data passed by Go. */
export function onFloatShow<T = unknown>(name: string, cb: (data: T | null) => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("float:show", (ev: { data: { name: string; data: T | null } }) => {
    if (ev.data?.name === name) cb(ev.data.data ?? null);
  });
}

/** Tray menu language. */
export function setDesktopLocale(locale: string): void {
  if (isInApp()) void DesktopService.DesktopSetLocale(locale).catch(() => {});
}

/** Route requests from Go (tray menu, floating palette) to the main window. */
export function onNavigate(cb: (route: string, input: { toolId: string; text: string } | null) => void): () => void {
  if (!isInApp()) return () => {};
  return Events.On("app:navigate", (ev: { data: { route: string; input?: { toolId: string; text: string } | null } }) =>
    cb(ev.data.route, ev.data.input ?? null),
  );
}

export { acceleratorFromEvent, formatAccelerator } from "./accelerator";
