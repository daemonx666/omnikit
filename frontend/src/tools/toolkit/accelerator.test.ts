import { describe, expect, it } from "vitest";
import { acceleratorFromEvent, formatAccelerator } from "./accelerator";

const ev = (code: string, mods: Partial<Record<"metaKey" | "ctrlKey" | "altKey" | "shiftKey", boolean>> = {}, key = "") => ({
  code,
  key,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...mods,
});

// The test environment is not macOS, so Ctrl maps to CmdOrCtrl.
describe("acceleratorFromEvent", () => {
  it("builds Wails accelerators", () => {
    expect(acceleratorFromEvent(ev("Space", { altKey: true }))).toBe("Alt+Space");
    expect(acceleratorFromEvent(ev("Digit2", { ctrlKey: true, shiftKey: true }))).toBe("CmdOrCtrl+Shift+2");
    expect(acceleratorFromEvent(ev("KeyV", { altKey: true, shiftKey: true }))).toBe("Alt+Shift+V");
    expect(acceleratorFromEvent(ev("PageUp", { altKey: true }))).toBe("Alt+Page Up");
    expect(acceleratorFromEvent(ev("F5"))).toBe("F5");
  });
  it("waits on lone modifiers and rejects keys without one", () => {
    expect(acceleratorFromEvent(ev("AltLeft", { altKey: true }, "Alt"))).toBe("");
    expect(acceleratorFromEvent(ev("KeyA"))).toBeNull();
    expect(acceleratorFromEvent(ev("KeyA", { shiftKey: true }))).toBeNull();
    expect(acceleratorFromEvent(ev("IntlRo", { altKey: true }))).toBeNull();
  });
});

describe("formatAccelerator", () => {
  it("uses Ctrl/Alt names off macOS", () => {
    expect(formatAccelerator("CmdOrCtrl+Shift+2")).toBe("Ctrl+Shift+2");
    expect(formatAccelerator("")).toBe("");
  });
});
