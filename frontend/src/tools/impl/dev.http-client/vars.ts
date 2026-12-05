// `{{name}}` environment variables.
export interface VarRow {
  enabled: boolean;
  name: string;
  value: string;
}

export interface Substituted {
  text: string;
  /** Names used in the text that have no (enabled) value. They are left as `{{name}}`. */
  missing: string[];
}

const RE = /\{\{\s*([A-Za-z0-9_.\-]+)\s*\}\}/g;

export function varMap(rows: VarRow[]): Map<string, string> {
  const m = new Map<string, string>();
  for (const r of rows) if (r.enabled && r.name.trim()) m.set(r.name.trim(), r.value);
  return m;
}

/** Replace `{{name}}` using the map. Replacement values are not scanned again. */
export function substitute(text: string, vars: Map<string, string>): Substituted {
  const missing: string[] = [];
  const out = text.replace(RE, (whole, name: string) => {
    if (vars.has(name)) return vars.get(name) as string;
    if (!missing.includes(name)) missing.push(name);
    return whole;
  });
  return { text: out, missing };
}
