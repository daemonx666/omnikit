import { emptyDoc, parseDoc, pushHistory, serializeDoc, type Doc } from "./history";

export const STORE_LOAD_TIMEOUT_MS = 8000;
export class DocumentLoadError extends Error {
  constructor(public code: "timeout" | "invalid") {
    super(code);
  }
}

function object(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}
function validRequest(value: unknown): boolean {
  if (!object(value)) return false;
  const strings = (item: Record<string, unknown>, keys: string[]) =>
    keys.every((key) => item[key] === undefined || typeof item[key] === "string");
  const rows = (value: unknown, parts = false) =>
    value === undefined ||
    (Array.isArray(value) &&
      value.every(
        (row) =>
          object(row) &&
          typeof row.enabled === "boolean" &&
          typeof row.name === "string" &&
          (parts ? strings(row, ["value", "filePath", "fileName", "contentType"]) : typeof row.value === "string"),
      ));
  if (!strings(value, ["method", "url", "proxy"]) || !rows(value.params) || !rows(value.headers)) return false;
  for (const key of ["follow", "verifyTls"]) if (value[key] !== undefined && typeof value[key] !== "boolean") return false;
  if (value.timeoutSec !== undefined && (typeof value.timeoutSec !== "number" || !Number.isFinite(value.timeoutSec)))
    return false;
  if (value.auth !== undefined && (!object(value.auth) || !strings(value.auth, ["type", "token", "user", "pass"])))
    return false;
  if (
    value.body !== undefined &&
    (!object(value.body) ||
      !strings(value.body, ["kind", "text", "contentType", "filePath"]) ||
      !rows(value.body.form) ||
      !rows(value.body.parts, true))
  )
    return false;
  return true;
}

/** Reject a corrupt document instead of later replacing the unread history with defaults. */
export async function loadDocument(load: () => Promise<string>, timeoutMs = STORE_LOAD_TIMEOUT_MS): Promise<Doc> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const raw = await Promise.race([
      Promise.resolve().then(load),
      new Promise<never>((_, reject) => {
        timer = setTimeout(() => reject(new DocumentLoadError("timeout")), timeoutMs);
      }),
    ]);
    if (!raw) return emptyDoc();
    try {
      const value: unknown = JSON.parse(raw);
      if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("invalid");
      const root = value as Record<string, unknown>;
      if (root.version !== undefined && root.version !== 1) throw new Error("invalid");
      if (
        root.history !== undefined &&
        (!Array.isArray(root.history) || !root.history.every((item) => object(item) && validRequest(item.request)))
      )
        throw new Error("invalid");
      if (
        root.vars !== undefined &&
        (!Array.isArray(root.vars) ||
          !root.vars.every(
            (row) =>
              object(row) &&
              typeof row.name === "string" &&
              typeof row.value === "string" &&
              typeof row.enabled === "boolean",
          ))
      )
        throw new Error("invalid");
      if (root.current !== undefined && !validRequest(root.current)) throw new Error("invalid");
      return parseDoc(raw);
    } catch {
      throw new DocumentLoadError("invalid");
    }
  } finally {
    clearTimeout(timer);
  }
}

/** A slow unlock may restore history, but must not replace a newer request or variables. */
export function mergeLoadedDocument(stored: Doc, baseline: Doc, current: Doc): Doc {
  const equal = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);
  let history = stored.history;
  if (!equal(current.history, baseline.history)) {
    for (const item of [...current.history].reverse()) history = pushHistory(history, item);
  }
  return parseDoc(
    serializeDoc({
      version: 1,
      history,
      vars: equal(current.vars, baseline.vars) ? stored.vars : current.vars,
      current: equal(current.current, baseline.current) ? stored.current : current.current,
    }),
  );
}
