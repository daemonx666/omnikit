// Reading files for the AI tools: text via Go (internal/textextract), images as data URLs.
// Shared by ai.chat, ai.summarize and ai.extract-json. Files are read locally; only what the user sends leaves the machine.
import { isInApp } from "../../../stores/settings";
import { locale } from "../../../i18n/i18n";
import { expandPaths, pickFiles, readFileBytes } from "../../toolkit/files";
import { fileToDataUrl } from "../../toolkit/ai";
import * as AiTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aitools/service";
import type { AiFileText } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/aitools/models";
import { IMAGE_MIME, MAX_IMAGE_BYTES, extOf } from "./chatlogic";

export type { AiFileText };

/** Formats listed in the UI (the Go side decides what is really readable; this is for display and file pickers). */
export const TEXT_EXTS = [
  "txt", "md", "markdown", "csv", "tsv", "json", "log", "xml", "yaml", "yml", "ini", "srt", "vtt",
  "pdf", "docx", "pptx", "xlsx", "html", "htm", "epub", "odt", "odp", "rtf",
];

let extsCache: string[] | null = null;
/** Extensions (no dot) the app can read, from Go; falls back to the static list outside the app. */
export async function supportedExts(): Promise<string[]> {
  if (extsCache) return extsCache;
  if (isInApp()) {
    try {
      extsCache = ((await AiTools.AiTextExts()) ?? []).map((e) => e.replace(/^\./, ""));
    } catch {
      /* use the static list */
    }
  }
  return (extsCache ??= TEXT_EXTS);
}

/** Read the text of files (folders are not walked: pass files). Empty outside the app. */
export async function readTexts(paths: string[]): Promise<AiFileText[]> {
  if (!paths.length || !isInApp()) return [];
  return (await AiTools.AiTextExtract(paths)) ?? [];
}

/** Pick files with the native dialog and read their text. */
export async function pickAndRead(title = ""): Promise<AiFileText[]> {
  const exts = await supportedExts();
  const paths = await pickFiles({ exts, filterName: "Documents", multiple: true, title });
  return readTexts(paths);
}

/** Dropped paths -> readable files (folders expanded, unsupported files kept so the page can say why). */
export async function expandDropped(paths: string[]): Promise<string[]> {
  const files = await expandPaths(paths, []);
  return files.filter((f) => !f.isDir).map((f) => f.path);
}

const ERRORS = {
  "zh-CN": {
    TEXT_UNSUPPORTED: "不支持这种格式",
    TEXT_EMPTY: "没有可提取的文字（扫描件或图片 PDF 需要先做 OCR）",
    PDF_PASSWORD_REQUIRED: "PDF 有密码，请先解除",
  },
  en: {
    TEXT_UNSUPPORTED: "Unsupported format",
    TEXT_EMPTY: "No extractable text (scanned or image-only PDFs need OCR first)",
    PDF_PASSWORD_REQUIRED: "The PDF is password-protected; remove the password first",
  },
} as const;

/** Readable text for a file error code from Go. */
export function fileErrorText(code: string): string {
  const d = ERRORS[locale.value] as Record<string, string>;
  return d[code] ?? code;
}

/** Read an image file from disk as a data URL. Throws a short message when it is too large or unreadable. */
export async function imageFromPath(path: string): Promise<string> {
  const ext = extOf(path);
  const mime = IMAGE_MIME[ext];
  if (!mime) throw new Error("unsupported");
  const bytes = await readFileBytes(path, MAX_IMAGE_BYTES);
  return fileToDataUrl(new Blob([bytes as BlobPart], { type: mime }));
}

/** A browser File (paste or drop) as a data URL, or null when it is not a supported or small-enough image. */
export async function imageFromFile(file: File): Promise<string | null> {
  const mime = file.type || IMAGE_MIME[extOf(file.name)] || "";
  if (!Object.values(IMAGE_MIME).includes(mime) || file.size > MAX_IMAGE_BYTES) return null;
  return fileToDataUrl(file);
}
