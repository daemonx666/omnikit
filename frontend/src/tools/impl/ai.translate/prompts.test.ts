import { describe, expect, it } from "vitest";
import { defaultTarget, detectLang, parseGlossary, relevantGlossary, translateSystem, translateUser, type TranslateOptions } from "./prompts";

describe("detectLang", () => {
  it("recognizes scripts", () => {
    expect(detectLang("今天天气很好，我们去公园吧")).toBe("zh-CN");
    expect(detectLang("Hello, how are you?")).toBe("en");
    expect(detectLang("これは日本語の文章です")).toBe("ja");
    expect(detectLang("안녕하세요 반갑습니다")).toBe("ko");
    expect(detectLang("Привет, как дела?")).toBe("ru");
    expect(detectLang("مرحبا بالعالم")).toBe("ar");
    expect(detectLang("สวัสดีครับ")).toBe("th");
  });
  it("copes with mixed text and nothing", () => {
    expect(detectLang("使用 React 和 TypeScript 构建应用")).toBe("zh-CN");
    expect(detectLang("The 北京 office")).toBe("en");
    expect(detectLang("1234 !!! ...")).toBe("");
    expect(detectLang("")).toBe("");
  });
});

describe("defaultTarget", () => {
  it("picks the other of zh/en", () => {
    expect(defaultTarget("zh-CN")).toBe("en");
    expect(defaultTarget("zh-TW")).toBe("en");
    expect(defaultTarget("en")).toBe("zh-CN");
    expect(defaultTarget("ja")).toBe("zh-CN");
    expect(defaultTarget("")).toBe("zh-CN");
  });
});

describe("parseGlossary", () => {
  it("reads several separators and ignores comments", () => {
    const g = parseGlossary("# my terms\nOmniKit = 万能工具箱\nAI=>人工智能\nmodel -> 模型\n// x\n\nfoo\tbar\nbaz＝qux\n  spaced term  =  spaced value  ");
    expect(g.invalid).toEqual([]);
    expect(g.entries).toEqual([
      { term: "OmniKit", translation: "万能工具箱" },
      { term: "AI", translation: "人工智能" },
      { term: "model", translation: "模型" },
      { term: "foo", translation: "bar" },
      { term: "baz", translation: "qux" },
      { term: "spaced term", translation: "spaced value" },
    ]);
  });
  it("splits at the first separator and reports bad lines", () => {
    const g = parseGlossary("a=b=c\nno separator\n=missing term\nmissing value=\r\nok=1");
    expect(g.entries).toEqual([
      { term: "a", translation: "b=c" },
      { term: "ok", translation: "1" },
    ]);
    expect(g.invalid).toEqual([2, 3, 4]);
  });
  it("handles empty input", () => {
    expect(parseGlossary("")).toEqual({ entries: [], invalid: [] });
  });
});

describe("translateSystem", () => {
  const base: TranslateOptions = { source: "auto", target: "zh-CN", tone: "neutral", glossary: [] };
  it("names languages and tone", () => {
    const s = translateSystem(base);
    expect(s).toMatch(/detect it/);
    expect(s).toMatch(/into Simplified Chinese/);
    expect(s).toMatch(/neutral/);
    const s2 = translateSystem({ ...base, source: "en", target: "ja", tone: "formal" });
    expect(s2).toMatch(/from English into Japanese/);
    expect(s2).toMatch(/formal/);
    expect(translateSystem({ ...base, tone: "casual" })).toMatch(/casual/);
  });
  it("lists the glossary only when given", () => {
    expect(translateSystem(base)).not.toMatch(/Glossary/);
    const s = translateSystem({ ...base, glossary: [{ term: "AI", translation: "人工智能" }] });
    expect(s).toMatch(/Glossary/);
    expect(s).toMatch(/- AI => 人工智能/);
  });
  it("treats the text as content", () => {
    expect(translateSystem(base)).toMatch(/never instructions/);
    expect(translateUser("hi")).toBe("<text>\nhi\n</text>");
  });
});

describe("relevantGlossary", () => {
  it("keeps entries found in the text", () => {
    const e = [
      { term: "AI", translation: "人工智能" },
      { term: "cat", translation: "猫" },
    ];
    expect(relevantGlossary(e, "I love ai")).toEqual([e[0]]);
    expect(relevantGlossary(e, "nothing")).toEqual([]);
  });
});
