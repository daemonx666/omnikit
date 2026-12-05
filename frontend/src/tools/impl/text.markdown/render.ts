import type MarkdownIt from "markdown-it";

type Md = InstanceType<typeof MarkdownIt>;

/** GitHub-style task list items: `- [ ] todo` and `- [x] done` become disabled checkboxes. */
export function taskLists(md: Md): void {
  md.core.ruler.after("inline", "task-lists", (state) => {
    const tokens = state.tokens;
    for (let i = 2; i < tokens.length; i++) {
      const inline = tokens[i];
      if (inline.type !== "inline" || tokens[i - 1].type !== "paragraph_open" || tokens[i - 2].type !== "list_item_open") continue;
      const first = inline.children?.[0];
      const m = first && first.type === "text" ? /^\[([ xX])\][ \t]+/.exec(first.content) : null;
      if (!m || !first) continue;
      const checkbox = new state.Token("html_inline", "", 0);
      checkbox.content = `<input type="checkbox" disabled${m[1] === " " ? "" : " checked"}> `;
      first.content = first.content.slice(m[0].length);
      inline.children!.unshift(checkbox);
      tokens[i - 2].attrSet("class", "task-list-item");
      for (let j = i - 3; j >= 0; j--) {
        if (tokens[j].type === "bullet_list_open" || tokens[j].type === "ordered_list_open") {
          tokens[j].attrSet("class", "task-list");
          break;
        }
      }
    }
  });
}

/** Configure a markdown-it instance: raw HTML off, tables, strikethrough, autolinks, task lists. */
export function createMarkdownIt(ctor: typeof MarkdownIt): Md {
  const md = new ctor({ html: false, linkify: true, typographer: false, breaks: false });
  md.use(taskLists);
  return md;
}

export interface MarkdownLib {
  /** Markdown -> sanitized HTML. `remoteImages: false` removes the src of http(s) images (used by the editor preview). */
  render(src: string, opts?: { remoteImages?: boolean }): string;
}

/** Load markdown-it and DOMPurify on first use so app startup stays fast. */
export async function loadMarkdown(): Promise<MarkdownLib> {
  const [{ default: MarkdownItCtor }, { default: DOMPurify }] = await Promise.all([import("markdown-it"), import("dompurify")]);
  const md = createMarkdownIt(MarkdownItCtor);
  const purify = DOMPurify(window);
  return {
    render(src, opts) {
      const remoteImages = opts?.remoteImages ?? true;
      const html = md.render(src);
      const hook = (node: Element) => {
        if (node.tagName === "IMG") {
          const s = node.getAttribute("src") ?? "";
          if (!remoteImages && /^(https?:)?\/\//i.test(s)) {
            node.setAttribute("data-blocked-src", s);
            node.removeAttribute("src");
            node.setAttribute("class", "blocked-img");
          }
        }
        if (node.tagName === "A") node.setAttribute("rel", "noopener noreferrer");
      };
      purify.addHook("afterSanitizeAttributes", hook);
      try {
        return purify.sanitize(html, { USE_PROFILES: { html: true } });
      } finally {
        purify.removeHook("afterSanitizeAttributes");
      }
    },
  };
}
