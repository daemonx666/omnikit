import { describe, it, expect, vi } from "vitest";
import { destination, receiveFiles, stageFiles } from "./openFiles";
vi.mock("../../tools/toolkit/files", () => ({ readFileBytes: vi.fn() }));
describe("desktop file launcher", () => {
  it.each([
    [["C:\\Work\\before.YAML", "after.yaml"], "text.diff"],
    [["/docs/one.csv", "two.tsv"], "data.table-diff"],
    [["sales.XLSX", "sales.csv"], "data.table-diff"],
    [["a.xlsx", "b.xlsx"], "data.table-diff"],
    [["contacts.CSV"], "data.clean"],
    [["contacts.xlsx"], "data.clean"],
    [[".env"], "dev.env"],
    [[".env.production", "stage.env"], "dev.env"],
    [[".gitignore", ".dockerignore"], "text.diff"],
    [["a.JPEG", "b.png"], "image.compare"],
    [["app.JSONL"], "dev.log-viewer"],
    [["config.json"], "data.json-query"],
    [["a.json", "b.json"], "text.diff"],
    [["Dockerfile", ".env.local"], "text.diff"],
    [["img.png", "a.txt"], null],
    [["a.docx"], null],
    [["a.txt", "b.txt", "c.txt"], null],
  ] as [string[], string | null][])("routes %j locally", (files, tool) => expect(destination(files)).toBe(tool));
  it("consumes a batch once and discards cancelled navigations", () => {
    const cleanup = stageFiles("text.diff", ["old"]);
    stageFiles("image.compare", ["a", "b"]);
    cleanup();
    expect(receiveFiles("text.diff")).toEqual([]);
    expect(receiveFiles("image.compare")).toEqual(["a", "b"]);
    expect(receiveFiles("image.compare")).toEqual([]);
    stageFiles("dev.log-viewer", ["log"])();
    expect(receiveFiles("dev.log-viewer")).toEqual([]);
  });
});
