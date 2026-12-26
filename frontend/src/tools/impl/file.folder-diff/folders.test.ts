import { it, expect, describe } from "vitest";
import {
  compareLocal,
  counts,
  filterRows,
  nativeFolder,
  readableSize,
  report,
  resolveEntry,
  sorted,
  uploadedFolder,
  type LocalFolder,
} from "./folders";
import { examplePair } from "./examples";
const signal = new AbortController().signal;
function folder(entries: Record<string, string>): LocalFolder {
  return {
    type: "local",
    name: "test",
    files: new Map(Object.entries(entries).map(([path, value]) => [path, new File([value], path.split("/").at(-1)!)])),
  };
}
describe("compare browser folders without uploading their contents", () => {
  it("uses file bytes across slice boundaries, skips matching ignored paths, and includes dotfiles", async () => {
    const prefix = "x".repeat(65536);
    const left = folder({
      "服务/a.txt": prefix + "a",
      empty: "",
      ".env.local": "a",
      "node_modules/a": "x",
      "gone.txt": "z",
    });
    const right = folder({
      "服务/a.txt": prefix + "b",
      empty: "",
      ".env.local": "a",
      "node_modules/a": "z",
      "new.txt": "q",
    });
    const report = await compareLocal(left, right, true, signal);
    expect(counts(report.rows)).toEqual({ all: 5, different: 3, changed: 1, added: 1, removed: 1, same: 2, skipped: 0 });
    expect(report.bytesRead).toBe(131076);
    expect(report.rows.find((row) => row.path === "new.txt")?.leftSize).toBe(-1);
    expect(report.rows.find((row) => row.path === "empty")?.leftSize).toBe(0);
    expect((await compareLocal(left, right, false, signal)).rows.length).toBe(6);
  });
  it("never treats a file-directory conflict as a successful comparison", async () => {
    const res = await compareLocal(folder({ config: "x" }), folder({ "config/gateway/a": "z" }), true, signal);
    expect(res.skipped).toBe(2);
    expect(res.rows.map((r) => r.status)).toEqual(["skipped", "skipped"]);
  });
  it("reports only filtered relative paths without source text or root names", async () => {
    const [a, b] = examplePair();
    const all = sorted((await compareLocal(a, b, true, signal)).rows);
    expect(counts(all)).toEqual({ all: 9, different: 6, changed: 3, added: 2, removed: 1, same: 3, skipped: 0 });
    const filtered = filterRows(all, "changed", "CONFIG\\");
    expect(filtered.map((row) => row.path)).toEqual(["config/gateway.json"]);
    const json = report(filtered, true);
    expect(JSON.parse(json).rows).toEqual(filtered);
    expect(json).not.toContain("gateway-2.8.0");
    expect(json).not.toContain("routing");
    expect(filterRows(all, "different", "")).toHaveLength(6);
    expect(filterRows(all, "all", "")).toHaveLength(9);
  });
  it("uses platform paths and rejects parent hops and invalid uploads", () => {
    expect(resolveEntry(nativeFolder("/"), "子目录/main.ts")).toBe("/子目录/main.ts");
    expect(resolveEntry(nativeFolder("C:\\app\\"), "a/b.txt")).toBe("C:\\app\\a\\b.txt");
    for (const value of ["..", "../x", "/x", "a/./x", "a\\bad", "a//x", "a\0abc"])
      expect(() => resolveEntry(nativeFolder("/tmp"), value)).toThrow("FOLDER_INVALID");
    expect(() => resolveEntry(nativeFolder("D:\\root"), "other:secret")).toThrow();
    const file = Object.assign(new File(["aa"], "a.tsv"), { webkitRelativePath: "pkg/nested/a.tsv" });
    expect(resolveEntry(uploadedFolder([file]), "nested/a.tsv")).toBe(file);
    expect(() => uploadedFolder([file, file])).toThrow();
    expect(() => uploadedFolder([new File(["a"], "a")])).toThrow();
    expect(readableSize(0)).toBe("0 B");
    expect(readableSize(-1)).toBe("—");
  });
  it("cancels without partial results and flags unreadable files", async () => {
    const ctrl = new AbortController();
    ctrl.abort();
    await expect(compareLocal(folder({}), folder({}), false, ctrl.signal)).rejects.toThrow("FOLDER_CANCELLED");
    const a = folder({ x: "a" });
    Object.defineProperty(a.files.get("x"), "slice", {
      value: () => {
        throw Error("permission");
      },
    });
    const res = await compareLocal(a, folder({ x: "b" }), false, signal);
    expect(res.rows[0]).toMatchObject({ status: "skipped", reason: "unreadable" });
  });
});
