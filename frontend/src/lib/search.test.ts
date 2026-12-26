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

describe("workspace discovery", () => {
  it.each([
    ["ArcDiff", "text.diff"],
    ["历史剪切板", "utilities.clipboard-history"],
    ["剪切板", "utilities.clipboard-history"],
    ["复制记录", "utilities.clipboard-history"],
    ["JSON 对比", "text.diff"],
    ["配置对比", "text.diff"],
    ["文件对比", "text.diff"],
    ["目录对比", "file.folder-diff"],
    ["环境配置对比", "dev.env"],
    [".env", "dev.env"],
    ["变量缺失", "dev.env"],
    ["表格去重", "data.clean"],
    ["列转行", "text.batch"],
    ["文本去重", "text.batch"],
    ["表格对账", "data.table-diff"],
    ["CSV 对账", "data.table-diff"],
    ["截图对比", "image.compare"],
    ["ＣＲＯＮ", "dev.cron"],
    ["JSONPath", "data.json-query"],
    ["子网掩码", "dev.cidr"],
    ["grep", "dev.log-viewer"],
    ["字符转义", "dev.escape"],
    ["diff JSON", "text.diff"],
    ["dev.log-viewer", "dev.log-viewer"],
  ])("ranks %s first", (q, id) => expect(top(q)).toBe(id));
});
