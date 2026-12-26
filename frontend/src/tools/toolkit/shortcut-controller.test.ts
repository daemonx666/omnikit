import { afterEach, describe, it, expect, vi } from "vitest";

const bridge = vi.hoisted(() => ({
  handlers: new Map<string, (event: { data: unknown }) => void>(),
  fetchStatus: vi.fn(),
}));
vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (key: string, fn: (event: { data: unknown }) => void) => {
      bridge.handlers.set(key, fn);
      return () => bridge.handlers.delete(key);
    },
  },
}));
vi.mock(
  "../../../bindings/github.com/daemonx666/omnikit/internal/desktop/service",
  () => ({
    DesktopShortcuts: bridge.fetchStatus,
  }),
);
vi.mock("../../stores/settings", async () => {
  const { ref, reactive } = await import("vue");
  return {
    isInApp: () => true,
    settings: reactive({
      shortcuts: { "tool:text.diff": "Alt+D", palette: "Alt+Space" },
    }),
    settingsError: ref(null),
  };
});
async function setup() {
  vi.useFakeTimers();
  const { settings, settingsError } = await import("../../stores/settings");
  // vi.resetModules recreates the controller but keeps the registered mock.
  settings.shortcuts = { "tool:text.diff": "Alt+D", palette: "Alt+Space" };
  settingsError.value = null;
  const { useShortcutBindings } = await import("./desktop");
  const status = (accelerator: string, error = "") => [
    {
      action: "tool:text.diff",
      accelerator,
      available: true,
      registered: !error,
      error,
    },
  ];
  bridge.fetchStatus.mockResolvedValue(status("Alt+D"));
  const controller = useShortcutBindings();
  await vi.advanceTimersByTimeAsync(1);
  async function report(acc: string, error = "", saved = true) {
    bridge.fetchStatus.mockResolvedValue(status(acc, error));
    if (saved)
      bridge.handlers.get("settings:changed")!({
        data: { shortcuts: { "tool:text.diff": acc } },
      });
    bridge.handlers.get("shortcuts:status")!({ data: status(acc, error) });
    await vi.advanceTimersByTimeAsync(1);
  }
  return { controller, settings, settingsError, report };
}
afterEach(() => {
  vi.useRealTimers();
  vi.resetModules();
  bridge.handlers.clear();
  bridge.fetchStatus.mockReset();
});
describe("shortcuts through the desktop bridge", () => {
  it("waits for both persistence and the matching registration", async () => {
    const { controller, report } = await setup();
    controller.setShortcut("tool:text.diff", "Alt+K");
    await report("Alt+D");
    expect(controller.statusFor("tool:text.diff")?.kind).toBe("pending");
    await report("Alt+K", "", false);
    expect(controller.statusFor("tool:text.diff")?.kind).toBe("pending");
    await report("Alt+K");
    expect(controller.statusFor("tool:text.diff")?.kind).toBe("active");
  });
  it("reserves and restores an old binding on a native conflict", async () => {
    const { controller, report, settings } = await setup();
    controller.setShortcut("tool:text.diff", "Alt+K");
    expect(controller.setShortcut("flow:flowOne", "Alt+D")).toBe(
      "tool:text.diff",
    );
    await report("Alt+K", "taken by another app");
    expect(controller.statusFor("tool:text.diff")?.kind).toBe("restoring");
    expect(settings.shortcuts?.["tool:text.diff"]).toBe("Alt+D");
    await report("Alt+D");
    expect(controller.statusFor("tool:text.diff")).toMatchObject({
      kind: "failed",
      restored: true,
      retry: "Alt+K",
    });
  });
  it("does not claim success after a timeout or a failed settings write", async () => {
    const { controller, settingsError, report } = await setup();
    controller.setShortcut("tool:text.diff", "Alt+K");
    await vi.advanceTimersByTimeAsync(8001);
    expect(controller.statusFor("tool:text.diff")?.kind).toBe("unknown");
    controller.setShortcut("tool:text.diff", "Alt+J");
    settingsError.value = "settings failed";
    await vi.advanceTimersByTimeAsync(1);
    expect(controller.statusFor("tool:text.diff")).toMatchObject({
      kind: "restoring",
      failureStage: "save",
    });
    await report("Alt+K");
    expect(controller.statusFor("tool:text.diff")).toMatchObject({
      kind: "failed",
      restored: true,
      failureStage: "save",
    });
  });
});
