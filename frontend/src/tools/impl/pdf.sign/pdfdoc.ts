// Opening PDFs for the editor tools (sign, redact): talks to the Go service and sorts errors.
import { isInApp } from "../../../stores/settings";
import * as Pdf from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/pdftools/service";
import type { DocInfo } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/pdftools/models";

export type { DocInfo };
export { Pdf };

export type PdfErrorKind = "password-required" | "password-wrong" | "other";

export function errorMessage(e: unknown): string {
  return String((e as { message?: string })?.message ?? e);
}

/** The Go side starts password errors with PASSWORD_REQUIRED / PASSWORD_WRONG. */
export function errorKind(msg: string): PdfErrorKind {
  if (msg.includes("PASSWORD_REQUIRED")) return "password-required";
  if (msg.includes("PASSWORD_WRONG")) return "password-wrong";
  return "other";
}

/** Open a PDF. Throws an Error whose message tells the kind (see errorKind). */
export async function openPdf(path: string, password: string): Promise<DocInfo> {
  if (!isInApp()) throw new Error("needs the desktop app");
  try {
    return await Pdf.OpenPDF(path, password);
  } catch (e) {
    throw new Error(errorMessage(e));
  }
}

/** "name.pdf" → "name-signed.pdf" style default save names. */
export function suffixedName(fileName: string, suffix: string): string {
  const stem = fileName.replace(/\.pdf$/i, "");
  return `${stem}${suffix}.pdf`;
}
