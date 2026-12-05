// Conversation storage: Go keeps one JSON file per conversation (<DataDir>/ai/chats);
// outside the desktop app (browser dev) an in-memory map stands in.
import { isInApp } from "../../../stores/settings";
import * as AiTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aitools/service";
import type { AiChat, AiChatMeta } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aitools/models";

export type { AiChat, AiChatMeta };

const mem = new Map<string, AiChat>();

export const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => b.toString(16).padStart(2, "0")).join("");

const toMeta = (c: AiChat, snippet = ""): AiChatMeta => ({ id: c.id, title: c.title, updated: c.updated, messages: (c.messages ?? []).length, snippet });

export async function listChats(query = ""): Promise<AiChatMeta[]> {
  const q = query.trim();
  if (isInApp()) return ((q ? await AiTools.AiChatSearch(q) : await AiTools.AiChatList()) ?? []) as AiChatMeta[];
  const all = [...mem.values()].sort((a, b) => b.updated - a.updated);
  const low = q.toLowerCase();
  return all.filter((c) => !low || c.title.toLowerCase().includes(low) || (c.messages ?? []).some((m) => m.text.toLowerCase().includes(low))).map((c) => toMeta(c));
}

export async function loadChat(id: string): Promise<AiChat> {
  if (isInApp()) {
    const c = await AiTools.AiChatGet(id);
    return { ...c, messages: c.messages ?? [] };
  }
  const c = mem.get(id);
  if (!c) throw new Error("not found");
  return structuredClone(c);
}

export async function createChat(title: string, system: string): Promise<AiChat> {
  if (isInApp()) return { ...(await AiTools.AiChatCreate(title, system)), messages: [] };
  const now = Date.now();
  const c: AiChat = { id: newId(), title, system, model: { provider: "", model: "" }, created: now, updated: now, messages: [] };
  mem.set(c.id, c);
  return structuredClone(c);
}

/** Save and return the stored copy (with the new update time). */
export async function saveChat(chat: AiChat): Promise<AiChat> {
  const plain = JSON.parse(JSON.stringify(chat)) as AiChat; // drop Vue proxies
  if (isInApp()) return { ...(await AiTools.AiChatSave(plain)), messages: plain.messages };
  plain.updated = Date.now();
  mem.set(plain.id, structuredClone(plain));
  return plain;
}

export async function renameChat(id: string, title: string): Promise<void> {
  if (isInApp()) return AiTools.AiChatRename(id, title);
  const c = mem.get(id);
  if (c) c.title = title;
}

export async function deleteChat(id: string): Promise<void> {
  if (isInApp()) return AiTools.AiChatDelete(id);
  mem.delete(id);
}
