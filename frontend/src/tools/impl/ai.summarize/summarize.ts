// The summarize pipeline on top of a task (single request, or map-reduce for long text).
import { userMessage } from "../../toolkit/ai";
import { chunkText } from "./chunk";
import {
  CHUNK_SIZE,
  REDUCE_LIMIT,
  SINGLE_LIMIT,
  chunkSystem,
  groupNotes,
  mergeNotesSystem,
  numberedNotes,
  planFor,
  reduceSystem,
  summarySystem,
  wrapText,
  type SumOptions,
} from "./prompts";
import type { TaskHelpers } from "./task";

export interface Unit {
  /** Shown as a heading when several units are summarized. */
  name: string;
  text: string;
}

export interface Counter {
  done: number;
  total: number;
}

const TOOL = "ai.summarize";

/** Total requests planned for all units. */
export const totalRequests = (units: Unit[]) => units.reduce((n, u) => n + planFor(u.text.length).requests, 0);

/**
 * Summarize one text into the task output (streamed). Short text is one request; long text
 * is cut into chunks, each is condensed, and the notes are merged (in groups if they are
 * still long) before the final streamed summary.
 */
export async function summarizeText(h: TaskHelpers, text: string, o: SumOptions, c: Counter, label = ""): Promise<void> {
  const step = () => h.progress(Math.min(c.done, c.total - 1), c.total, label);
  if (text.length <= SINGLE_LIMIT) {
    step();
    await h.ask({ toolId: TOOL, system: summarySystem(o), messages: [userMessage(wrapText(text))], temperature: 0.3 }, { stream: true });
    c.done++;
    return;
  }
  const chunks = chunkText(text, CHUNK_SIZE);
  let notes: string[] = [];
  for (let i = 0; i < chunks.length; i++) {
    step();
    notes.push(await h.ask({ toolId: TOOL, system: chunkSystem(o, i + 1, chunks.length), messages: [userMessage(wrapText(chunks[i]))], temperature: 0.2 }));
    c.done++;
  }
  // Merge in groups while the notes are too long for one request.
  for (let guard = 0; numberedNotes(notes).length > REDUCE_LIMIT && guard < 6; guard++) {
    const groups = groupNotes(notes);
    if (groups.length >= notes.length) break; // cannot shrink further
    c.total = Math.max(c.total, c.done + groups.length + 1);
    const merged: string[] = [];
    for (const g of groups) {
      step();
      merged.push(await h.ask({ toolId: TOOL, system: mergeNotesSystem(o), messages: [userMessage(wrapText(numberedNotes(g)))], temperature: 0.2 }));
      c.done++;
    }
    notes = merged;
  }
  c.total = Math.max(c.total, c.done + 1);
  step();
  await h.ask({ toolId: TOOL, system: reduceSystem(o), messages: [userMessage(wrapText(numberedNotes(notes)))], temperature: 0.3 }, { stream: true });
  c.done++;
}

/** Summarize units one after another; with more than one unit each gets a "## name" heading. */
export async function summarizeUnits(h: TaskHelpers, units: Unit[], o: SumOptions): Promise<void> {
  const c: Counter = { done: 0, total: Math.max(1, totalRequests(units)) };
  for (let i = 0; i < units.length; i++) {
    if (units.length > 1) h.append(`${i > 0 ? "\n\n" : ""}## ${units[i].name}\n\n`);
    await summarizeText(h, units[i].text, o, c, units.length > 1 ? units[i].name : "");
  }
}
