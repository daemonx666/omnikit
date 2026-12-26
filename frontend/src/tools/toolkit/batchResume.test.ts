import { describe, expect, it } from "vitest";
import { absolutePath, pendingFiles, resumeId, validResumeFiles } from "./batchResume";
describe("batch resume", () => {
  it("uses distinct stable workbench IDs", () => {
    expect(resumeId("image.resize")).toBe(resumeId("image.resize"));
    expect(resumeId("image.resize")).not.toBe(resumeId("image-resize"));
    expect(resumeId("image.resize")).toMatch(/^[a-zA-Z0-9_-]+$/);
  });
  it("saves selected non-completed absolute paths only", () => {
    const files = [
      { path: "/a", status: "done" },
      { path: "/b", status: "failed" },
      { path: "/c", status: "idle" },
      { path: "relative", status: "idle" },
    ];
    expect(pendingFiles(files, new Set(["/a", "/b", "relative"]))).toEqual(["/b"]);
  });
  it("validates paths on Unix and Windows and rejects malformed records", () => {
    expect(absolutePath("C:\\files\\a.png")).toBe(true);
    expect(absolutePath("\\\\server\\share\\a")).toBe(true);
    expect(absolutePath("C:relative")).toBe(false);
    expect(validResumeFiles(["/a", "/a"])).toBeNull();
    expect(validResumeFiles(["/a", "relative"])).toBeNull();
  });
});
