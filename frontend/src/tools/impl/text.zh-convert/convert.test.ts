import { describe, expect, it } from "vitest";
import { convertChunked, findVariant, getConverter, splitChunks, VARIANTS } from "./convert";

const conv = async (kind: "s2t" | "t2s" | "jp", id: string, text: string) => (await getConverter(findVariant(kind, id)))(text);

describe("OpenCC presets", () => {
  it("simplified to traditional variants", async () => {
    const s = "软件里的内存，鼠标和硬盘";
    expect(await conv("s2t", "t", s)).toBe("軟件裏的內存，鼠標和硬盤");
    expect(await conv("s2t", "tw", s)).toBe("軟件裡的內存，鼠標和硬盤");
    expect(await conv("s2t", "twp", s)).toBe("軟體裡的記憶體，滑鼠和硬碟");
    expect(await conv("s2t", "hk", s)).toBe("軟件裏的內存，鼠標和硬盤");
  });
  it("traditional to simplified variants", async () => {
    expect(await conv("t2s", "t", "漢字與軟體")).toBe("汉字与软体");
    expect(await conv("t2s", "tw", "軟體記憶體")).toBe("软体记忆体");
    expect(await conv("t2s", "twp", "軟體記憶體滑鼠")).toBe("软件内存鼠标");
    expect(await conv("t2s", "hk", "軟件")).toBe("软件");
  });
  it("Japanese kanji options", async () => {
    expect(await conv("jp", "cn2jp", "国汉发展")).toBe("国漢発展");
    expect(await conv("jp", "t2jp", "漢字發展")).toBe("漢字発展");
    expect(await conv("jp", "jp2t", "国発展")).toBe("國發展");
    expect(await conv("jp", "jp2cn", "国発展")).toBe("国发展");
  });
  it("keeps non-Chinese text, emoji and punctuation", async () => {
    expect(await conv("s2t", "t", "OmniKit 😀 hello, 123！\n汉")).toBe("OmniKit 😀 hello, 123！\n漢");
    expect(await conv("s2t", "t", "")).toBe("");
  });
  it("every preset can be built", async () => {
    for (const list of Object.values(VARIANTS)) for (const v of list) expect(typeof (await getConverter(v))).toBe("function");
  });
  it("falls back to the first variant for unknown ids", () => {
    expect(findVariant("s2t", "nope").id).toBe("t");
  });
});

describe("chunking", () => {
  it("round-trips text", () => {
    const text = "你好，世界。\n".repeat(5000) + "😀".repeat(3000) + "x".repeat(50000);
    for (const size of [10, 100, 1001, 20000]) expect(splitChunks(text, size).join("")).toBe(text);
  });
  it("does not split surrogate pairs", () => {
    const text = "😀".repeat(1000);
    for (const c of splitChunks(text, 7)) expect(c.length % 2).toBe(0);
  });
  it("prefers line or punctuation boundaries", () => {
    const chunks = splitChunks("a".repeat(95) + "。" + "b".repeat(95), 100);
    expect(chunks[0].endsWith("。")).toBe(true);
  });
  it("handles empty text", () => {
    expect(splitChunks("")).toEqual([]);
  });
  it("converts large text in chunks and yields between them", async () => {
    const text = "软件\n".repeat(100000); // ~300 KB
    let yields = 0;
    const out = await convertChunked(text, await getConverter(findVariant("s2t", "t")), {
      size: 20000,
      yieldFn: async () => void yields++,
    });
    expect(out).toBe("軟件\n".repeat(100000));
    expect(yields).toBeGreaterThan(5);
  });
  it("can be cancelled", async () => {
    let n = 0;
    const out = await convertChunked("a".repeat(1000), (s) => s, { size: 100, cancelled: () => n++ > 2, yieldFn: async () => {} });
    expect(out).toBeNull();
  });
  it("reports progress", async () => {
    const seen: number[] = [];
    await convertChunked("a\n".repeat(100), (s) => s, { size: 50, onProgress: (p) => seen.push(p), yieldFn: async () => {} });
    expect(seen.at(-1)).toBe(1);
    expect(seen.length).toBeGreaterThan(1);
  });
});
