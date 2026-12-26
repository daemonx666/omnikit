import { describe, expect, it } from "vitest";
import { parsePlugin, transform } from "./plugins";

describe("local text plugins", () => {
  it("runs only declared text transformations in order", () => {
    const p = parsePlugin(
      JSON.stringify({
        version: 1,
        name: "Example",
        steps: [{ op: "trim" }, { op: "replace", from: "a", to: "b" }, { op: "uppercase" }],
      }),
    );
    expect(transform(p, " a cat ")).toBe("B CBT");
  });
  it("rejects arbitrary operations and extra executable fields", () => {
    expect(() => parsePlugin(JSON.stringify({ version: 1, name: "bad", steps: [{ op: "shell", command: "echo hi" }] }))).toThrow();
    expect(() => parsePlugin(JSON.stringify({ version: 1, name: "bad", steps: [{ op: "trim", script: "alert(1)" }] }))).toThrow();
  });
  it("rejects expansion before allocating excessive output", () => {
    const p = parsePlugin(
      JSON.stringify({ version: 1, name: "bad", steps: [{ op: "replace", from: "a", to: "x".repeat(10000) }] }),
    );
    expect(() => transform(p, "a".repeat(1000))).toThrow();
  });
});
