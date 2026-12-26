export type Operation = {
  op: "trim" | "uppercase" | "lowercase" | "replace" | "prefix" | "suffix";
  from?: string;
  to?: string;
  text?: string;
};
export type Plugin = { version: 1; name: string; description?: string; steps: Operation[] };
const ops = ["trim", "uppercase", "lowercase", "replace", "prefix", "suffix"];
export function parsePlugin(raw: string): Plugin {
  if (raw.length > 100000) throw new Error("Plugin is too large");
  const p: unknown = JSON.parse(raw);
  if (!p || typeof p !== "object" || Array.isArray(p)) throw new Error("Invalid plugin");
  const obj = p as Record<string, unknown>;
  if (
    Object.keys(obj).some((k) => !["version", "name", "description", "steps"].includes(k)) ||
    obj.version !== 1 ||
    typeof obj.name !== "string" ||
    !obj.name.trim() ||
    obj.name.length > 120 ||
    (obj.description !== undefined && (typeof obj.description !== "string" || obj.description.length > 500)) ||
    !Array.isArray(obj.steps) ||
    !obj.steps.length ||
    obj.steps.length > 20
  )
    throw new Error("Invalid plugin metadata");
  for (const rawStep of obj.steps) {
    if (!rawStep || typeof rawStep !== "object" || Array.isArray(rawStep)) throw new Error("Invalid step");
    const s = rawStep as Record<string, unknown>;
    if (typeof s.op !== "string" || !ops.includes(s.op)) throw new Error("Unsupported operation");
    const allowed = s.op === "replace" ? ["op", "from", "to"] : ["prefix", "suffix"].includes(s.op) ? ["op", "text"] : ["op"];
    if (Object.keys(s).some((k) => !allowed.includes(k))) throw new Error("Unsupported step field");
    if (s.op === "replace" && (typeof s.from !== "string" || !s.from || typeof s.to !== "string"))
      throw new Error("Replace requires from and to");
    if (["prefix", "suffix"].includes(s.op) && typeof s.text !== "string") throw new Error("Text required");
    if (Object.values(s).some((v) => typeof v === "string" && v.length > 10000)) throw new Error("Step text is too large");
  }
  return p as Plugin;
}
export function transform(p: Plugin, input: string): string {
  if (input.length > 1000000) throw new Error("Input is too large");
  let value = input;
  for (const s of p.steps) {
    switch (s.op) {
      case "trim":
        value = value.trim();
        break;
      case "uppercase":
        value = value.toUpperCase();
        break;
      case "lowercase":
        value = value.toLowerCase();
        break;
      case "replace": {
        const parts = value.split(s.from!);
        if (value.length + (parts.length - 1) * (s.to!.length - s.from!.length) > 2000000) throw new Error("Output is too large");
        value = parts.join(s.to!);
        break;
      }
      case "prefix":
        value = s.text! + value;
        break;
      case "suffix":
        value += s.text!;
        break;
    }
    if (value.length > 2000000) throw new Error("Output is too large");
  }
  return value;
}
