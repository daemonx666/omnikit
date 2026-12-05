import MarkdownIt from "markdown-it";
import { describe, expect, it } from "vitest";
import { createMarkdownIt } from "./render";
import { applyFormat, type Placeholders } from "./format";
import { DRAFT_LIMIT, loadDraft, saveDraft, type StorageLike } from "./draft";
import { baseName, escapeHtml, standaloneHtml, titleFromMarkdown } from "./exporthtml";

const md = createMarkdownIt(MarkdownIt);

describe("render", () => {
  it("renders GFM tables", () => {
    const html = md.render("| a | b |\n| --- | --- |\n| 1 | 2 |\n");
    expect(html).toContain("<table>");
    expect(html).toContain("<th>a</th>");
    expect(html).toContain("<td>2</td>");
  });
  it("renders fenced code with language class", () => {
    expect(md.render("```js\nconst a = 1;\n```")).toContain('<code class="language-js">');
  });
  it("renders task lists", () => {
    const html = md.render("- [ ] todo\n- [x] done\n- plain\n");
    expect(html).toContain('<ul class="task-list">');
    expect(html).toContain('<li class="task-list-item"><input type="checkbox" disabled> todo');
    expect(html).toContain('<input type="checkbox" disabled checked> done');
    expect(html).toContain("<li>plain</li>");
  });
  it("does not pass raw HTML through and strikes through", () => {
    expect(md.render("<script>alert(1)</script>")).toContain("&lt;script&gt;");
    expect(md.render("~~x~~")).toContain("<s>x</s>");
  });
  it("autolinks and keeps CJK text", () => {
    expect(md.render("见 https://omnikit.app 中文")).toContain('<a href="https://omnikit.app">');
  });
  it("renders a big document quickly", () => {
    const src = "# Title\n\n" + "Some **bold** text with `code` and [link](https://a.com).\n\n".repeat(20000);
    const t0 = performance.now();
    md.render(src);
    expect(performance.now() - t0).toBeLessThan(5000);
  });
});

const ph: Placeholders = { text: "text", link: "url", col: "Col" };
const sel = (e: { value: string; start: number; end: number }) => e.value.slice(e.start, e.end);

describe("toolbar formatting", () => {
  it("wraps and unwraps bold / italic / code", () => {
    let e = applyFormat("bold", "hello world", 6, 11, ph);
    expect(e.value).toBe("hello **world**");
    expect(sel(e)).toBe("world");
    e = applyFormat("bold", e.value, e.start, e.end, ph);
    expect(e.value).toBe("hello world");
    e = applyFormat("italic", "a b", 2, 3, ph);
    expect(e.value).toBe("a *b*");
    e = applyFormat("code", "a b", 2, 3, ph);
    expect(e.value).toBe("a `b`");
    e = applyFormat("bold", "**x**", 0, 5, ph); // selection includes marks
    expect(e.value).toBe("x");
  });
  it("inserts a placeholder when nothing is selected", () => {
    const e = applyFormat("bold", "ab", 1, 1, ph);
    expect(e.value).toBe("a**text**b");
    expect(sel(e)).toBe("text");
  });
  it("does not mistake bold for italic", () => {
    const e = applyFormat("italic", "**x**", 2, 3, ph);
    expect(e.value).toBe("***x***");
  });
  it("cycles heading levels", () => {
    let e = applyFormat("heading", "title", 0, 0, ph);
    expect(e.value).toBe("# title");
    e = applyFormat("heading", e.value, e.start, e.end, ph);
    expect(e.value).toBe("## title");
    e = applyFormat("heading", "###### x", 0, 0, ph);
    expect(e.value).toBe("x");
    e = applyFormat("heading", "a\nb", 3, 3, ph);
    expect(e.value).toBe("a\n# b");
  });
  it("makes links", () => {
    let e = applyFormat("link", "see docs", 4, 8, ph);
    expect(e.value).toBe("see [docs](url)");
    expect(sel(e)).toBe("url");
    e = applyFormat("link", "https://a.com", 0, 13, ph);
    expect(e.value).toBe("[text](https://a.com)");
    expect(sel(e)).toBe("text");
    e = applyFormat("link", "", 0, 0, ph);
    expect(e.value).toBe("[text](url)");
  });
  it("makes fenced code for multi-line selections", () => {
    const e = applyFormat("code", "a\nb", 0, 3, ph);
    expect(e.value).toBe("```\na\nb\n```");
  });
  it("toggles list and quote prefixes on every selected line", () => {
    let e = applyFormat("ul", "a\nb\nc", 0, 5, ph);
    expect(e.value).toBe("- a\n- b\n- c");
    e = applyFormat("ul", e.value, e.start, e.end, ph);
    expect(e.value).toBe("a\nb\nc");
    e = applyFormat("quote", "x\ny", 2, 3, ph);
    expect(e.value).toBe("x\n> y");
  });
  it("inserts a table on its own line", () => {
    const e = applyFormat("table", "intro", 5, 5, ph);
    expect(e.value).toBe("intro\n| Col 1 | Col 2 | Col 3 |\n| --- | --- | --- |\n|  |  |  |\n");
    expect(sel(e)).toBe("Col 1");
    expect(applyFormat("table", "", 0, 0, ph).value.startsWith("| Col 1")).toBe(true);
  });
});

function memory(): StorageLike & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v), removeItem: (k) => void data.delete(k) };
}

describe("draft storage", () => {
  it("saves and loads", () => {
    const s = memory();
    expect(saveDraft("# hi", s, "k")).toBe("saved");
    expect(loadDraft(s, "k")).toBe("# hi");
    expect(saveDraft("", s, "k")).toBe("saved");
    expect(loadDraft(s, "k")).toBe("");
  });
  it("refuses drafts above the cap and keeps the old one", () => {
    const s = memory();
    saveDraft("old", s, "k");
    expect(saveDraft("x".repeat(DRAFT_LIMIT + 1), s, "k")).toBe("too-large");
    expect(loadDraft(s, "k")).toBe("old");
    expect(saveDraft("x".repeat(DRAFT_LIMIT), s, "k")).toBe("saved");
  });
  it("reports storage failures", () => {
    const s = memory();
    s.setItem = () => {
      throw new Error("quota");
    };
    expect(saveDraft("a", s, "k")).toBe("failed");
  });
});

describe("html export", () => {
  it("builds a standalone document with embedded CSS and escaped title", () => {
    const html = standaloneHtml({ title: 'A <b> & "c"', body: "<p>x</p>", lang: "zh-CN" });
    expect(html).toContain("<!DOCTYPE html>");
    expect(html).toContain("<style>");
    expect(html).toContain("<title>A &lt;b&gt; &amp; &quot;c&quot;</title>");
    expect(html).toContain("<p>x</p>");
    expect(html).not.toMatch(/<link[^>]+stylesheet/);
  });
  it("finds the title", () => {
    expect(titleFromMarkdown("intro\n# Hello **World**\ntext", "x")).toBe("Hello World");
    expect(titleFromMarkdown("```\n# not\n```\ntext", "fallback")).toBe("fallback");
    expect(titleFromMarkdown("", "fallback")).toBe("fallback");
  });
  it("makes safe file names", () => {
    expect(baseName("notes.md", "doc")).toBe("notes");
    expect(baseName("a/b:c.markdown", "doc")).toBe("a_b_c");
    expect(baseName("", "doc")).toBe("doc");
    expect(escapeHtml("<&>")).toBe("&lt;&amp;&gt;");
  });
});
