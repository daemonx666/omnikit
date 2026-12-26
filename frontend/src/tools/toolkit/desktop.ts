// Desktop integration: global shortcuts, floating windows and the main window.
// Everything is a no-op (or returns empty data) outside the desktop app.
import { Events } from "@wailsio/runtime";
import { effectScope, reactive, watch } from "vue";
import { isInApp, settings, settingsError } from "../../stores/settings";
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

/** Compare aliases and modifier order as they resolve on the current platform. */
export function shortcutSignature(accelerator: string): string {
  const parts = accelerator.trim().split("+").map((part) => part.trim().toLowerCase());
  if (!parts.length || !parts[parts.length - 1]) return "";
  const mac = typeof navigator !== "undefined" && /Mac/.test(navigator.userAgent);
  const keyAliases: Record<string, string> = { arrowup: "up", arrowdown: "down", arrowleft: "left", arrowright: "right", spacebar: "space", esc: "escape", return: "enter" };
  const rawKey = parts.pop()!;
  const key = keyAliases[rawKey] ?? rawKey;
  const aliases: Record<string, string> = {
    cmdorctrl: mac ? "meta" : "ctrl", commandorcontrol: mac ? "meta" : "ctrl",
    command: mac ? "meta" : "ctrl", cmd: mac ? "meta" : "ctrl", meta: "meta", super: "meta",
    control: "ctrl", ctrl: "ctrl", optionoralt: "alt", option: "alt", alt: "alt", shift: "shift",
  };
  const mods = [...new Set(parts.map((part) => aliases[part] ?? part))].sort();
  return [...mods, key].join("+");
}

/** Check every configured action, including tool and workflow bindings. */
export function findShortcutConflict(bindings: Record<string, string | undefined>, action: string, accelerator: string): string | undefined {
  const wanted = shortcutSignature(accelerator);
  if (!wanted) return;
  return Object.entries(bindings).find(([id, value]) => id !== action && !!value && shortcutSignature(value) === wanted)?.[0];
}

export type ShortcutFeedback = {
  kind: "pending" | "restoring" | "active" | "failed" | "preview" | "unknown";
  reason?: string;
  failureStage?: "save" | "registration";
  restoreReason?: string;
  restored?: boolean;
  retry?: string;
};
/** Interpret only a status for the requested accelerator; older responses are not success. */
export function resolveShortcutRegistration(expected: string, status: ShortcutStatus | undefined, dynamic: boolean):
  { kind: "waiting" | "active" | "failed"; reason?: string } {
  if (!status) return !expected && dynamic ? { kind: "active" } : { kind: "waiting" };
  if (status.accelerator !== expected) return { kind: "waiting" };
  if (status.error || !status.available) return { kind: "failed", reason: status.error || "unavailable" };
  if (expected ? status.registered : !status.registered) return { kind: "active" };
  return { kind: "waiting" };
}

type ShortcutAttempt = {
  candidate: string;
  previous: string;
  hadPrevious: boolean;
  expected: string;
  phase: "apply" | "restore";
  reason?: string;
  failureStage?: "save" | "registration";
  saved: boolean;
  token: number;
};

type ShortcutBindingController = {
  feedback: Record<string, ShortcutFeedback>;
  setShortcut: (action: string, accelerator: string) => string | undefined;
  statusFor: (action: string) => ShortcutFeedback | undefined;
};
let shortcutController: ShortcutBindingController | undefined;

/** Track settings persistence separately from the OS registration result. */
export function useShortcutBindings(): ShortcutBindingController {
  if (shortcutController) return shortcutController;
  const statuses = reactive<Record<string, ShortcutStatus>>({});
  const feedback = reactive<Record<string, ShortcutFeedback>>({});
  const feedbackValue = new Map<string, string>();
  const attempts = new Map<string, ShortcutAttempt>();
  const timers = new Map<string, ReturnType<typeof setTimeout>>();
  let sequence = 0;
  let querySequence = 0;

  function assign(action: string, value: string, exists = true) {
    const next = { ...(settings.shortcuts ?? {}) };
    if (exists) next[action] = value;
    else delete next[action];
    settings.shortcuts = next;
  }
  function finish(action: string, next: ShortcutFeedback) {
    clearTimeout(timers.get(action));
    timers.delete(action);
    attempts.delete(action);
    feedback[action] = next;
    feedbackValue.set(action, settings.shortcuts?.[action] ?? "");
  }
  function armTimeout(action: string, token: number) {
    clearTimeout(timers.get(action));
    timers.set(action, setTimeout(() => {
      const attempt = attempts.get(action);
      if (!attempt || attempt.token !== token) return;
      finish(action, { kind: "unknown", reason: settingsError.value ?? "", retry: attempt.expected });
    }, 8000));
  }
  function conflictFor(action: string, accelerator: string) {
    const configured = findShortcutConflict(settings.shortcuts ?? {}, action, accelerator);
    if (configured) return configured;
    const actual = Object.fromEntries(Object.entries(statuses).map(([id, status]) => [id, status.accelerator]));
    const registered = findShortcutConflict(actual, action, accelerator);
    if (registered) return registered;
    const wanted = shortcutSignature(accelerator);
    if (!wanted) return;
    for (const [id, pending] of attempts) {
      if (id !== action && pending.previous && shortcutSignature(pending.previous) === wanted) return id;
    }
  }
  function failed(action: string, attempt: ShortcutAttempt, reason: string, stage: "save" | "registration" = "registration") {
    if (attempt.phase === "restore") {
      finish(action, { kind: "failed", reason: attempt.reason, failureStage: attempt.failureStage, restored: false, restoreReason: reason, retry: attempt.previous });
      return;
    }
    if (attempt.previous === attempt.candidate) {
      finish(action, { kind: "failed", reason, failureStage: stage, retry: attempt.candidate });
      return;
    }
    // Preserve other bindings and never overwrite a newer change from another window.
    if ((settings.shortcuts?.[action] ?? "") !== attempt.candidate) {
      finish(action, { kind: "unknown", reason, retry: attempt.candidate });
      return;
    }
    const conflict = conflictFor(action, attempt.previous);
    if (conflict) {
      finish(action, { kind: "failed", reason, failureStage: stage, restored: false, restoreReason: "conflict:" + conflict, retry: attempt.candidate });
      return;
    }
    attempt.phase = "restore";
    attempt.reason = reason;
    attempt.failureStage = stage;
    attempt.expected = attempt.previous;
    attempt.saved = false;
    feedback[action] = { kind: "restoring", reason, failureStage: stage };
    feedbackValue.set(action, attempt.previous);
    armTimeout(action, attempt.token);
    assign(action, attempt.previous, attempt.hadPrevious);
  }
  async function refresh() {
    const mine = ++querySequence;
    try {
      const list = await shortcutStatus();
      if (mine !== querySequence) return;
      for (const key of Object.keys(statuses)) delete statuses[key];
      for (const status of list) statuses[status.action] = status;
      for (const [action, attempt] of attempts) {
        if (!attempt.saved || (settings.shortcuts?.[action] ?? "") !== attempt.expected) continue;
        const result = resolveShortcutRegistration(
          attempt.expected, statuses[action], action.startsWith("tool:") || action.startsWith("flow:"),
        );
        if (result.kind === "failed") {
          failed(action, attempt, result.reason || "unavailable");
        } else if (result.kind === "active") {
          if (attempt.phase === "restore")
            finish(action, { kind: "failed", reason: attempt.reason, failureStage: attempt.failureStage, restored: true, retry: attempt.candidate });
          else finish(action, { kind: "active" });
        }
      }
    } catch (error) {
      if (mine === querySequence) {
        for (const [action, attempt] of attempts) {
          if (attempt.saved) finish(action, { kind: "unknown", reason: String(error), retry: attempt.expected });
        }
      }
    }
  }
  function setShortcut(action: string, accelerator: string): string | undefined {
    const conflict = conflictFor(action, accelerator);
    if (conflict) return conflict;
    if (attempts.has(action)) return;
    const previous = settings.shortcuts?.[action] ?? "";
    const hadPrevious = Object.prototype.hasOwnProperty.call(settings.shortcuts ?? {}, action);
    if (!isInApp()) {
      assign(action, accelerator);
      feedback[action] = { kind: "preview" };
      feedbackValue.set(action, accelerator);
      return;
    }
    const attempt: ShortcutAttempt = { candidate: accelerator, previous, hadPrevious, expected: accelerator, phase: "apply", saved: false, token: ++sequence };
    attempts.set(action, attempt);
    feedback[action] = { kind: "pending" };
    feedbackValue.set(action, accelerator);
    armTimeout(action, attempt.token);
    // Replacing the map even for the same value triggers the existing debounced save and retry.
    assign(action, accelerator);
  }
  function statusFor(action: string): ShortcutFeedback | undefined {
    const accelerator = settings.shortcuts?.[action] ?? "";
    if (feedback[action] && feedbackValue.get(action) === accelerator &&
        (feedback[action].kind !== "active" || !accelerator)) return feedback[action];
    if (!accelerator) return statuses[action]?.available === false ? { kind: "failed", reason: "unavailable" } : undefined;
    if (!isInApp()) return { kind: "preview" };
    const status = statuses[action];
    if (!status || status.accelerator !== accelerator) return { kind: "unknown", retry: accelerator };
    if (status.error || !status.available) return { kind: "failed", reason: status.error || "unavailable", retry: accelerator };
    return status.registered ? { kind: "active" } : { kind: "unknown", retry: accelerator };
  }
  if (isInApp()) {
    onShortcutStatus(() => void refresh());
    Events.On("settings:changed", (ev: { data: { shortcuts?: Record<string, string> } }) => {
      for (const [action, attempt] of attempts) {
        if ((ev.data?.shortcuts?.[action] ?? "") === attempt.expected) attempt.saved = true;
      }
      void refresh();
    });
    void refresh();
  }
  // This controller lives for the window lifetime, including after a menu closes.
  effectScope(true).run(() => watch(settingsError, (error) => {
    if (!error) return;
    for (const [action, attempt] of attempts) failed(action, attempt, error, "save");
  }));
  shortcutController = { feedback, setShortcut, statusFor };
  return shortcutController;
}

export function shortcutFeedbackText(state: ShortcutFeedback | undefined, chinese: boolean, bound: boolean): string {
  if (!state) return "";
  const t = (zh: string, en: string) => chinese ? zh : en;
  const reason = state.reason === "unavailable" ? t("功能不可用", "Action unavailable") : state.reason || "";
  const restoreReason = state.restoreReason?.startsWith("conflict:")
    ? t("已被其他操作使用：", "Already used by another action: ") + state.restoreReason.slice(9)
    : state.restoreReason || "";
  switch (state.kind) {
    case "pending": return t("正在保存并注册…", "Saving and registering…");
    case "restoring": return state.failureStage === "save"
      ? t("保存失败，正在恢复原快捷键…", "Saving failed; restoring the previous shortcut…")
      : t("注册失败，正在恢复原快捷键…", "Registration failed; restoring the previous shortcut…");
    case "active": return bound ? t("快捷键已生效", "Shortcut active") : t("快捷键已清除", "Shortcut cleared");
    case "preview": return t("仅保存在预览中，未注册系统快捷键。", "Saved in preview only; no system shortcut is registered.");
    case "unknown": return t("暂时无法确认注册状态", "Registration status could not be confirmed") + (reason ? ": " + reason : "");
    case "failed": return (state.failureStage === "save" ? t("保存失败：", "Saving failed: ") : t("注册失败：", "Registration failed: ")) + reason +
      (state.restored === true ? t("。已恢复原设置。", ". Previous setting restored.") :
       state.restored === false ? t("。恢复原快捷键失败：", ". Could not restore the previous shortcut: ") + restoreReason : "");
  }
}
