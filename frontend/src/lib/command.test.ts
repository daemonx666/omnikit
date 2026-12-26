import { describe, expect, it } from "vitest";
import { commandSelection, commandTextScore, commandTools, normalizeCommandQuery, uniqueCommandRows } from "./command";
import { buildIndex } from "./search";
import type { ToolManifest } from "../tools/types";
const tool = (id: string, name: string): ToolManifest => ({
  id,
  name: { en: name, "zh-CN": name },
  category: "dev",
  archetype: "editor",
  runtime: "web",
});
describe("command search", () => {
  it("keeps exact matches ahead of personalized prefix matches", () => {
    const tools = [tool("dev.json-path", "JSON Path"), tool("dev.json", "JSON")];
    const result = commandTools(buildIndex(tools), "json", {
      pinned: ["dev.json-path"],
      favorites: ["dev.json-path"],
      recent: ["dev.json-path"],
    });
    expect(result.map((row) => row.id)).toEqual(["dev.json", "dev.json-path"]);
  });
  it("uses preferences only to settle equal relevance and applies result limits", () => {
    const tools = [tool("a", "JSON One"), tool("b", "JSON Two"), tool("c", "JSON Three")];
    expect(commandTools(buildIndex(tools), "json", { pinned: ["b"], recent: ["c"], limit: 2 }).map((row) => row.id)).toEqual(
      ["b", "c"],
    );
    expect(commandTools(buildIndex(tools), "no-such-command")).toEqual([]);
  });
  it("normalizes full-width input and matches reordered terms across labels", () => {
    expect(normalizeCommandQuery(" ＪＳＯＮ   工具 ")).toBe("json 工具");
    expect(commandTextScore("任务", "任务")).toBeGreaterThan(commandTextScore("任务", "任务中心"));
    expect(commandTextScore("task 工作", "tasks", "工作区")).toBeGreaterThan(0);
    expect(commandTextScore("task missing", "tasks", "工作区")).toBe(0);
  });
  it("retains selected identity when asynchronous results are inserted", () => {
    expect(commandSelection([{ id: "new" }, { id: "selected" }], "selected")).toBe("selected");
    expect(commandSelection([{ id: "first" }], "gone")).toBe("first");
    expect(commandSelection([], "gone")).toBe("");
  });
  it("deduplicates without changing the first item or order", () => {
    expect(
      uniqueCommandRows([
        { id: "a", label: "first" },
        { id: "b", label: "second" },
        { id: "a", label: "duplicate" },
      ]),
    ).toEqual([
      { id: "a", label: "first" },
      { id: "b", label: "second" },
    ]);
  });
});
