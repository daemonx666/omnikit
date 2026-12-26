import { describe, expect, it } from "vitest";
import { applyPreset, readPreset } from "./presets";
function memoryStorage(): Storage {
  const map = new Map<string, string>();
  return {
    get length() {
      return map.size;
    },
    clear() {
      map.clear();
    },
    getItem(k) {
      return map.get(k) ?? null;
    },
    key(i) {
      return [...map.keys()][i] ?? null;
    },
    removeItem(k) {
      map.delete(k);
    },
    setItem(k, v) {
      map.set(k, String(v));
    },
  };
}
describe("tool presets", () => {
  it("captures only whitelisted options and never captures input", () => {
    const storage = memoryStorage();
    storage.setItem("omnikit.tool.dev.json-format.indent", "4");
    storage.setItem("omnikit.tool.dev.json-format.input", JSON.stringify("private"));
    expect(readPreset("dev.json-format", storage)).toEqual({ indent: 4, sortKeys: false });
  });
  it("restores only known options", () => {
    const storage = memoryStorage();
    applyPreset("dev.json-format", { indent: 4, sortKeys: true, input: "private" }, storage);
    expect(storage.getItem("omnikit.tool.dev.json-format.indent")).toBe("4");
    expect(storage.getItem("omnikit.tool.dev.json-format.input")).toBeNull();
  });
  it("rejects unknown tools", () => {
    const storage = memoryStorage();
    expect(readPreset("security.totp", storage)).toBeNull();
    expect(() => applyPreset("security.totp", {}, storage)).toThrow();
  });
});
