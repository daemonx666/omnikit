import type MarkdownIt from "markdown-it";

type Md = InstanceType<typeof MarkdownIt>;

export type ThemeId = "clean" | "warm" | "tech";
export const THEME_IDS: ThemeId[] = ["clean", "warm", "tech"];

export interface WechatOptions {
  theme: ThemeId;
  /** Accent color, `#rgb` or `#rrggbb`. */
  accent: string;
  /** Base font size in px. */
  fontSize: number;
  /** Treat a single newline as a line break. */
  hardBreaks: boolean;
  /** Show the image alt text as a caption under images. */
  imageCaptions: boolean;
  /** Heading of the link list at the end ("参考链接"). */
  footnoteTitle: string;
}

export const DEFAULT_ACCENT: Record<ThemeId, string> = { clean: "#2f6bff", warm: "#c2410c", tech: "#0891b2" };

export const DEFAULT_OPTIONS: WechatOptions = {
  theme: "clean",
  accent: DEFAULT_ACCENT.clean,
  fontSize: 16,
  hardBreaks: false,
  imageCaptions: true,
  footnoteTitle: "参考链接",
};

// ---------- colors ----------

/** Normalize `#rgb` / `#rrggbb` to lowercase `#rrggbb`; anything else gives the fallback. */
export function parseColor(input: string, fallback: string): string {
  const m = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(input.trim());
  if (!m) return fallback;
  let h = m[1].toLowerCase();
  if (h.length === 3) h = h.split("").map((c) => c + c).join("");
  return "#" + h;
}

function rgb(hex: string): [number, number, number] {
  return [parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16)];
}

/** Mix `hex` with white (amount 0 = white, 1 = the color). Solid colors survive WeChat better than rgba. */
export function tint(hex: string, amount: number): string {
  return (
    "#" +
    rgb(hex)
      .map((c) => Math.round(255 - (255 - c) * amount).toString(16).padStart(2, "0"))
      .join("")
  );
}

/** Black or white, whichever is readable on `hex`. */
export function contrastText(hex: string): string {
  const [r, g, b] = rgb(hex).map((c) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.5 ? "#1a1a1a" : "#ffffff";
}

// ---------- styles ----------

interface Palette {
  text: string;
  muted: string;
  line: string;
  codeBg: string;
  codeText: string;
  preBg: string;
  preText: string;
  quoteBg: string;
  quoteText: string;
  sectionBg: string;
  strong: string;
  headFont: string;
}

// Single quotes only: these strings end up inside double-quoted style="" attributes.
const SANS = "-apple-system,BlinkMacSystemFont,'Helvetica Neue','PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif";
const SERIF = "Georgia,'Songti SC','Noto Serif CJK SC','SimSun',serif";
const MONO = "Menlo,Monaco,Consolas,'Courier New',monospace";

function palette(theme: ThemeId, accent: string): Palette {
  switch (theme) {
    case "warm":
      return { text: "#3f3a34", muted: "#8a7f72", line: "#e4d9c6", codeBg: "#f1e8d8", codeText: accent, preBg: "#f6efe2", preText: "#3f3a34", quoteBg: "#f5eddd", quoteText: "#6b5f50", sectionBg: "#fbf7f0", strong: accent, headFont: SERIF };
    case "tech":
      return { text: "#24292f", muted: "#6b7280", line: "#d8dee4", codeBg: tint(accent, 0.12), codeText: accent, preBg: "#0d1117", preText: "#e6edf3", quoteBg: tint(accent, 0.07), quoteText: "#475569", sectionBg: "#ffffff", strong: accent, headFont: SANS };
    default:
      return { text: "#333333", muted: "#888888", line: "#e5e5e5", codeBg: "#f3f4f6", codeText: "#c7254e", preBg: "#f6f8fa", preText: "#24292f", quoteBg: "#f7f7f7", quoteText: "#666666", sectionBg: "#ffffff", strong: "#333333", headFont: SANS };
  }
}

export type StyleMap = Record<string, string>;

/** Inline style for every element the converter emits. WeChat drops <style>, classes and external CSS. */
export function buildStyles(o: WechatOptions): StyleMap {
  const accent = parseColor(o.accent, DEFAULT_ACCENT[o.theme]);
  const p = palette(o.theme, accent);
  const base = Math.min(24, Math.max(12, Math.round(o.fontSize)));
  const px = (k: number) => `${Math.round(base * k)}px`;
  const onAccent = contrastText(accent);
  const heading = `font-family:${p.headFont};font-weight:700;line-height:1.4;`;

  const h: Record<ThemeId, StyleMap> = {
    clean: {
      h1: `${heading}font-size:${px(1.5)};text-align:center;color:${p.text};margin:1.6em 0 1em;padding-bottom:.4em;border-bottom:2px solid ${accent};`,
      h2: `${heading}font-size:${px(1.3)};color:${p.text};margin:1.6em 0 .8em;padding-left:.6em;border-left:4px solid ${accent};`,
      h3: `${heading}font-size:${px(1.15)};color:${accent};margin:1.4em 0 .6em;`,
      h4: `${heading}font-size:${px(1)};color:${p.text};margin:1.2em 0 .5em;`,
    },
    warm: {
      h1: `${heading}font-size:${px(1.5)};text-align:center;color:${accent};margin:1.6em 0 1em;padding-bottom:.4em;border-bottom:1px dashed ${accent};`,
      h2: `${heading}font-size:${px(1.3)};color:${accent};margin:1.6em 0 .8em;padding-bottom:.3em;border-bottom:1px solid ${p.line};`,
      h3: `${heading}font-size:${px(1.15)};color:${p.text};margin:1.4em 0 .6em;`,
      h4: `${heading}font-size:${px(1)};color:${p.text};margin:1.2em 0 .5em;`,
    },
    tech: {
      h1: `${heading}font-size:${px(1.5)};color:${p.text};margin:1.6em 0 1em;padding:.4em .8em;background:${tint(accent, 0.1)};border-left:6px solid ${accent};`,
      h2: `${heading}font-size:${px(1.25)};color:${onAccent};margin:1.6em 0 .8em;padding:.3em .8em;background:${accent};border-radius:4px;`,
      h3: `${heading}font-size:${px(1.1)};color:${accent};margin:1.4em 0 .6em;padding-bottom:.2em;border-bottom:1px dashed ${accent};`,
      h4: `${heading}font-size:${px(1)};color:${p.text};margin:1.2em 0 .5em;`,
    },
  };
  const th = o.theme === "tech" ? `background:${accent};color:${onAccent};` : `background:${tint(accent, 0.12)};color:${p.text};`;

  return {
    section: `font-family:${SANS};font-size:${px(1)};line-height:1.8;color:${p.text};background:${p.sectionBg};padding:12px 16px;word-break:break-word;letter-spacing:.3px;`,
    ...h[o.theme],
    h5: h[o.theme].h4,
    h6: h[o.theme].h4,
    p: `margin:0 0 1em;font-size:${px(1)};line-height:1.8;color:${p.text};`,
    pQuote: `margin:.4em 0;font-size:${px(0.95)};line-height:1.8;color:${p.quoteText};`,
    pItem: `margin:.3em 0;font-size:${px(1)};line-height:1.8;color:${p.text};`,
    blockquote: `margin:1em 0;padding:8px 16px;border-left:4px solid ${accent};background:${p.quoteBg};border-radius:0 6px 6px 0;color:${p.quoteText};`,
    ul: `margin:0 0 1em;padding-left:1.5em;list-style-type:disc;color:${p.text};`,
    ol: `margin:0 0 1em;padding-left:1.5em;list-style-type:decimal;color:${p.text};`,
    li: `margin:.3em 0;font-size:${px(1)};line-height:1.8;color:${p.text};`,
    strong: `font-weight:700;color:${p.strong};`,
    em: `font-style:italic;`,
    del: `text-decoration:line-through;color:${p.muted};`,
    code: `font-family:${MONO};font-size:${px(0.875)};background:${p.codeBg};color:${p.codeText};padding:2px 6px;border-radius:4px;`,
    pre: `margin:1em 0;padding:12px 14px;background:${p.preBg};border-radius:8px;overflow-x:auto;-webkit-overflow-scrolling:touch;`,
    preCode: `display:block;font-family:${MONO};font-size:${px(0.8125)};line-height:1.6;color:${p.preText};white-space:pre;word-break:normal;overflow-x:auto;background:none;padding:0;`,
    table: `border-collapse:collapse;width:100%;font-size:${px(0.9)};line-height:1.6;color:${p.text};`,
    tableWrap: `margin:1em 0;overflow-x:auto;`,
    tr: `border:0;`,
    th: `${th}border:1px solid ${p.line};padding:6px 12px;font-weight:700;text-align:left;`,
    td: `border:1px solid ${p.line};padding:6px 12px;text-align:left;`,
    img: `display:block;max-width:100%;height:auto;margin:1em auto;border-radius:6px;`,
    caption: `display:block;text-align:center;font-size:${px(0.8125)};color:${p.muted};margin:-.6em 0 1em;`,
    hr: `border:0;border-top:1px solid ${p.line};margin:1.6em 0;`,
    link: `color:${accent};border-bottom:1px solid ${accent};`,
    sup: `font-size:${px(0.7)};color:${accent};line-height:1;`,
    footWrap: `margin-top:2em;padding-top:1em;border-top:1px dashed ${p.line};`,
    footTitle: `margin:0 0 .6em;font-size:${px(0.95)};font-weight:700;color:${p.text};`,
    footList: `margin:0;padding-left:1.6em;font-size:${px(0.8125)};line-height:1.7;color:${p.muted};word-break:break-all;`,
    footItem: `margin:.2em 0;`,
  };
}

// ---------- markdown-it integration ----------

interface Env {
  links: { url: string; text: string }[];
  stack: string[];
}

const EXTERNAL = /^https?:\/\//i;

function linkAndTaskRule(md: Md, st: StyleMap) {
  return (state: { tokens: any[]; Token: any; env: Env }) => {
    const env = state.env;
    for (let i = 0; i < state.tokens.length; i++) {
      const tok = state.tokens[i];
      // task list markers -> ☐ / ☑ (checkboxes do not survive the WeChat editor)
      if (tok.type === "inline" && i >= 2 && state.tokens[i - 1].type === "paragraph_open" && state.tokens[i - 2].type === "list_item_open") {
        const first = tok.children?.[0];
        const m = first && first.type === "text" ? /^\[([ xX])\][ \t]+/.exec(first.content) : null;
        if (m) first.content = (m[1] === " " ? "☐ " : "☑ ") + first.content.slice(m[0].length);
      }
      if (tok.type !== "inline" || !tok.children) continue;
      const kids = tok.children;
      for (let j = 0; j < kids.length; j++) {
        if (kids[j].type !== "link_open") continue;
        const href: string = kids[j].attrGet("href") ?? "";
        let end = j + 1;
        while (end < kids.length && kids[end].type !== "link_close") end++;
        let text = "";
        for (let k = j + 1; k < end; k++) {
          if (kids[k].type === "text" || kids[k].type === "code_inline") text += kids[k].content;
          else if (kids[k].type === "image") text += kids[k].content;
        }
        const open = new state.Token("html_inline", "", 0);
        const close = new state.Token("html_inline", "", 0);
        open.content = `<span style="${st.link}">`;
        const sameAsUrl = text.trim() === href || text.trim() === href.replace(/^https?:\/\//i, "");
        if (EXTERNAL.test(href) && !sameAsUrl) {
          let n = env.links.findIndex((l) => l.url === href) + 1;
          if (!n) n = env.links.push({ url: href, text: text.trim() || href });
          close.content = `</span><sup style="${st.sup}">[${n}]</sup>`;
        } else close.content = "</span>";
        kids[j] = open;
        if (end < kids.length) kids[end] = close;
        j = end;
      }
    }
    void md;
  };
}

function wechatMarkdownIt(ctor: typeof MarkdownIt, o: WechatOptions, st: StyleMap): Md {
  const md = new ctor({ html: false, linkify: true, breaks: o.hardBreaks });
  const esc = md.utils.escapeHtml;
  type Rule = (tokens: any[], i: number, opts: unknown, env: Env) => string;
  const r = md.renderer.rules as unknown as Record<string, Rule>;

  md.core.ruler.push("wechat-links", linkAndTaskRule(md, st) as never);

  r.heading_open = (tokens, i) => `<${tokens[i].tag} style="${st[tokens[i].tag] ?? st.h4}">`;
  r.paragraph_open = (tokens, i, _opt, env: Env) => {
    if (tokens[i].hidden) return "";
    const top = env.stack[env.stack.length - 1];
    return `<p style="${top === "quote" ? st.pQuote : top === "item" ? st.pItem : st.p}">`;
  };
  r.blockquote_open = (_t, _i, _o, env: Env) => (env.stack.push("quote"), `<blockquote style="${st.blockquote}">`);
  r.blockquote_close = (_t, _i, _o, env: Env) => (env.stack.pop(), "</blockquote>");
  r.bullet_list_open = () => `<ul style="${st.ul}">`;
  r.ordered_list_open = (tokens, i) => {
    const start = tokens[i].attrGet("start");
    return `<ol${start ? ` start="${esc(String(start))}"` : ""} style="${st.ol}">`;
  };
  r.list_item_open = (_t, _i, _o, env: Env) => (env.stack.push("item"), `<li style="${st.li}">`);
  r.list_item_close = (_t, _i, _o, env: Env) => (env.stack.pop(), "</li>");
  r.strong_open = () => `<strong style="${st.strong}">`;
  r.em_open = () => `<em style="${st.em}">`;
  r.s_open = () => `<del style="${st.del}">`;
  r.s_close = () => "</del>";
  r.code_inline = (tokens, i) => `<code style="${st.code}">${esc(tokens[i].content)}</code>`;
  const block = (tokens: any[], i: number) =>
    `<pre style="${st.pre}"><code style="${st.preCode}">${esc(tokens[i].content.replace(/\n$/, ""))}</code></pre>\n`;
  r.fence = block;
  r.code_block = block;
  r.hr = () => `<hr style="${st.hr}">\n`;
  r.table_open = () => `<section style="${st.tableWrap}"><table style="${st.table}">`;
  r.table_close = () => "</table></section>\n";
  r.tr_open = () => `<tr style="${st.tr}">`;
  const cell = (kind: "th" | "td") => (tokens: any[], i: number) => {
    const align = /text-align:(left|center|right)/.exec(tokens[i].attrGet("style") ?? "")?.[1];
    return `<${kind} style="${st[kind]}${align ? `text-align:${align};` : ""}">`;
  };
  r.th_open = cell("th");
  r.td_open = cell("td");
  r.image = (tokens, i) => {
    const t = tokens[i];
    const src = String(t.attrGet("src") ?? "");
    const alt: string = t.content;
    const title = t.attrGet("title") === null ? "" : String(t.attrGet("title"));
    const img = `<img src="${esc(src)}" alt="${esc(alt)}"${title ? ` title="${esc(title)}"` : ""} style="${st.img}">`;
    return o.imageCaptions && alt ? `${img}<span style="${st.caption}">${esc(alt)}</span>` : img;
  };
  r.softbreak = () => (o.hardBreaks ? "<br>\n" : "\n");
  r.hardbreak = () => "<br>\n";
  return md;
}

export interface Converter {
  convert(src: string, options: Partial<WechatOptions>): string;
}

/** Build a converter around a markdown-it constructor (injected so the library can be loaded lazily). */
export function createConverter(ctor: typeof MarkdownIt): Converter {
  return {
    convert(src, options) {
      const o: WechatOptions = { ...DEFAULT_OPTIONS, ...options };
      o.accent = parseColor(o.accent, DEFAULT_ACCENT[o.theme]);
      if (!src.trim()) return "";
      const st = buildStyles(o);
      const md = wechatMarkdownIt(ctor, o, st);
      const env: Env = { links: [], stack: [] };
      let body = md.render(src, env as never);
      if (env.links.length) {
        const esc = md.utils.escapeHtml;
        const items = env.links
          .map((l) => `<li style="${st.footItem}">${esc(l.text)}: ${esc(l.url)}</li>`)
          .join("\n");
        body += `<section style="${st.footWrap}"><p style="${st.footTitle}">${esc(o.footnoteTitle)}</p><ol style="${st.footList}">\n${items}\n</ol></section>\n`;
      }
      return `<section style="${st.section}">\n${body}</section>`;
    },
  };
}

/** Load markdown-it and DOMPurify lazily; the result is sanitized (inline styles are kept). */
export async function loadConverter(): Promise<Converter> {
  const [{ default: MarkdownItCtor }, { default: DOMPurify }] = await Promise.all([import("markdown-it"), import("dompurify")]);
  const conv = createConverter(MarkdownItCtor);
  const purify = DOMPurify(window);
  return {
    convert(src, options) {
      return purify.sanitize(conv.convert(src, options), { USE_PROFILES: { html: true } });
    },
  };
}
