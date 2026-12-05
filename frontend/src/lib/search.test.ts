import { describe, expect, it } from "vitest";
import { buildIndex, search } from "./search";
import { TOOLS } from "../tools/manifests";

const index = buildIndex(TOOLS);
const top = (q: string, recent?: string[]) => search(index, q, { recent })[0]?.id;

describe("search", () => {
  it("finds by English name", () => {
    expect(top("json formatter")).toBe("dev.json-format");
    expect(top("merge pdf")).toBe("pdf.merge");
  });
  it("finds by Chinese name", () => {
    expect(top("JSON 格式化")).toBe("dev.json-format");
    expect(top("房贷")).toBe("converters.mortgage");
  });
  it("finds by pinyin and pinyin initials", () => {
    expect(search(index, "gsh").map((t) => t.id)).toContain("dev.json-format");
    expect(top("fangdai")).toBe("converters.mortgage");
    expect(top("fdjs")).toBe("converters.mortgage");
  });
  it("finds by English word prefix", () => {
    expect(search(index, "compress").map((t) => t.id)).toEqual(
      expect.arrayContaining(["image.compress", "pdf.compress", "video.compress"]),
    );
  });
  it("boosts recently used tools among equal matches", () => {
    const ids = search(index, "compressor", { recent: ["video.compress"] }).map((t) => t.id);
    expect(ids[0]).toBe("video.compress");
  });
  it("returns nothing for empty or unmatched queries", () => {
    expect(search(index, "  ")).toEqual([]);
    expect(search(index, "zzzzqqq")).toEqual([]);
  });
});
