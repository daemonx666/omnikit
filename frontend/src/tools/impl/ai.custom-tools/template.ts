// Prompt templates for custom AI tools: {{variable}} placeholders, validation,
// import/export and the built-in starting points. Pure functions (no Vue).
import type { AICustomTool, AIVariable } from "../../../../bindings/github.com/daemonx666/omnikit/internal/settings/models";

export type { AICustomTool, AIVariable };
export type VarKind = "text" | "textarea" | "select";
export const KINDS: VarKind[] = ["text", "textarea", "select"];

export const LIMITS = { tools: 100, name: 60, description: 200, system: 8000, prompt: 20000, variables: 12, label: 60, option: 100, options: 50, value: 200000 };

/** `{{name}}`, or `\{{name}}` to write the braces literally. Names: letters, digits, `_` and `-`, starting with a letter or `_`. */
const PLACEHOLDER = /(\\)?\{\{\s*([\p{L}_][\p{L}\p{N}_-]*)\s*\}\}/gu;
export const VAR_NAME = /^[\p{L}_][\p{L}\p{N}_-]*$/u;

/** Variable names used in a template, in order of first use (escaped placeholders are ignored). */
export function extractVariables(text: string): string[] {
  const seen: string[] = [];
  for (const m of text.matchAll(PLACEHOLDER)) if (!m[1] && !seen.includes(m[2])) seen.push(m[2]);
  return seen;
}

/**
 * Fill placeholders in one pass: a value is inserted as it is and never searched
 * for placeholders again, so user text containing `{{x}}` stays text. Unknown
 * names are left as written; `\{{name}}` becomes the literal `{{name}}`.
 */
export function fillTemplate(text: string, values: Record<string, string>): string {
  return text.replace(PLACEHOLDER, (whole, esc: string | undefined, name: string) => {
    if (esc) return whole.slice(1);
    return Object.prototype.hasOwnProperty.call(values, name) ? values[name] : whole;
  });
}

/** Initial form values: each variable's default (a select falls back to its first option). */
export function defaultValues(vars: readonly AIVariable[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const v of vars) out[v.name] = v.default || (v.kind === "select" ? (v.options?.[0] ?? "") : "");
  return out;
}

/** The system prompt and user prompt for a run. */
export function buildPrompt(tool: Pick<AICustomTool, "system" | "prompt" | "variables">, values: Record<string, string>) {
  return { system: fillTemplate(tool.system ?? "", values).trim(), prompt: fillTemplate(tool.prompt ?? "", values).trim() };
}

/** Variables that appear in the prompts but are not declared. */
export function undeclared(tool: Pick<AICustomTool, "system" | "prompt" | "variables">): string[] {
  const declared = new Set((tool.variables ?? []).map((v) => v.name));
  return [...new Set([...extractVariables(tool.system ?? ""), ...extractVariables(tool.prompt ?? "")])].filter((n) => !declared.has(n));
}

/** A new variable for a name, with a readable label. */
export const newVariable = (name: string, kind: VarKind = "text"): AIVariable => ({ name, label: name, kind, options: [], default: "" });

// ---- ids ----

const SLUG = /^[a-z0-9][a-z0-9-]{0,39}$/;
export const isSlug = (s: string) => SLUG.test(s);

/** An id from a name (ASCII letters and digits only; "tool" when there are none), unique among `taken`. */
export function slugify(name: string, taken: Iterable<string> = []): string {
  const used = new Set(taken);
  let base = name
    .normalize("NFKD")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 32)
    .replace(/-+$/g, "");
  if (!base) base = "tool";
  let id = base;
  for (let n = 2; used.has(id); n++) id = `${base.slice(0, 36)}-${n}`;
  return id;
}

// ---- validation ----

export type ProblemCode = "name" | "id" | "prompt" | "varName" | "varDup" | "varKind" | "varOptions" | "tooLong" | "tooMany";
export interface Problem {
  code: ProblemCode;
  /** Variable name or field the problem is about. */
  at?: string;
}

/** Problems that make a tool unusable. An empty list means it can be saved. */
export function validateTool(tool: AICustomTool, opts: { requireId?: boolean } = {}): Problem[] {
  const p: Problem[] = [];
  if (!tool.name?.trim()) p.push({ code: "name" });
  else if (tool.name.trim().length > LIMITS.name) p.push({ code: "tooLong", at: "name" });
  if (opts.requireId && !isSlug(tool.id)) p.push({ code: "id" });
  if (!tool.prompt?.trim()) p.push({ code: "prompt" });
  if ((tool.prompt?.length ?? 0) > LIMITS.prompt) p.push({ code: "tooLong", at: "prompt" });
  if ((tool.system?.length ?? 0) > LIMITS.system) p.push({ code: "tooLong", at: "system" });
  if ((tool.description?.length ?? 0) > LIMITS.description) p.push({ code: "tooLong", at: "description" });
  const vars = tool.variables ?? [];
  if (vars.length > LIMITS.variables) p.push({ code: "tooMany" });
  const seen = new Set<string>();
  for (const v of vars) {
    if (!VAR_NAME.test(v.name ?? "")) p.push({ code: "varName", at: v.name });
    else if (seen.has(v.name)) p.push({ code: "varDup", at: v.name });
    seen.add(v.name);
    if (!KINDS.includes(v.kind as VarKind)) p.push({ code: "varKind", at: v.name });
    else if (v.kind === "select" && !(v.options ?? []).some((o) => o.trim())) p.push({ code: "varOptions", at: v.name });
  }
  return p;
}

// ---- cleaning, import and export ----

const str = (v: unknown, max: number) => (typeof v === "string" ? v.trim().slice(0, max) : "");
const firstGrapheme = (s: string) => {
  const t = s.trim();
  if (!t) return "";
  const seg = (Intl as { Segmenter?: typeof Intl.Segmenter }).Segmenter;
  return seg ? ([...new seg(undefined, { granularity: "grapheme" }).segment(t)][0]?.segment ?? "") : Array.from(t)[0];
};

function cleanVariable(raw: unknown): AIVariable | null {
  if (!raw || typeof raw !== "object") return null;
  const r = raw as Record<string, unknown>;
  const name = str(r.name, 40);
  if (!VAR_NAME.test(name)) return null;
  const kind = KINDS.includes(r.kind as VarKind) ? (r.kind as VarKind) : "text";
  const options = Array.isArray(r.options)
    ? [...new Set(r.options.filter((o): o is string => typeof o === "string").map((o) => o.trim().slice(0, LIMITS.option)).filter(Boolean))].slice(0, LIMITS.options)
    : [];
  return { name, label: str(r.label, LIMITS.label) || name, kind, options: kind === "select" ? options : [], default: typeof r.default === "string" ? r.default.slice(0, LIMITS.value) : "" };
}

/** Turn untrusted data into a tool (without an id check); null when it is not a tool. The model is never imported. */
export function cleanTool(raw: unknown): AICustomTool | null {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
  const r = raw as Record<string, unknown>;
  const name = str(r.name, LIMITS.name);
  const prompt = typeof r.prompt === "string" ? r.prompt.slice(0, LIMITS.prompt) : "";
  if (!name || !prompt.trim()) return null;
  const names = new Set<string>();
  const variables: AIVariable[] = [];
  for (const v of Array.isArray(r.variables) ? r.variables : []) {
    const c = cleanVariable(v);
    if (c && !names.has(c.name) && variables.length < LIMITS.variables) {
      names.add(c.name);
      variables.push(c);
    }
  }
  return {
    id: str(r.id, 40),
    name,
    description: str(r.description, LIMITS.description),
    icon: firstGrapheme(str(r.icon, 16)),
    system: typeof r.system === "string" ? r.system.slice(0, LIMITS.system) : "",
    prompt,
    variables,
    model: { provider: "", model: "" },
  };
}

export const EXPORT_KIND = "omnikit-ai-tools";

/** JSON for a file. The model choice is left out: providers differ between computers. */
export function exportTools(tools: readonly AICustomTool[]): string {
  const list = tools.map((t) => ({ id: t.id, name: t.name, description: t.description, icon: t.icon, system: t.system, prompt: t.prompt, variables: t.variables ?? [] }));
  return JSON.stringify({ kind: EXPORT_KIND, version: 1, tools: list }, null, 2) + "\n";
}

export interface ImportResult {
  tools: AICustomTool[];
  /** Number of entries that were not valid tools. */
  skipped: number;
  /** Set when the whole text is unusable: "json" (not JSON), "shape" (no tools found), "tooMany". */
  error?: "json" | "shape" | "tooMany";
}

/**
 * Read an exported file (or a bare array / single tool). Imported tools never replace
 * existing ones: an id that is invalid or already taken gets a new one.
 */
export function parseImport(text: string, existingIds: Iterable<string> = [], existingCount = 0): ImportResult {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return { tools: [], skipped: 0, error: "json" };
  }
  const list: unknown[] | null = Array.isArray(data)
    ? data
    : data && typeof data === "object" && Array.isArray((data as { tools?: unknown }).tools)
      ? (data as { tools: unknown[] }).tools
      : data && typeof data === "object" && "prompt" in data
        ? [data]
        : null;
  if (!list) return { tools: [], skipped: 0, error: "shape" };
  if (existingCount + list.length > LIMITS.tools) return { tools: [], skipped: 0, error: "tooMany" };
  const taken = new Set(existingIds);
  const tools: AICustomTool[] = [];
  let skipped = 0;
  for (const raw of list) {
    const t = cleanTool(raw);
    if (!t || validateTool(t).length) {
      skipped++;
      continue;
    }
    t.id = isSlug(t.id) && !taken.has(t.id) ? t.id : slugify(t.id || t.name, taken);
    taken.add(t.id);
    tools.push(t);
  }
  if (!tools.length && !skipped) return { tools, skipped, error: "shape" };
  return { tools, skipped };
}

// ---- built-in templates ----

export interface Template {
  key: string;
  tool: Omit<AICustomTool, "id" | "model">;
}

const v = (name: string, label: string, kind: VarKind, extra: Partial<AIVariable> = {}): AIVariable => ({ name, label, kind, options: [], default: "", ...extra });

/** Starting points, in the UI language. They are copied into the user's own list, not shared. */
export function builtinTemplates(locale: "zh-CN" | "en"): Template[] {
  if (locale === "en") {
    return [
      {
        key: "weekly",
        tool: {
          name: "Weekly report",
          description: "Turn rough notes into a clear weekly report",
          icon: "📝",
          system: "You are an experienced professional who writes clear, factual weekly reports. Do not invent achievements that are not in the notes.",
          prompt: "Write a weekly report from my notes.\n\nDone this week:\n{{done}}\n\nPlan for next week:\n{{plan}}\n\nTone: {{tone}}.\nUse short sections: Highlights, Progress, Risks / blockers, Next week.",
          variables: [v("done", "Done this week", "textarea"), v("plan", "Next week", "textarea"), v("tone", "Tone", "select", { options: ["concise", "formal", "friendly"], default: "concise" })],
        },
      },
      {
        key: "headlines",
        tool: {
          name: "Headline ideas",
          description: "Several headline options for a topic or draft",
          icon: "💡",
          system: "You are a headline writer. Offer varied options, each under 20 words, with no clickbait that misrepresents the content.",
          prompt: "Give me {{count}} headline ideas for the following, in the style of {{style}}.\n\n{{topic}}",
          variables: [v("topic", "Topic or draft", "textarea"), v("style", "Style", "select", { options: ["news", "blog post", "social media", "newsletter"], default: "blog post" }), v("count", "How many", "text", { default: "8" })],
        },
      },
      {
        key: "explain-code",
        tool: {
          name: "Explain code",
          description: "Explain what a piece of code does, step by step",
          icon: "🧑‍💻",
          system: "You are a patient senior engineer. Explain accurately; if something is unclear from the snippet alone, say so instead of guessing.",
          prompt: "Explain this {{language}} code for {{level}}. Start with a one-sentence summary, then go through it step by step, and mention any bugs or risks you notice.\n\n```\n{{code}}\n```",
          variables: [v("code", "Code", "textarea"), v("language", "Language (optional)", "text", { default: "" }), v("level", "Reader", "select", { options: ["a beginner", "an experienced developer"], default: "a beginner" })],
        },
      },
      {
        key: "email",
        tool: {
          name: "Email reply",
          description: "Draft a reply to an email",
          icon: "✉️",
          system: "You write polite, direct emails. Keep them short and never promise anything the user did not ask for.",
          prompt: "Draft a reply to this email.\n\nEmail:\n{{email}}\n\nWhat I want to say: {{intent}}\nTone: {{tone}}",
          variables: [v("email", "Email received", "textarea"), v("intent", "What to say", "text"), v("tone", "Tone", "select", { options: ["neutral", "warm", "formal"], default: "neutral" })],
        },
      },
    ];
  }
  return [
    {
      key: "weekly",
      tool: {
        name: "写周报",
        description: "把零散的工作记录整理成条理清晰的周报",
        icon: "📝",
        system: "你是经验丰富的职场写作助手，擅长写清晰、务实的周报。不要编造记录里没有的成果。用用户使用的语言回答。",
        prompt: "请根据我的记录写一份周报。\n\n本周完成：\n{{done}}\n\n下周计划：\n{{plan}}\n\n风格：{{tone}}。\n请分成几个简短的小节：本周亮点、工作进展、风险与阻塞、下周计划。",
        variables: [v("done", "本周完成", "textarea"), v("plan", "下周计划", "textarea"), v("tone", "风格", "select", { options: ["简洁", "正式", "轻松"], default: "简洁" })],
      },
    },
    {
      key: "headlines",
      tool: {
        name: "起标题",
        description: "为主题或草稿给出多个标题方案",
        icon: "💡",
        system: "你是资深标题编辑。给出风格多样的方案，每个不超过 20 个字，不要为了吸引点击而歪曲内容。用用户使用的语言回答。",
        prompt: "请为下面的内容起 {{count}} 个标题，风格：{{style}}。\n\n{{topic}}",
        variables: [v("topic", "主题或草稿", "textarea"), v("style", "风格", "select", { options: ["新闻", "公众号文章", "小红书", "技术博客"], default: "公众号文章" }), v("count", "数量", "text", { default: "8" })],
      },
    },
    {
      key: "explain-code",
      tool: {
        name: "代码解释",
        description: "逐步解释一段代码在做什么",
        icon: "🧑‍💻",
        system: "你是耐心的资深工程师。解释要准确；只看片段无法确定的地方请直说，不要猜。用用户使用的语言回答。",
        prompt: "请向{{level}}解释下面这段 {{language}} 代码。先用一句话概括，再逐步讲解，并指出你发现的问题或风险。\n\n```\n{{code}}\n```",
        variables: [v("code", "代码", "textarea"), v("language", "语言（可不填）", "text"), v("level", "读者", "select", { options: ["初学者", "有经验的开发者"], default: "初学者" })],
      },
    },
    {
      key: "email",
      tool: {
        name: "邮件回复",
        description: "起草一封回信",
        icon: "✉️",
        system: "你写礼貌、直接的邮件，保持简短，不要替用户做他没有要求的承诺。用用户使用的语言回答。",
        prompt: "请起草对下面这封邮件的回复。\n\n收到的邮件：\n{{email}}\n\n我想表达：{{intent}}\n语气：{{tone}}",
        variables: [v("email", "收到的邮件", "textarea"), v("intent", "想表达的内容", "text"), v("tone", "语气", "select", { options: ["中性", "亲切", "正式"], default: "中性" })],
      },
    },
  ];
}

/** A template as a new tool (the id is assigned by the caller). */
export const fromTemplate = (tpl: Template): AICustomTool => ({ ...structuredClone(tpl.tool), id: "", model: { provider: "", model: "" } });
