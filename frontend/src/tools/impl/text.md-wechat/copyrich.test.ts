import { describe, expect, it, vi } from "vitest";
import { copyRich, type RichDeps } from "./copyrich";

const node = {} as Node;
function deps(over: Partial<RichDeps> = {}): RichDeps & { calls: string[] } {
  const calls: string[] = [];
  return {
    calls,
    select: () => void calls.push("select"),
    clearSelection: () => void calls.push("clear"),
    execCopy: () => (calls.push("exec"), true),
    writeClipboard: async () => void calls.push("write"),
    ...over,
  };
}

describe("copyRich", () => {
  it("uses selection + execCommand first and clears the selection", async () => {
    const d = deps();
    expect(await copyRich(node, "<p>x</p>", "x", d)).toBe("selection");
    expect(d.calls).toEqual(["select", "exec", "clear"]);
  });
  it("falls back to the clipboard API when execCommand fails", async () => {
    const write = vi.fn(async () => {});
    const d = deps({ execCopy: () => false, writeClipboard: write });
    expect(await copyRich(node, "<p>x</p>", "x", d)).toBe("clipboard-api");
    expect(write).toHaveBeenCalledWith("<p>x</p>", "x");
  });
  it("falls back when selecting throws", async () => {
    const d = deps({
      select: () => {
        throw new Error("no selection");
      },
    });
    expect(await copyRich(node, "h", "p", d)).toBe("clipboard-api");
  });
  it("reports failure when both methods fail", async () => {
    const d = deps({
      execCopy: () => false,
      writeClipboard: async () => {
        throw new Error("denied");
      },
    });
    expect(await copyRich(node, "h", "p", d)).toBe("failed");
  });
});
