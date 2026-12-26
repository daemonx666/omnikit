import { canonicalJson, computeDiff, DiffInputError, exactPatch, validateText, type DiffOptions } from "./diff";

import { adoptJsonField, FieldAdoptionError, type FieldTarget } from "./fieldAdoption";
import { compareJsonFields, FieldError, type FieldChange } from "./fields";
import { highlightLines, type HighlightLine } from "./presentation";

interface Request {
  type: "compare" | "patch" | "highlight" | "fields" | "adopt-field";
  row?: FieldChange;
  target?: FieldTarget;
  lines?: HighlightLine[];
  oldText: string;
  newText: string;
  json?: boolean;
  options: DiffOptions;
  oldName?: string;
  newName?: string;
}

self.onmessage = (event: MessageEvent<Request>) => {
  const request = event.data;
  let side: "old" | "new" = "old";
  try {
    if (request.type === "highlight") {
      self.postMessage({ highlights: highlightLines(request.lines ?? [], request.options) });
      return;
    }
    validateText(request.oldText);
    side = "new";
    validateText(request.newText);
    if (request.type === "adopt-field") {
      if (!request.row || !request.target) throw new FieldAdoptionError("stale");
      const adoptedText = adoptJsonField(request.oldText, request.newText, request.row, request.target);
      validateText(adoptedText);
      self.postMessage({ adoptedText });
      return;
    }
    if (request.type === "fields") {
      self.postMessage({ fields: compareJsonFields(request.oldText, request.newText) });
      return;
    }
    if (request.type === "patch") {
      self.postMessage({ patch: exactPatch(request.oldText, request.newText, request.oldName, request.newName) });
      return;
    }
    side = "old";
    const oldText = request.json ? canonicalJson(request.oldText) : request.oldText;
    if (request.json) validateText(oldText);
    side = "new";
    const newText = request.json ? canonicalJson(request.newText) : request.newText;
    if (request.json) validateText(newText);
    self.postMessage({ result: computeDiff(oldText, newText, { ...request.options, timeoutMs: 800 }), oldText, newText });
  } catch (error) {
    if (error instanceof FieldAdoptionError) {
      self.postMessage({ error: "FIELD_ADOPT_FAILED", adoptionError: error.code });
      return;
    }
    if (error instanceof FieldError) {
      self.postMessage({ error: error.code, code: error.code, side: error.side, path: error.path });
      return;
    }
    self.postMessage({
      error: error instanceof Error ? error.message : String(error),
      code:
        error instanceof DiffInputError
          ? error.code
          : request.type === "patch"
            ? "patchFailed"
            : request.json
              ? "invalidJson"
              : "workerFailed",
      side,
    });
  }
};
