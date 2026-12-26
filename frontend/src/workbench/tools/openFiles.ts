import { readFileBytes } from "../../tools/toolkit/files";
export type WorkspaceFile = File | string;
export const imageTypes = ["png", "jpg", "jpeg", "webp"];
const tables = ["csv", "tsv", "xlsx"];
const logs = ["log", "jsonl", "ndjson", "out"];
const textTypes = [
  "txt",
  "md",
  "json",
  "yml",
  "yaml",
  "toml",
  "ini",
  "conf",
  "config",
  "env",
  "properties",
  "xml",
  "sql",
  "csv",
  "tsv",
  "js",
  "ts",
  "jsx",
  "tsx",
  "java",
  "py",
  "go",
  "rs",
  "c",
  "cc",
  "cpp",
  "h",
  "cs",
  "sh",
  "ps1",
  "css",
  "vue",
  "html",
  "htm",
  "tf",
  "hcl",
  "gradle",
  "logrotate",
  "mjs",
  "cjs",
  "kt",
  "kts",
  "swift",
  "lua",
  "tsconfig",
  "jsonc",
  "rb",
  "diff",
  "patch",
  ...logs,
];
export const extensions = [...new Set([...imageTypes, ...textTypes, ...tables])];
const name = (f: WorkspaceFile) => (typeof f === "string" ? f : f.name).split(/[\\/]/).pop()?.toLowerCase() ?? "";
function extension(f: WorkspaceFile) {
  const file = name(f);
  if (
    [
      "makefile",
      "dockerfile",
      "go.mod",
      "go.sum",
      ".gitignore",
      ".gitattributes",
      ".dockerignore",
      ".editorconfig",
      "cmakelists.txt",
      "jenkinsfile",
    ].includes(file) ||
    file.startsWith(".env.")
  )
    return "txt";
  return file.includes(".") ? file.split(".").pop()! : "";
}
// Classify by filename only. A tool reads the contents after navigation, never the launcher.
export function destination(files: WorkspaceFile[]) {
  if (!files.length || files.length > 2) return null;
  const names = files.map(name);
  if (names.every((entry) => entry === ".env" || entry.startsWith(".env.") || entry.endsWith(".env"))) return "dev.env";
  const types = files.map(extension);
  if (types.every((item) => imageTypes.includes(item))) return "image.compare";
  if (types.every((item) => tables.includes(item))) return files.length === 1 ? "data.clean" : "data.table-diff";
  if (types.length === 1 && logs.includes(types[0])) return "dev.log-viewer";
  if (types.length === 1 && types[0] === "json") return "data.json-query";
  return types.every((item) => textTypes.includes(item)) ? "text.diff" : null;
}
let sequence = 0;
let staged: { id: string; files: WorkspaceFile[] } | undefined;
export function stageFiles(id: string, files: WorkspaceFile[]) {
  const ticket = ++sequence;
  staged = { id, files };
  return () => {
    if (ticket === sequence) staged = undefined;
  };
}
export const hasFiles = (id: string) => staged?.id === id;
export function receiveFiles(id: string) {
  if (!staged || staged.id !== id) return [];
  const files = staged.files;
  staged = undefined;
  return files;
}
export async function readText(source: WorkspaceFile, max: number) {
  let bytes: Uint8Array;
  if (typeof source === "string") {
    bytes = await readFileBytes(source, max);
  } else {
    if (source.size > max) throw Error("size");
    bytes = new Uint8Array(await source.arrayBuffer());
  }
  if (bytes.length > max || bytes.includes(0)) throw Error("size or encoding");
  return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
}
