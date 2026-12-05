import { describe, expect, it } from "vitest";
import { buildSvg, expandQuery, resolveColor, searchIcons, svgDataUrl, type IconNode, type IconTags } from "./icons";

const node: IconNode = [
  ["path", { d: "m21 21-4.34-4.34" }],
  ["circle", { cx: 11, cy: 11, r: 8 }],
];

describe("buildSvg", () => {
  it("builds a Lucide-style svg", () => {
    const s = buildSvg(node, { size: 32, strokeWidth: 1.5, color: "#ff0000", standalone: true });
    expect(s).toContain('xmlns="http://www.w3.org/2000/svg"');
    expect(s).toContain('width="32" height="32" viewBox="0 0 24 24"');
    expect(s).toContain('stroke="#ff0000" stroke-width="1.5"');
    expect(s).toContain('<path d="m21 21-4.34-4.34"/><circle cx="11" cy="11" r="8"/>');
  });
  it("omits xmlns for inline use and escapes attributes", () => {
    const s = buildSvg(node, { size: 24, strokeWidth: 2, color: 'a"b' });
    expect(s).not.toContain("xmlns");
    expect(s).toContain("a&quot;b");
  });
  it("makes a data url", () => {
    const u = svgDataUrl("<svg/>");
    expect(u.startsWith("data:image/svg+xml;charset=utf-8,")).toBe(true);
    expect(decodeURIComponent(u.split(",")[1])).toBe("<svg/>");
  });
  it("resolves currentColor for standalone output", () => {
    expect(resolveColor("currentColor")).toBe("#000000");
    expect(resolveColor("#336699")).toBe("#336699");
  });
});

const names = ["search", "settings", "user", "arrow-right", "arrow-up", "folder", "file", "trash", "trash-2", "house"];
const tags: IconTags = {
  search: ["find", "magnifying glass"],
  settings: ["cog", "gear", "preferences"],
  user: ["person", "account"],
  "arrow-right": ["direction", "next"],
  "arrow-up": ["direction"],
  folder: ["directory"],
  file: ["document"],
  trash: ["delete", "remove"],
  "trash-2": ["delete", "remove"],
  house: ["home"],
};

describe("searchIcons", () => {
  it("returns everything for an empty query", () => {
    expect(searchIcons(names, tags, "  ")).toEqual(names);
  });
  it("ranks exact names above prefix and tag matches", () => {
    expect(searchIcons(names, tags, "trash")[0]).toBe("trash");
    expect(searchIcons(names, tags, "arrow")).toEqual(["arrow-up", "arrow-right"]);
  });
  it("matches tags", () => {
    expect(searchIcons(names, tags, "gear")).toEqual(["settings"]);
    expect(searchIcons(names, tags, "home")).toEqual(["house"]);
  });
  it("requires every word", () => {
    expect(searchIcons(names, tags, "arrow direction")).toHaveLength(2);
    expect(searchIcons(names, tags, "arrow nothing")).toEqual([]);
  });
  it("maps Chinese keywords", () => {
    expect(searchIcons(names, tags, "搜索")).toEqual(["search"]);
    expect(searchIcons(names, tags, "设置")[0]).toBe("settings");
    expect(searchIcons(names, tags, "删除")).toEqual(["trash", "trash-2"]);
    expect(searchIcons(names, tags, "首页")).toEqual(["house"]);
    expect(searchIcons(names, tags, "文件夹")[0]).toBe("folder");
    expect(searchIcons(names, tags, "未知词")).toEqual([]);
  });
  it("expands mixed queries", () => {
    expect(expandQuery("箭头 right")).toEqual([["arrow"], ["right"]]);
  });
});
