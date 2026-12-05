import { describe, expect, it } from "vitest";
import { autoSelect, canSelect, enforceKeepOne, isInFolder, parseExts, pickKeep, summarize, trashRequest, wasted, withoutPaths, type DupeGroup } from "./dupes";

const f = (path: string, modTime: number, size = 100) => ({ path, modTime, size });
const g1: DupeGroup = { size: 100, hash: "a", files: [f("/photos/2020/a.jpg", 300), f("/backup/a copy.jpg", 100), f("/x/a.jpg", 200)] };
const g2: DupeGroup = { size: 50, hash: "b", files: [f("/photos/b.png", 10, 50), f("/photos/old/b.png", 10, 50)] };

describe("pickKeep", () => {
  it("keeps newest / oldest", () => {
    expect(pickKeep(g1.files, "newest")).toBe(0);
    expect(pickKeep(g1.files, "oldest")).toBe(1);
  });
  it("keeps the shortest path and breaks ties alphabetically", () => {
    expect(pickKeep(g1.files, "shortest")).toBe(2);
    expect(pickKeep([f("/b/x", 1), f("/a/x", 1)], "shortest")).toBe(1);
  });
  it("ties on time fall back to the shortest path", () => {
    expect(pickKeep(g2.files, "newest")).toBe(0);
  });
  it("keeps the copy inside the chosen folder, else falls back", () => {
    expect(pickKeep(g1.files, "folder", "/backup")).toBe(1);
    expect(pickKeep(g1.files, "folder", "/photos/")).toBe(0);
    expect(pickKeep(g1.files, "folder", "/nowhere")).toBe(2);
    expect(pickKeep(g1.files, "folder", "")).toBe(2);
    expect(pickKeep([], "newest")).toBe(-1);
  });
  it("one of several copies inside the folder: the shortest of them", () => {
    expect(pickKeep(g2.files, "folder", "/photos")).toBe(0);
  });
  it("folder match is a whole path segment and works with backslashes", () => {
    expect(isInFolder("/photos2/a.jpg", "/photos")).toBe(false);
    expect(isInFolder("/photos/a.jpg", "/photos")).toBe(true);
    expect(isInFolder("C:\\Pics\\a.jpg", "c:\\pics")).toBe(true);
  });
});

describe("selection safety", () => {
  it("autoSelect never selects a whole group", () => {
    for (const rule of ["newest", "oldest", "shortest", "folder"] as const) {
      const sel = autoSelect([g1, g2], rule, "/photos");
      expect(g1.files.some((x) => !sel.has(x.path))).toBe(true);
      expect(g2.files.some((x) => !sel.has(x.path))).toBe(true);
      expect(sel.size).toBe(3);
    }
  });
  it("refuses to tick the last unticked copy but allows un-ticking", () => {
    const sel = new Set(["/photos/2020/a.jpg", "/backup/a copy.jpg"]);
    expect(canSelect(g1, sel, "/x/a.jpg")).toBe(false);
    expect(canSelect(g1, sel, "/backup/a copy.jpg")).toBe(true);
    expect(canSelect(g1, new Set(), "/x/a.jpg")).toBe(true);
  });
  it("enforceKeepOne repairs a selection that covers a group", () => {
    const sel = enforceKeepOne([g2], new Set(g2.files.map((x) => x.path)));
    expect(sel.size).toBe(1);
    expect(sel.has(g2.files[0].path)).toBe(false);
  });
});

describe("summaries", () => {
  it("counts selected files and bytes", () => {
    const sel = autoSelect([g1, g2], "newest");
    expect(summarize([g1, g2], sel)).toEqual({ count: 3, bytes: 250 });
    expect(summarize([g1, g2], new Set())).toEqual({ count: 0, bytes: 0 });
    expect(wasted(g1)).toBe(200);
  });
  it("builds the trash request and prunes finished groups", () => {
    const sel = new Set(["/backup/a copy.jpg"]);
    const req = trashRequest([g1, g2], sel);
    expect(req).toEqual([{ all: g1.files.map((x) => x.path), delete: ["/backup/a copy.jpg"] }]);
    const left = withoutPaths([g1, g2], new Set(["/backup/a copy.jpg", "/x/a.jpg"]));
    expect(left).toEqual([g2]);
  });
});

describe("parseExts", () => {
  it("normalises a list", () => {
    expect(parseExts("jpg, .PNG ,,x;y z")).toEqual(["jpg", "png", "x", "y", "z"]);
    expect(parseExts("")).toEqual([]);
  });
});
