import MarkdownIt from "markdown-it";
import { describe, expect, it } from "vitest";
import { buildStyles, contrastText, createConverter, DEFAULT_ACCENT, DEFAULT_OPTIONS, parseColor, tint, type WechatOptions } from "./wechat";

const conv = createConverter(MarkdownIt);
const html = (src: string, o: Partial<WechatOptions> = {}) => conv.convert(src, o);

/** Every emitted element must carry its own inline style (WeChat drops <style> and classes). */
function assertInlineOnly(out: string) {
  expect(out).not.toMatch(/<style/i);
  expect(out).not.toMatch(/\sclass=/i);
  expect(out).not.toMatch(/<link\b/i);
  const tags = [...out.matchAll(/<([a-z][a-z0-9]*)\b([^>]*)>/g)];
  for (const [, name, attrs] of tags) {
    if (["br"].includes(name)) continue;
    expect(attrs, `<${name}${attrs}>`).toMatch(/\sstyle="/);
  }
}

describe("colors", () => {
  it("parses and normalizes colors", () => {
    expect(parseColor("#ABC", "#000000")).toBe("#aabbcc");
    expect(parseColor("2F6BFF", "#000000")).toBe("#2f6bff");
    expect(parseColor("red", "#123456")).toBe("#123456");
    expect(parseColor("", "#123456")).toBe("#123456");
  });
  it("tints toward white and picks readable text", () => {
    expect(tint("#000000", 0)).toBe("#ffffff");
    expect(tint("#000000", 1)).toBe("#000000");
    expect(tint("#ff0000", 0.5)).toBe("#ff8080");
    expect(contrastText("#ffffff")).not.toBe("#ffffff");
    expect(contrastText("#000000")).toBe("#ffffff");
  });
});

describe("conversion", () => {
  it("returns an empty string for empty input", () => {
    expect(html("")).toBe("");
    expect(html("  \n ")).toBe("");
  });
  it("styles headings, paragraphs, emphasis and inline code inline", () => {
    const out = html("# 标题\n\n## 二级\n\n正文 **粗** *斜* ~~删~~ `code`\n");
    assertInlineOnly(out);
    expect(out).toMatch(/<h1 style="[^"]*font-size:24px/);
    expect(out).toMatch(/<h2 style=/);
    expect(out).toMatch(/<strong style="[^"]*font-weight:700/);
    expect(out).toMatch(/<code style="[^"]*background:/);
    expect(out).toContain("<section style=");
  });
  it("handles quotes, lists, nested lists, task lists and hr", () => {
    const out = html("> 引用\n\n- a\n  - b\n- [x] 完成\n- [ ] 待办\n\n1. one\n2. two\n\n---\n");
    assertInlineOnly(out);
    expect(out).toMatch(/<blockquote style="[^"]*border-left/);
    expect(out).toMatch(/<ul style="[^"]*list-style-type:disc/);
    expect(out).toMatch(/<ol style="[^"]*list-style-type:decimal/);
    expect(out).toContain("☑ 完成");
    expect(out).toContain("☐ 待办");
    expect(out).toMatch(/<hr style=/);
    expect(out).not.toContain("<input");
  });
  it("renders code blocks that scroll horizontally and escape HTML", () => {
    const out = html("```js\nconst a = '<b>' && 1;\n\tindented\n```");
    assertInlineOnly(out);
    expect(out).toMatch(/<pre style="[^"]*overflow-x:auto/);
    expect(out).toMatch(/<code style="[^"]*white-space:pre/);
    expect(out).toMatch(/font-family:Menlo/);
    expect(out).toContain("&lt;b&gt;");
    expect(out).toContain("\tindented");
  });
  it("renders tables inside a scroll wrapper with aligned cells", () => {
    const out = html("| a | b |\n|:-:|--:|\n| 1 | 2 |\n");
    assertInlineOnly(out.replace(/<\/?(thead|tbody)>/g, ""));
    expect(out).toMatch(/<section style="[^"]*overflow-x:auto;"><table/);
    expect(out).toMatch(/<th style="[^"]*text-align:center;"/);
    expect(out).toMatch(/<td style="[^"]*text-align:right;"/);
  });
  it("renders images with max-width and an optional caption", () => {
    const out = html("![封面图](https://a.com/x.png)");
    assertInlineOnly(out);
    expect(out).toMatch(/<img src="https:\/\/a\.com\/x\.png" alt="封面图" style="[^"]*max-width:100%/);
    expect(out).toContain("封面图</span>");
    expect(html("![封面图](https://a.com/x.png)", { imageCaptions: false })).not.toContain("封面图</span>");
    expect(html("![](a.png)")).not.toContain("</span>");
  });
  it("escapes raw HTML and special characters", () => {
    const out = html("<script>alert(1)</script> & \"q\"");
    expect(out).not.toContain("<script");
    expect(out).toContain("&lt;script&gt;");
  });
  it("keeps single newlines only when hardBreaks is on", () => {
    expect(html("a\nb")).not.toContain("<br");
    expect(html("a\nb", { hardBreaks: true })).toContain("<br>");
  });
});

describe("links become numbered footnotes", () => {
  it("adds reference markers and a list at the end", () => {
    const out = html("见[OmniKit](https://omnikit.app)和[文档](https://omnikit.app/docs)。", { footnoteTitle: "参考链接" });
    assertInlineOnly(out);
    expect(out).not.toContain("<a ");
    expect(out).toContain("[1]</sup>");
    expect(out).toContain("[2]</sup>");
    expect(out).toContain("参考链接");
    expect(out).toContain("<li");
    expect(out).toContain("OmniKit: https://omnikit.app");
    expect(out).toContain("文档: https://omnikit.app/docs");
    expect(out.indexOf("OmniKit</span>")).toBeLessThan(out.indexOf("参考链接"));
  });
  it("reuses the number for the same URL", () => {
    const out = html("[a](https://x.com) [b](https://x.com) [c](https://y.com)");
    expect(out.match(/\[1\]<\/sup>/g)).toHaveLength(2);
    expect(out.match(/\[2\]<\/sup>/g)).toHaveLength(1);
    expect(out.match(/<li style="margin:\.2em 0;">/g)).toHaveLength(2);
  });
  it("does not add a footnote for bare URLs, mailto or anchors", () => {
    expect(html("https://omnikit.app")).not.toContain("参考链接");
    expect(html("[mail](mailto:a@b.com)")).not.toContain("参考链接");
    expect(html("[top](#top)")).not.toContain("参考链接");
  });
  it("escapes link text and URLs in the list", () => {
    const out = html("[a<b>](https://x.com/?a=1&b=2)");
    expect(out).toContain("https://x.com/?a=1&amp;b=2");
    expect(out).not.toContain("<b>");
  });
  it("uses the footnote title option", () => {
    expect(html("[a](https://x.com)", { footnoteTitle: "References" })).toContain("References");
  });
});

describe("themes and options", () => {
  it("applies the accent color and font size", () => {
    const out = html("# T\n\n正文 `c`", { accent: "#ff0000", fontSize: 18 });
    expect(out).toContain("#ff0000");
    expect(out).toMatch(/<p style="[^"]*font-size:18px/);
    expect(out).toMatch(/<h1 style="[^"]*font-size:27px/);
  });
  it("falls back to the theme accent for invalid colors", () => {
    expect(html("# T", { accent: "nonsense" })).toContain(DEFAULT_ACCENT.clean);
  });
  it("has three visually distinct themes", () => {
    const src = "# T\n\n## S\n\n> q\n\n`c`\n\n```\nx\n```";
    const outs = (["clean", "warm", "tech"] as const).map((theme) => html(src, { theme, accent: DEFAULT_ACCENT[theme] }));
    expect(new Set(outs).size).toBe(3);
    for (const o of outs) assertInlineOnly(o);
    expect(outs[2]).toContain("#0d1117");
  });
  it("uses a readable heading color on the tech accent background", () => {
    const st = buildStyles({ ...DEFAULT_OPTIONS, theme: "tech", accent: "#ffff00" });
    expect(st.h2).toContain("color:#1a1a1a");
  });
  it("copes with a large document", () => {
    const src = "## Title\n\nParagraph with [link](https://a.com/1) and `code`.\n\n".repeat(5000);
    const t0 = performance.now();
    const out = html(src);
    expect(performance.now() - t0).toBeLessThan(5000);
    expect(out.length).toBeGreaterThan(100000);
  });
});
