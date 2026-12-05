// Extraction with one retry, on top of a task (pure apart from the AI calls it is handed).
import { userMessage, type AiRequest } from "../../toolkit/ai";
import type { Message } from "../../toolkit/ai";
import type { TaskHelpers } from "../ai.summarize/task";
import { checkReply, columnsFor, extractSystem, extractUser, retryUser, toCsv, type JsonSchema } from "./schema";

export interface Unit {
  name: string;
  text: string;
}

export interface Row {
  name: string;
  /** Parsed object (also set when it failed validation, if it parsed). */
  value?: unknown;
  /** Empty when the value matches the schema. */
  errors: string[];
  /** The first reply was invalid and a second request was made. */
  retried: boolean;
  /** Last raw reply. */
  raw: string;
}

const TOOL = "ai.extract-json";

/** Extract from one text: ask for JSON, validate, and on failure retry once with the problems listed. */
export async function extractOne(h: TaskHelpers, unit: Unit, schema: JsonSchema, opts: { stream: boolean }): Promise<Row> {
  const base: AiRequest = { toolId: TOOL, system: extractSystem(schema), json: true, temperature: 0, messages: [] };
  const first: Message = userMessage(extractUser(unit.text));
  const raw1 = await h.ask({ ...base, messages: [first] }, { stream: opts.stream });
  const c1 = checkReply(raw1, schema);
  if (!c1.errors.length) return { name: unit.name, value: c1.value, errors: [], retried: false, raw: raw1 };
  if (opts.stream) h.setText("");
  const raw2 = await h.ask(
    {
      ...base,
      messages: [first, { role: "assistant", content: [{ type: "text", text: raw1 }] }, userMessage(retryUser(c1.errors))],
    },
    { stream: opts.stream },
  );
  const c2 = checkReply(raw2, schema);
  // keep the retry unless it is worse than nothing
  if (c2.value !== undefined || c1.value === undefined) return { name: unit.name, value: c2.value, errors: c2.errors, retried: true, raw: raw2 };
  return { name: unit.name, value: c1.value, errors: c1.errors, retried: true, raw: raw1 };
}

/** Run units one after another; progress is reported per unit. */
export async function extractAll(h: TaskHelpers, units: Unit[], schema: JsonSchema, onRow: (r: Row) => void): Promise<void> {
  const stream = units.length === 1;
  for (let i = 0; i < units.length; i++) {
    h.progress(i, units.length, units[i].name);
    onRow(await extractOne(h, units[i], schema, { stream }));
  }
}

const asObject = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});

/** JSON text for a result: one object for a single run, an array for a batch (items that failed to parse become null). */
export function resultJson(rows: Row[], batch: boolean, includeFile: boolean): string {
  if (!batch) return rows[0]?.value !== undefined ? JSON.stringify(rows[0].value, null, 2) : (rows[0]?.raw ?? "");
  const items = rows.map((r) => (r.value === undefined ? null : includeFile ? { _file: r.name, ...asObject(r.value) } : r.value));
  return JSON.stringify(items, null, 2);
}

/** CSV for a batch: a "file" column (optional) and one column per schema property. */
export function resultCsv(rows: Row[], schema: JsonSchema, includeFile: boolean): string {
  const objs = rows.map((r) => asObject(r.value));
  return toCsv(columnsFor(schema, objs), objs, includeFile ? { name: "file", values: rows.map((r) => r.name) } : null);
}
