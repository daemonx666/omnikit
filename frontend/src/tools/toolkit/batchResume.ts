export type ResumableFile = { path: string; status: string };
/** Stable, reversible and valid workbench ID without retaining options or content. */
export function resumeId(toolId: string): string {
  const bytes = new TextEncoder().encode(toolId);
  const encoded = btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
  const id = "resume_" + encoded;
  if (!toolId || id.length > 96) throw new Error("Invalid tool ID for resume");
  return id;
}
export function absolutePath(path: unknown): path is string {
  return (
    typeof path === "string" &&
    !path.includes("\0") &&
    (/^\//.test(path) || /^[a-zA-Z]:[\\/]/.test(path) || /^\\\\[^\\]+\\[^\\]+/.test(path))
  );
}
export function pendingFiles(items: ResumableFile[], selected: ReadonlySet<string>): string[] {
  return [...new Set(items.filter((x) => selected.has(x.path) && x.status !== "done" && absolutePath(x.path)).map((x) => x.path))];
}
export function validResumeFiles(value: unknown): string[] | null {
  if (!Array.isArray(value) || !value.length || !value.every(absolutePath) || new Set(value).size !== value.length) return null;
  return value;
}
