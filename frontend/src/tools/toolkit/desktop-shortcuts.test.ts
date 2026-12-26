import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() }, Call: { ByID: vi.fn() }, CancellablePromise: class {} }));
vi.mock("../../stores/settings", () => ({ isInApp: () => false, settings: { shortcuts: {} }, settingsError: { value: null } }));

import { findShortcutConflict, resolveShortcutRegistration, shortcutFeedbackText, shortcutSignature } from "./desktop";

afterEach(() => vi.unstubAllGlobals());

describe("shortcut aliases and conflicts", () => {
  it("normalizes modifier order and Wails aliases on macOS", () => {
    vi.stubGlobal("navigator", { userAgent: "Macintosh" });
    expect(shortcutSignature("Shift+Option+Cmd+K")).toBe(shortcutSignature("CmdOrCtrl+Alt+Shift+K"));
    expect(shortcutSignature("Ctrl+K")).not.toBe(shortcutSignature("CmdOrCtrl+K"));
    expect(shortcutSignature("Alt+Return")).toBe(shortcutSignature("Alt+Enter"));
  });

  it("resolves command to control outside macOS and checks all action types", () => {
    vi.stubGlobal("navigator", { userAgent: "Windows" });
    const bindings = { palette: "Alt+Space", "tool:dev.json-format": "Command+Shift+K", "flow:daily": "Alt+Shift+R" };
    expect(findShortcutConflict(bindings, "capture-inbox", "Shift+Ctrl+K")).toBe("tool:dev.json-format");
    expect(findShortcutConflict(bindings, "tool:text.diff", "Shift+Option+R")).toBe("flow:daily");
    expect(findShortcutConflict(bindings, "flow:daily", "Shift+Alt+R")).toBeUndefined();
    expect(findShortcutConflict(bindings, "flow:daily", "")).toBeUndefined();
  });
});

describe("shortcut registration result", () => {
  const status = { action: "tool:text.diff", accelerator: "Alt+K", available: true, registered: true, error: "" };
  it("waits for the requested registration rather than accepting stale or pending status", () => {
    expect(resolveShortcutRegistration("Alt+N", status, true).kind).toBe("waiting");
    expect(resolveShortcutRegistration("Alt+K", { ...status, registered: false }, true).kind).toBe("waiting");
    expect(resolveShortcutRegistration("Alt+K", status, true).kind).toBe("active");
  });
  it("reports failures and handles removed dynamic shortcuts", () => {
    expect(resolveShortcutRegistration("Alt+K", { ...status, registered: false, error: "occupied" }, true)).toEqual({ kind: "failed", reason: "occupied" });
    expect(resolveShortcutRegistration("", undefined, true).kind).toBe("active");
    expect(resolveShortcutRegistration("", undefined, false).kind).toBe("waiting");
  });
});

describe("shortcut registration feedback", () => {
  it("does not describe pending or preview settings as registered", () => {
    expect(shortcutFeedbackText({ kind: "pending" }, false, true)).toContain("registering");
    expect(shortcutFeedbackText({ kind: "preview" }, false, true)).toContain("no system shortcut");
    expect(shortcutFeedbackText({ kind: "active" }, true, true)).toContain("已生效");
  });

  it("shows the failure and whether the previous binding was restored", () => {
    const restored = shortcutFeedbackText({ kind: "failed", reason: "occupied", restored: true }, false, true);
    expect(restored).toContain("occupied");
    expect(restored).toContain("Previous setting restored");
    const failed = shortcutFeedbackText({ kind: "failed", reason: "occupied", restored: false, restoreReason: "denied" }, false, true);
    expect(failed).toContain("denied");
    expect(shortcutFeedbackText({ kind: "unknown", reason: "timeout" }, false, true)).toContain("timeout");
    expect(shortcutFeedbackText({ kind: "failed", failureStage: "save", reason: "disk error" }, false, true)).toContain("Saving failed");
  });
});
