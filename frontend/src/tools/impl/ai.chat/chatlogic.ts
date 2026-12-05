// Pure helpers for ai.chat: context budget, request building, titles, image-support hint.
import type { Message } from "../../toolkit/ai";
import type { AiChatMessage } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aitools/models";

export type ChatMsg = AiChatMessage;

/** Rough token count: CJK characters count about one token each, other text about 4 characters per token. */
export function estimateTokens(text: string): number {
  let cjk = 0;
  for (const ch of text) if (/[⺀-鿿가-힯＀-￯]/.test(ch)) cjk++;
  return cjk + Math.ceil((text.length - cjk) / 4);
}

/** Estimated cost of one image part. */
export const IMAGE_TOKENS = 850;

/** A text file quoted into a message. */
export function fileBlock(name: string, text: string): string {
  return `<file name="${name.replace(/"/g, "'")}">\n${text}\n</file>`;
}

/** The text sent for a stored message: quoted files first, then what the user typed. */
export function messageText(m: ChatMsg): string {
  const files = (m.files ?? []).filter((f) => f.text).map((f) => fileBlock(f.name, f.text ?? ""));
  return [...files, m.text].filter((s) => s !== "").join("\n\n");
}

export function messageTokens(m: ChatMsg): number {
  return estimateTokens(messageText(m)) + (m.images?.length ?? 0) * IMAGE_TOKENS + 4;
}

/** Messages that are sent as history: failed or empty assistant turns are skipped (a reply the user stopped is kept). */
export const sendable = (msgs: ChatMsg[]) => msgs.filter((m) => m.role === "user" || (m.text.trim() !== "" && (!m.error || m.error === "AI_CANCELLED")));

export interface Built {
  messages: Message[];
  /** Number of older messages left out because of the budget. */
  dropped: number;
  /** Estimated tokens of the messages kept. */
  tokens: number;
  /** The newest message alone is over the budget (it is sent anyway). */
  oversize: boolean;
}

function toMessage(m: ChatMsg): Message {
  const content: Message["content"] = [{ type: "text", text: messageText(m) }];
  if (m.role === "user") for (const image of m.images ?? []) content.push({ type: "image", image });
  return { role: m.role, content };
}

/**
 * Turn the conversation into request messages, keeping the newest turns that fit in `budget`
 * (estimated tokens). The kept history always starts with a user message.
 */
export function buildRequestMessages(msgs: ChatMsg[], budget: number): Built {
  const all = sendable(msgs);
  let start = all.length;
  let total = 0;
  for (let i = all.length - 1; i >= 0; i--) {
    const c = messageTokens(all[i]);
    if (total + c > budget && start < all.length) break;
    total += c;
    start = i;
  }
  while (start < all.length - 1 && all[start].role !== "user") start++;
  const kept = all.slice(start);
  return {
    messages: kept.map(toMessage),
    dropped: start,
    tokens: kept.reduce((n, m) => n + messageTokens(m), 0),
    oversize: kept.length === 1 && messageTokens(kept[0]) > budget,
  };
}

/** Context budgets offered in the UI (estimated tokens). */
export const BUDGETS = [8_000, 24_000, 64_000, 128_000];
export const DEFAULT_BUDGET = 24_000;

/** Conversation title from the first message: first non-empty line, shortened. */
export function autoTitle(text: string, max = 28): string {
  const line = text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .find(Boolean);
  if (!line) return "";
  const chars = Array.from(line);
  return chars.length > max ? chars.slice(0, max).join("") + "…" : line;
}

/** Model names that are known to take images. Unknown names get a warning, not a block. */
const VISION = /gpt-4o|gpt-4\.1|gpt-4\.5|gpt-4-turbo|gpt-5|o[134](-|$)|claude|gemini|gemma-3|pixtral|llava|vision|-vl|vl-|qwen.*omni|glm-4\.?\dv|glm-4v|minicpm-v|internvl|llama-?3\.2.*(11b|90b)|llama-?4|kimi-(k2\.5|vl)|moonshot-v1-.*vision|mistral-(small|medium)-3|grok-(4|vision)/i;

export const likelySupportsImages = (model: string) => VISION.test(model);

/** Image extensions that can be attached, with their MIME types. */
export const IMAGE_MIME: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp", gif: "image/gif" };
export const MAX_IMAGE_BYTES = 12 << 20;

export const extOf = (name: string) => (/\.([^./\\]+)$/.exec(name)?.[1] ?? "").toLowerCase();
export const isImageName = (name: string) => extOf(name) in IMAGE_MIME;
