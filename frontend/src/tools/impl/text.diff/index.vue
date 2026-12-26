<script setup lang="ts">
import { useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { receiveFiles } from "../../../workbench/tools/openFiles";
import { computed, getCurrentInstance, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import Icon from "../../../workbench/Icon.vue";
import { isInApp } from "../../../stores/settings";
import { takeComparison, takePendingInput } from "../../../stores/handoff";
import { copyText } from "../../toolkit/clipboard";
import { saveFile } from "../../toolkit/file";
import { baseName, onFilesDropped, pickFiles, readFileBytes } from "../../toolkit/files";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import LineContent from "./LineContent.vue";
import FieldChanges from "./FieldChanges.vue";
import { compareJsonFields, FieldError, type FieldChange } from "./fields";
import { adoptJsonField, FieldAdoptionError, type FieldAdoptionCode, type FieldTarget } from "./fieldAdoption";
import {
  editorText,
  highlightLines,
  nearestChange,
  overviewMarks,
  reconcileEditorText,
  replaceEditorSelection,
  scrollRatio,
  type HighlightLine,
  type InlinePart,
  type LineHighlight,
  type OverviewChange,
} from "./presentation";
import {
  adoptBlock,
  canonicalJson,
  changeBlocks,
  computeDiff,
  decodeTextFile,
  DiffInputError,
  exactPatch,
  finalNewline,
  foldRows,
  inlineRows,
  MAX_FILE_BYTES,
  MAX_INPUT_LINES,
  sideRows,
  validateText,
  type DiffMode,
  type DiffResult,
  type Folded,
  type SideRow,
} from "./diff";

type Side = "old" | "new";
type Target = Side | "pair";
interface Snapshot {
  a: string;
  b: string;
  nameA: string;
  nameB: string;
  baseA: string;
  baseB: string;
}
interface HistoryEntry {
  before: Snapshot;
  after: Snapshot;
}
interface DisplayRow extends SideRow {
  text?: string;
  blockId?: number;
  leftParts?: InlinePart[];
  rightParts?: InlinePart[];
  parts?: InlinePart[];
}
interface DisplaySpan {
  type: "eq" | "add" | "del";
  text: string;
  blockId?: number;
}
interface WorkerReply {
  adoptedText?: string;
  adoptionError?: FieldAdoptionCode;
  highlights?: Record<string, LineHighlight>;
  result?: DiffResult;
  oldText?: string;
  newText?: string;
  patch?: string;
  error?: string;
  code?: string;
  side?: Side | "both";
  fields?: FieldChange[];
  path?: string;
}

const ID = "text.diff";
const ROOT = `text-diff-workspace-${getCurrentInstance()?.uid ?? "standalone"}`;
const PAGE = 600;
const PREVIEW_CHARS = 12_000;
const { t } = useToolI18n(messages);
const root = ref<HTMLElement | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);
const editorA = ref<HTMLTextAreaElement | null>(null);
const editorB = ref<HTMLTextAreaElement | null>(null);
const overview = ref<HTMLElement | null>(null);
const resultBody = ref<HTMLElement | null>(null);
const viewportRange = ref<{ start: number; end: number } | null>(null);
const incomingFiles = receiveFiles(ID);
const incomingComparison = takeComparison();
const opening = !!incomingComparison || incomingFiles.length > 0;
const jsonPair =
  incomingFiles.length === 2 && incomingFiles.every((file) => /\.json$/i.test(typeof file === "string" ? file : file.name));
const a = ref(incomingComparison?.left ?? takePendingInput(ID) ?? "");
const b = ref(incomingComparison?.right ?? "");
const nameA = ref("");
const nameB = ref("");
const baseA = ref("");
const baseB = ref("");
const savedMode = usePersisted<DiffMode>(ID, "mode", "lines");
const mode = ref<DiffMode>(opening ? "lines" : savedMode.value);
const view = usePersisted<"side" | "inline">(ID, "view", "side");
const savedKind = usePersisted<"text" | "json">(ID, "kind", "text");
const savedWhitespace = usePersisted(ID, "ignoreWhitespace", false);
const savedCase = usePersisted(ID, "ignoreCase", false);
const kind = ref<"text" | "json">(jsonPair ? "json" : opening ? "text" : savedKind.value);
const ignoreWhitespace = ref(opening ? false : savedWhitespace.value);
const ignoreCase = ref(opening ? false : savedCase.value);
const collapse = usePersisted(ID, "collapse", true);
const linkedScroll = usePersisted(ID, "linkedScroll", true);
const intraline = usePersisted(ID, "intraline", true);
if (!["lines", "words", "chars"].includes(mode.value)) mode.value = "lines";
if (!["side", "inline"].includes(view.value)) view.value = "side";
if (!["text", "json"].includes(kind.value)) kind.value = "text";
const showInputs = ref(true);
const result = shallowRef<DiffResult | null>(null);
const byField = ref(true);
const fieldMode = computed(() => kind.value === "json" && byField.value);
const fieldRows = shallowRef<FieldChange[] | null>(null);
const fieldTable = ref<InstanceType<typeof FieldChanges>>();
const shownA = ref("");
const shownB = ref("");
const computing = ref(false);
const loading = ref(false);
const adopting = ref(false);
useWorkingDocument(
  () => !!(a.value || b.value || loading.value || nameA.value || nameB.value),
  () => (nameA.value === nameB.value && nameA.value ? nameA.value : ""),
);
const exporting = ref(false);
const compareError = ref("");
const showFieldTable = computed(() => fieldMode.value && fieldRows.value !== null && !compareError.value);
const notice = ref("");
const noticeDanger = ref(false);
const activeBlock = ref(0);
const pageStart = ref(0);
const pageTrail = ref<number[]>([]);
const expanded = ref(new Set<number>());
const history = shallowRef<HistoryEntry[]>([]);
const lineHighlights = shallowRef<Record<string, LineHighlight>>(Object.create(null));
let comparedA = "";
let comparedB = "";
let browserTarget: Target = "old";
const activeSide = ref<Side>("old");
let compareWorker: Worker | null = null;
let highlightWorker: Worker | null = null;
let highlightTimer: ReturnType<typeof setTimeout> | undefined;
let highlightWatchdog: ReturnType<typeof setTimeout> | undefined;
let highlightGeneration = 0;
let scrollLock: Side | "both" | null = null;
let scrollFrame = 0;
let visibilityObserver: MutationObserver | undefined;
let bodyObserver: ResizeObserver | undefined;
let measureFrame = 0;
const patchWorkers = new Set<Worker>();
let timer: ReturnType<typeof setTimeout> | undefined;
let lastKeyAt = -Infinity;
let coalesceTyping = false;
let watchdog: ReturnType<typeof setTimeout> | undefined;
let noticeTimer: ReturnType<typeof setTimeout> | undefined;
let generation = 0;
let loadGeneration = 0;
let disposed = false;
let offDrop = () => {};
let cancelFieldAdoption = () => {};

const optionsKey = computed(() =>
  JSON.stringify([kind.value, byField.value, mode.value, ignoreWhitespace.value, ignoreCase.value]),
);
// The revision is reactive as well as the inputs; worker completion refreshes this state.
const completedOptions = ref("");
const fresh = computed(
  () =>
    (fieldMode.value ? fieldRows.value !== null : Boolean(result.value)) &&
    !computing.value &&
    comparedA === a.value &&
    comparedB === b.value &&
    completedOptions.value === optionsKey.value,
);
const isLine = computed(() => result.value?.mode === "lines");
const blocks = computed(() =>
  result.value && isLine.value ? changeBlocks(result.value.segments, shownA.value, shownB.value) : [],
);
const spanList = computed<DisplaySpan[]>(() => {
  if (!result.value || isLine.value) return [];
  let id = -1;
  let changing = false;
  return result.value.segments.map((segment) => {
    if (segment.type === "eq") changing = false;
    else if (!changing) {
      id++;
      changing = true;
    }
    return {
      type: segment.type,
      text: (segment.type === "del" ? segment.old : segment.new).join(""),
      blockId: segment.type === "eq" ? undefined : id,
    };
  });
});
const leftSpans = computed(() => spanList.value.filter((span) => span.type !== "add"));
const rightSpans = computed(() => spanList.value.filter((span) => span.type !== "del"));
const blockCount = computed(() =>
  isLine.value
    ? blocks.value.length
    : result.value?.identical
      ? 0
      : spanList.value.reduce((count, span) => Math.max(count, (span.blockId ?? -1) + 1), 0),
);
const same = computed(() => Boolean(result.value?.identical) && blockCount.value === 0);
const rawDiffers = computed(() => a.value !== b.value);
const canExport = computed(
  () =>
    (fieldMode.value ? !!fieldTable.value?.count : rawDiffers.value) &&
    !loading.value &&
    !adopting.value &&
    !exporting.value &&
    !computing.value &&
    !compareError.value,
);
const canFieldAdopt = computed(
  () => fieldMode.value && fresh.value && !loading.value && !adopting.value && !exporting.value,
);
const canAdopt = computed(
  () =>
    fresh.value &&
    !loading.value &&
    kind.value === "text" &&
    isLine.value &&
    !ignoreWhitespace.value &&
    !ignoreCase.value &&
    !result.value?.timedOut &&
    blocks.value.length > 0,
);
const note = computed(() => (result.value?.timedOut ? t("timedOut") : result.value?.fellBack ? t("fellBack") : ""));
const summary = computed(() => {
  const r = result.value;
  if (!r || same.value) return "";
  if (r.added === 0 && r.removed === 0 && blocks.value.some((block) => block.eof)) return t("eof");
  return t(r.mode === "lines" ? "summaryLines" : r.mode === "words" ? "summaryWords" : "summaryChars", {
    added: r.added,
    removed: r.removed,
  });
});
const pairedRows = computed(() => (result.value && isLine.value ? sideRows(result.value.segments) : []));
const replacementIndex = computed(() => {
  const oldLines = new Map<number, HighlightLine>();
  const newLines = new Map<number, HighlightLine>();
  for (const row of pairedRows.value) {
    if (row.kind !== "mod" || row.oldNo === undefined || row.newNo === undefined) continue;
    const pair = { id: `${row.oldNo}:${row.newNo}`, oldText: row.oldText ?? "", newText: row.newText ?? "" };
    oldLines.set(row.oldNo, pair);
    newLines.set(row.newNo, pair);
  }
  return { oldLines, newLines };
});
const rows = computed<DisplayRow[]>(() => {
  if (!result.value || !isLine.value) return [];
  const ranges = blocks.value
    .filter((block) => !block.eof)
    .map((block) => ({
      id: block.id,
      start: view.value === "side" ? block.sideRow : block.inlineRow,
      size: view.value === "side" ? Math.max(block.oldCount, block.newCount) : block.oldCount + block.newCount,
    }));
  const raw = view.value === "side" ? pairedRows.value : inlineRows(result.value.segments);
  let range = 0;
  return raw.map((row, index) => {
    while (range < ranges.length && index >= ranges[range].start + ranges[range].size) range++;
    return { ...row, blockId: range < ranges.length && index >= ranges[range].start ? ranges[range].id : undefined };
  });
});
const folded = computed<Folded<DisplayRow>[]>(() =>
  collapse.value ? foldRows(rows.value) : rows.value.map((row) => ({ fold: false as const, row })),
);
const flatRows = computed<Folded<DisplayRow>[]>(() => {
  const out: Folded<DisplayRow>[] = [];
  for (const item of folded.value) {
    if (item.fold && expanded.value.has(item.id)) {
      for (const row of item.rows) out.push({ fold: false, row });
    } else out.push(item);
  }
  return out;
});
const visibleRows = computed(() => {
  let chars = 0;
  let end = pageStart.value;
  const max = Math.min(flatRows.value.length, end + PAGE);
  while (end < max) {
    const item = flatRows.value[end];
    const cost = item.fold
      ? 30
      : [item.row.oldText, item.row.newText, item.row.text].reduce(
          (sum, text) => sum + Math.min(text?.length ?? 0, PREVIEW_CHARS),
          0,
        );
    if (chars + cost > 120_000 && end > pageStart.value) break;
    chars += cost;
    end++;
  }
  return flatRows.value.slice(pageStart.value, end);
});
const visiblePairs = computed(() => {
  if (!isLine.value) return [];
  const pairs = new Map<string, HighlightLine>();
  for (const item of visibleRows.value) {
    if (item.fold || item.row.kind === "eq") continue;
    const pair =
      item.row.oldNo !== undefined
        ? replacementIndex.value.oldLines.get(item.row.oldNo)
        : replacementIndex.value.newLines.get(item.row.newNo ?? -1);
    if (pair) pairs.set(pair.id, pair);
  }
  return [...pairs.values()];
});
const paintedRows = computed(() =>
  visibleRows.value.map((item) => {
    if (item.fold || !intraline.value) return item;
    const pair =
      item.row.oldNo !== undefined
        ? replacementIndex.value.oldLines.get(item.row.oldNo)
        : replacementIndex.value.newLines.get(item.row.newNo ?? -1);
    const highlights = pair ? lineHighlights.value[pair.id] : undefined;
    return {
      fold: false as const,
      row: {
        ...item.row,
        leftParts: highlights?.left,
        rightParts: highlights?.right,
        parts: item.row.kind === "del" ? highlights?.left : highlights?.right,
      },
    };
  }),
);
const documentLines = computed(() => {
  let oldTotal = 0;
  let newTotal = 0;
  for (let i = pairedRows.value.length - 1; i >= 0 && (!oldTotal || !newTotal); i--) {
    oldTotal ||= pairedRows.value[i].oldNo ?? 0;
    newTotal ||= pairedRows.value[i].newNo ?? 0;
  }
  return Math.max(1, oldTotal, newTotal);
});
const overviewChanges = computed<OverviewChange[]>(() => {
  if (isLine.value) {
    const total = documentLines.value;
    return blocks.value.map((block) => ({
      id: block.id,
      start: Math.min(1, (Math.max(block.oldLine, block.newLine) - 1) / total),
      end: Math.min(1, (Math.max(block.oldLine, block.newLine) - 1 + Math.max(1, block.oldCount, block.newCount)) / total),
      kind: block.oldCount && block.newCount ? "mod" : block.oldCount ? "del" : block.newCount ? "add" : "mod",
    }));
  }
  const total = Math.max(
    1,
    spanList.value.reduce((n, span) => n + span.text.length, 0),
  );
  const output: OverviewChange[] = [];
  let offset = 0;
  for (const span of spanList.value) {
    if (span.blockId !== undefined) {
      const previous = output[output.length - 1];
      if (previous?.id === span.blockId) {
        previous.end = (offset + span.text.length) / total;
        previous.kind = "mod";
      } else
        output.push({
          id: span.blockId,
          start: offset / total,
          end: (offset + span.text.length) / total,
          kind: span.type === "add" ? "add" : "del",
        });
    }
    offset += span.text.length;
  }
  return output;
});
const railMarks = computed(() => overviewMarks(overviewChanges.value));
const railViewport = computed(() => {
  const first = visibleRows.value[0];
  const last = visibleRows.value[visibleRows.value.length - 1];
  const firstRow = first ? (first.fold ? first.rows[0] : first.row) : undefined;
  const lastRow = last ? (last.fold ? last.rows[last.rows.length - 1] : last.row) : undefined;
  const start = Math.max(
    0,
    ((viewportRange.value?.start ?? Math.max(firstRow?.oldNo ?? 1, firstRow?.newNo ?? 1)) - 1) / documentLines.value,
  );
  const end = Math.min(
    1,
    (viewportRange.value?.end ?? Math.max(lastRow?.oldNo ?? 1, lastRow?.newNo ?? 1)) / documentLines.value,
  );
  const height = Math.max(0.025, end - start);
  return { top: `${Math.min(start, 1 - height) * 100}%`, height: `${height * 100}%` };
});
const longLine = computed(() =>
  visibleRows.value.some(
    (item) =>
      !item.fold && [item.row.oldText, item.row.newText, item.row.text].some((text) => (text?.length ?? 0) > PREVIEW_CHARS),
  ),
);
const statsA = computed(() => stats(a.value));
const statsB = computed(() => stats(b.value));
const canUndo = computed(() => {
  const last = history.value[history.value.length - 1];
  return Boolean(last && last.after.a === a.value && last.after.b === b.value);
});
const MODES = [
  { v: "lines", k: "modeLines" },
  { v: "words", k: "modeWords" },
  { v: "chars", k: "modeChars" },
] as const;

function stats(text: string): string {
  let lines = text ? 1 : 0;
  for (let i = 0; i < text.length && lines <= MAX_INPUT_LINES; i++)
    if (text.charCodeAt(i) === 10 && i < text.length - 1) lines++;
  return `${t("lines", { n: lines > MAX_INPUT_LINES ? "50,000+" : lines.toLocaleString() })} · ${t("chars", { n: text.length.toLocaleString() })}`;
}
function snapshot(): Snapshot {
  return { a: a.value, b: b.value, nameA: nameA.value, nameB: nameB.value, baseA: baseA.value, baseB: baseB.value };
}
function restore(value: Snapshot) {
  a.value = value.a;
  b.value = value.b;
  nameA.value = value.nameA;
  nameB.value = value.nameB;
  baseA.value = value.baseA;
  baseB.value = value.baseB;
}
function announce(message: string, danger = false) {
  clearTimeout(noticeTimer);
  notice.value = message;
  noticeDanger.value = danger;
  if (!danger)
    noticeTimer = setTimeout(() => {
      notice.value = "";
    }, 3500);
}
function change(action: () => void) {
  if (adopting.value) cancelFieldAdoption();
  const before = snapshot();
  const previous = canUndo.value ? history.value : [];
  action();
  const after = snapshot();
  if (before.a !== after.a || before.b !== after.b || before.nameA !== after.nameA || before.nameB !== after.nameB) {
    history.value = [...previous.slice(-4), { before, after }];
  }
  showInputs.value = true;
}
function undo() {
  if (!canUndo.value) return;
  if (adopting.value) cancelFieldAdoption();
  const last = history.value[history.value.length - 1];
  history.value = history.value.slice(0, -1);
  restore(last.before);
  announce(t("undone"));
}
function swapSides() {
  change(() => {
    [a.value, b.value] = [b.value, a.value];
    [nameA.value, nameB.value] = [nameB.value, nameA.value];
    [baseA.value, baseB.value] = [baseB.value, baseA.value];
  });
}
function clearSide(side: Side) {
  change(() => {
    if (side === "old") {
      a.value = "";
      nameA.value = "";
      baseA.value = "";
    } else {
      b.value = "";
      nameB.value = "";
      baseB.value = "";
    }
  });
}
function loadSample() {
  change(() => {
    if (kind.value === "json") {
      a.value =
        '{\n  "service": "gateway",\n  "release": { "tag": "v2.8.0", "replicas": 3 },\n  "routing": { "timeoutMs": 1500, "legacyPort": 8080 },\n  "regions": ["cn-east", "cn-north"]\n}\n';
      b.value =
        '{\n  "service": "gateway",\n  "release": { "replicas": 5, "tag": "v2.9.0" },\n  "routing": { "timeoutMs": 2500, "retry": true },\n  "regions": ["cn-east", "cn-north", "cn-south"]\n}\n';
      nameA.value = "before.json";
      nameB.value = "after.json";
    } else {
      a.value = t("sampleA");
      b.value = t("sampleB");
      nameA.value = "before.yaml";
      nameB.value = "after.yaml";
    }
    baseA.value = a.value;
    baseB.value = b.value;
  });
  notice.value = "";
}
function errorMessage(error: unknown): string {
  if (error instanceof DiffInputError) return t(error.code);
  const detail = error instanceof Error ? error.message : String(error);
  if (/too large/i.test(detail)) return t("tooLarge");
  return t("readFailed", { detail });
}
function checkPaste(event: ClipboardEvent, side: Side) {
  const text = event.clipboardData?.getData("text/plain");
  if (text === undefined) return;
  const editor = event.target as HTMLTextAreaElement;
  const current = side === "old" ? a.value : b.value;
  try {
    validateText(replaceEditorSelection(current, editor.selectionStart, editor.selectionEnd, text));
  } catch (error) {
    event.preventDefault();
    announce(errorMessage(error), true);
  }
}
function onEditorInput(event: Event, side: Side) {
  const editor = event.target as HTMLTextAreaElement;
  const previous = side === "old" ? a.value : b.value;
  try {
    const next = reconcileEditorText(previous, editor.value);
    validateText(next);
    if (next === previous) return;
    const at = performance.now();
    const typing =
      event instanceof InputEvent &&
      /^(insertText|insertCompositionText|deleteContentBackward|deleteContentForward)$/.test(event.inputType);
    coalesceTyping = typing && at - lastKeyAt < 300;
    lastKeyAt = typing ? at : -Infinity;
    if (side === "old") a.value = next;
    else b.value = next;
  } catch (error) {
    editor.value = editorText(previous);
    announce(errorMessage(error), true);
  }
}
function syncEditorScroll(side: Side) {
  if (!linkedScroll.value || scrollLock === side || scrollLock === "both" || root.value?.closest("[inert]")) return;
  const source = side === "old" ? editorA.value : editorB.value;
  const target = side === "old" ? editorB.value : editorA.value;
  if (!source || !target) return;
  const top =
    scrollRatio(source.scrollTop, source.scrollHeight, source.clientHeight) *
    Math.max(0, target.scrollHeight - target.clientHeight);
  const left =
    scrollRatio(source.scrollLeft, source.scrollWidth, source.clientWidth) *
    Math.max(0, target.scrollWidth - target.clientWidth);
  if (Math.abs(target.scrollTop - top) < 1 && Math.abs(target.scrollLeft - left) < 1) return;
  scrollLock = side === "old" ? "new" : "old";
  target.scrollTop = top;
  target.scrollLeft = left;
  cancelAnimationFrame(scrollFrame);
  scrollFrame = requestAnimationFrame(() => {
    scrollLock = null;
  });
}
function scrollEditorsToBlock(id: number) {
  if (!showInputs.value || kind.value !== "text" || !isLine.value) return;
  const block = blocks.value[id];
  if (!block) return;
  scrollLock = "both";
  for (const [editor, line] of [
    [editorA.value, block.oldLine],
    [editorB.value, block.newLine],
  ] as const) {
    if (!editor) continue;
    const height = Number.parseFloat(getComputedStyle(editor).lineHeight) || 20;
    editor.scrollTop = Math.max(0, (line - 1) * height - editor.clientHeight / 3);
  }
  cancelAnimationFrame(scrollFrame);
  scrollFrame = requestAnimationFrame(() => {
    scrollLock = null;
  });
}
function queueViewportMeasure() {
  cancelAnimationFrame(measureFrame);
  measureFrame = requestAnimationFrame(() => {
    const body = resultBody.value;
    if (!body || root.value?.closest("[inert]") || !isLine.value) return;
    const rect = body.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    const x = rect.left + Math.min(rect.width / 2, 100);
    const at = (y: number) => document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-source-start]");
    const first = at(Math.min(rect.bottom - 1, rect.top + 31)) ?? body.querySelector<HTMLElement>("[data-source-start]");
    const all = body.querySelectorAll<HTMLElement>("[data-source-start]");
    const last = at(rect.top + body.clientHeight - 2) ?? all[all.length - 1];
    viewportRange.value =
      first && last ? { start: Number(first.dataset.sourceStart), end: Number(last.dataset.sourceEnd) } : null;
  });
}
function rowLine(row?: DisplayRow): number {
  return Math.max(1, row?.oldNo ?? 0, row?.newNo ?? 0);
}
function seekOverview(event: PointerEvent) {
  if (!fresh.value || !overview.value) return;
  overview.value.focus({ preventScroll: true });
  const rect = overview.value.getBoundingClientRect();
  const id = nearestChange(overviewChanges.value, (event.clientY - rect.top) / Math.max(1, rect.height));
  if (id >= 0) void focusBlock(id);
}
function overviewKey(event: KeyboardEvent) {
  const direction =
    event.key === "ArrowDown" || event.key === "ArrowRight"
      ? 1
      : event.key === "ArrowUp" || event.key === "ArrowLeft"
        ? -1
        : 0;
  if (direction) {
    event.preventDefault();
    event.stopPropagation();
    navigate(direction);
  } else if (event.key === "Home" || event.key === "End") {
    event.preventDefault();
    event.stopPropagation();
    void focusBlock(event.key === "Home" ? 0 : blockCount.value - 1);
  }
}
function scheduleHighlights() {
  const request = ++highlightGeneration;
  clearTimeout(highlightTimer);
  clearTimeout(highlightWatchdog);
  highlightWorker?.terminate();
  highlightWorker = null;
  if (!intraline.value || !fresh.value || !isLine.value || !root.value || root.value.closest("[inert]")) return;
  const lines = visiblePairs.value.filter((pair) => !lineHighlights.value[pair.id]);
  if (!lines.length) return;
  const options = {
    mode: "chars",
    ignoreCase: kind.value === "text" && ignoreCase.value,
    ignoreWhitespace: kind.value === "text" && ignoreWhitespace.value,
  };
  highlightTimer = setTimeout(() => {
    if (request !== highlightGeneration || disposed) return;
    let settled = false;
    const finish = (highlights?: Record<string, LineHighlight>) => {
      if (settled || disposed || request !== highlightGeneration) return;
      settled = true;
      clearTimeout(highlightWatchdog);
      highlightWorker?.terminate();
      highlightWorker = null;
      const next = highlights ?? highlightLines(lines, options, 0);
      // Keep at most the current and previous few pages in a retained document.
      const previous = Object.keys(lineHighlights.value).length > 1800 ? Object.create(null) : lineHighlights.value;
      lineHighlights.value = { ...previous, ...next };
    };
    try {
      highlightWorker = newWorker();
      highlightWorker.onmessage = (event: MessageEvent<WorkerReply>) => finish(event.data.highlights);
      highlightWorker.onerror = () => finish();
      highlightWatchdog = setTimeout(() => finish(), 1800);
      highlightWorker.postMessage({ type: "highlight", lines, oldText: "", newText: "", options });
    } catch {
      finish();
    }
  }, 30);
}
async function loadFiles(files: (File | string)[], target: Target) {
  if (!files.length) return;
  if (files.length > 2) {
    announce(t("twoFiles"), true);
    return;
  }
  if (adopting.value) cancelFieldAdoption();
  const request = ++loadGeneration;
  const destination = target === "pair" ? activeSide.value : target;
  loading.value = true;
  try {
    const loaded = await Promise.all(
      files.map(async (file) => {
        if (typeof file !== "string" && file.size > MAX_FILE_BYTES) throw new DiffInputError("tooLarge");
        const bytes =
          typeof file === "string" ? await readFileBytes(file, MAX_FILE_BYTES) : new Uint8Array(await file.arrayBuffer());
        return { name: typeof file === "string" ? baseName(file) : file.name, text: decodeTextFile(bytes) };
      }),
    );
    if (disposed || request !== loadGeneration) return;
    change(() => {
      const firstSide = loaded.length === 2 ? "old" : destination;
      if (firstSide === "old") {
        a.value = loaded[0].text;
        nameA.value = loaded[0].name;
        baseA.value = a.value;
      } else {
        b.value = loaded[0].text;
        nameB.value = loaded[0].name;
        baseB.value = b.value;
      }
      if (loaded.length === 2) {
        b.value = loaded[1].text;
        nameB.value = loaded[1].name;
        baseB.value = b.value;
      }
    });
    announce(t("fileReady", { n: loaded.length }));
  } catch (error) {
    if (!disposed && request === loadGeneration) announce(errorMessage(error), true);
  } finally {
    if (request === loadGeneration) loading.value = false;
  }
}
async function chooseFiles(target: Target) {
  if (loading.value) return;
  if (!isInApp()) {
    browserTarget = target;
    if (fileInput.value) {
      fileInput.value.multiple = target === "pair";
      fileInput.value.click();
    }
    return;
  }
  try {
    await loadFiles(
      await pickFiles({ multiple: target === "pair", title: t(target === "pair" ? "openPair" : "open") }),
      target,
    );
  } catch (error) {
    announce(errorMessage(error), true);
  }
}
function onBrowserFiles(event: Event) {
  const input = event.target as HTMLInputElement;
  const files = Array.from(input.files ?? []);
  input.value = "";
  void loadFiles(files, browserTarget);
}
function onDomDrop(event: DragEvent, target: Target) {
  if (isInApp()) return; // Native Wails drops carry paths through files:dropped.
  void loadFiles(Array.from(event.dataTransfer?.files ?? []), target);
}
async function copySide(side: Side) {
  try {
    await copyText(side === "old" ? a.value : b.value);
    announce(t("copied"));
  } catch (error) {
    announce(t("actionFailed", { detail: String(error) }), true);
  }
}
async function saveSide(side: Side) {
  try {
    const path = await saveFile(
      (side === "old" ? nameA.value : nameB.value) || (side === "old" ? "original.txt" : "modified.txt"),
      side === "old" ? a.value : b.value,
    );
    if (path && !disposed) announce(t("saved", { name: baseName(path) }));
  } catch (error) {
    announce(t("actionFailed", { detail: String(error) }), true);
  }
}
function fieldAdoptionMessage(code?: string): string {
  if (code === "arrayGap") return t("fieldArrayGap");
  if (code === "arrayShift") return t("fieldArrayShift");
  if (code === "stale") return t("fieldStale");
  if (code === "duplicate") return t("duplicate");
  if (code === "invalid" || code === "path") return t("badDocument");
  if (code === "limit") return t("fieldLimit");
  if (code === "tooLarge" || code === "tooManyLines") return t(code);
  return t("fieldAdoptFailed");
}
function adoptField(row: FieldChange, target: FieldTarget) {
  if (!canFieldAdopt.value || !fieldRows.value?.includes(row)) {
    announce(t("fieldStale"), true);
    return;
  }
  const sourceA = a.value;
  const sourceB = b.value;
  const signature = optionsKey.value;
  let worker: Worker | null = null;
  let timeout: ReturnType<typeof setTimeout> | undefined;
  let settled = false;
  adopting.value = true;
  const cleanup = () => {
    clearTimeout(timeout);
    worker?.terminate();
    worker = null;
  };
  cancelFieldAdoption = () => {
    settled = true;
    cleanup();
    adopting.value = false;
  };
  const finish = (reply: WorkerReply) => {
    if (settled || disposed) return;
    settled = true;
    cleanup();
    adopting.value = false;
    if (sourceA !== a.value || sourceB !== b.value || signature !== optionsKey.value || !fieldMode.value) {
      announce(t("fieldStale"), true);
      return;
    }
    if (reply.error || reply.adoptedText === undefined) {
      announce(fieldAdoptionMessage(reply.adoptionError ?? reply.code), true);
      return;
    }
    try {
      validateText(reply.adoptedText);
      const text = reply.adoptedText;
      change(() => {
        if (target === "old") a.value = text;
        else b.value = text;
      });
      announce(t("fieldAdopted"));
    } catch (error) {
      announce(errorMessage(error), true);
    }
  };
  try {
    worker = newWorker();
    worker.onmessage = (event: MessageEvent<WorkerReply>) => finish(event.data);
    worker.onerror = () => finish({ error: "FIELD_ADOPT_FAILED" });
    timeout = setTimeout(() => finish({ error: "FIELD_ADOPT_TIMEOUT" }), 5000);
    worker.postMessage({
      type: "adopt-field",
      oldText: sourceA,
      newText: sourceB,
      row,
      target,
      options: { mode: "lines", ignoreCase: false, ignoreWhitespace: false },
    });
  } catch {
    if (sourceA.length + sourceB.length > 40_000) {
      finish({ error: "WORKER_UNAVAILABLE" });
      return;
    }
    try {
      finish({ adoptedText: adoptJsonField(sourceA, sourceB, row, target) });
    } catch (error) {
      finish({
        error: "FIELD_ADOPT_FAILED",
        adoptionError: error instanceof FieldAdoptionError ? error.code : undefined,
        code: error instanceof FieldError ? error.code : undefined,
      });
    }
  }
}
function adoption(target: Side) {
  const block = blocks.value[activeBlock.value];
  if (!canAdopt.value || !block) return;
  try {
    const text = adoptBlock(a.value, b.value, block, target);
    validateText(text);
    change(() => {
      if (target === "old") a.value = text;
      else b.value = text;
    });
    announce(t("adopted"));
  } catch (error) {
    announce(errorMessage(error), true);
  }
}
async function focusBlock(id: number) {
  if (!fresh.value || blockCount.value === 0 || !Number.isFinite(id)) return;
  id = Math.trunc(id);
  activeBlock.value = ((id % blockCount.value) + blockCount.value) % blockCount.value;
  if (isLine.value) {
    const index = flatRows.value.findIndex((item) => !item.fold && item.row.blockId === activeBlock.value);
    if (index >= 0 && (index < pageStart.value || index >= pageStart.value + visibleRows.value.length)) {
      pageStart.value = index;
      pageTrail.value = [];
    }
  }
  await nextTick();
  root.value
    ?.querySelector<HTMLElement>(`[data-block="${activeBlock.value}"]`)
    ?.scrollIntoView({ block: "nearest", behavior: "auto" });
  scrollEditorsToBlock(activeBlock.value);
}
function navigate(direction: number) {
  if (fieldMode.value) return fieldTable.value?.navigate(direction);
  void focusBlock(activeBlock.value + direction);
}
function nextPage() {
  pageTrail.value = [...pageTrail.value, pageStart.value];
  pageStart.value += visibleRows.value.length;
}
function previousPage() {
  pageStart.value = pageTrail.value.length
    ? pageTrail.value[pageTrail.value.length - 1]
    : Math.max(0, pageStart.value - PAGE);
  pageTrail.value = pageTrail.value.slice(0, -1);
}
function expand(id: number) {
  expanded.value = new Set(expanded.value).add(id);
}
function newWorker() {
  return new Worker(new URL("./diff.worker.ts", import.meta.url), { type: "module" });
}
function comparisonFailure(reply: WorkerReply) {
  result.value = null;
  computing.value = false;
  fieldRows.value = null;
  if (reply.code === "duplicate" || reply.code === "invalid" || reply.code === "limit") {
    const side = reply.side === "old" ? t("original") : reply.side === "new" ? t("modified") : "";
    const message = t(reply.code === "duplicate" ? "duplicate" : reply.code === "invalid" ? "badDocument" : "fieldLimit");
    // Keep long paths and source values out of errors displayed in the window.
    const path = reply.code === "duplicate" && reply.path ? reply.path.slice(0, 128) : "";
    compareError.value = [side, path, message].filter(Boolean).join(" · ");
    return;
  }
  compareError.value =
    reply.code === "invalidJson"
      ? t("invalidJson", { side: t(reply.side === "old" ? "original" : "modified"), detail: reply.error ?? "" })
      : reply.code && ["tooLarge", "tooManyLines", "invalidUtf8", "binaryFile"].includes(reply.code)
        ? t(reply.code as "tooLarge" | "tooManyLines" | "invalidUtf8" | "binaryFile")
        : t("workerFailed");
}
function runComparison(request: number) {
  if (request !== generation || disposed) return;
  const sourceA = a.value;
  const sourceB = b.value;
  const signature = optionsKey.value;
  const options = {
    mode: kind.value === "json" ? ("lines" as const) : mode.value,
    ignoreWhitespace: kind.value === "text" && ignoreWhitespace.value,
    ignoreCase: kind.value === "text" && ignoreCase.value,
    timeoutMs: 150,
  };
  let settled = false;
  const accept = (reply: WorkerReply) => {
    if (disposed || request !== generation || settled) return;
    settled = true;
    clearTimeout(watchdog);
    compareWorker?.terminate();
    compareWorker = null;
    if (reply.fields && fieldMode.value) {
      comparedA = sourceA;
      comparedB = sourceB;
      completedOptions.value = signature;
      result.value = null;
      fieldRows.value = reply.fields;
      computing.value = false;
      return;
    }
    if (reply.error || !reply.result) {
      comparisonFailure(reply);
      return;
    }
    comparedA = sourceA;
    comparedB = sourceB;
    completedOptions.value = signature;
    shownA.value = reply.oldText ?? sourceA;
    shownB.value = reply.newText ?? sourceB;
    result.value = reply.result;
    expanded.value = new Set();
    pageStart.value = 0;
    pageTrail.value = [];
    activeBlock.value = 0;
    computing.value = false;
  };
  try {
    compareWorker = newWorker();
    compareWorker.onmessage = (event: MessageEvent<WorkerReply>) => accept(event.data);
    compareWorker.onerror = () => accept({ error: "WORKER_FAILED" });
    watchdog = setTimeout(() => accept({ error: "WORKER_TIMEOUT" }), 5000);
    compareWorker.postMessage({
      type: fieldMode.value ? "fields" : "compare",
      oldText: sourceA,
      newText: sourceB,
      json: kind.value === "json",
      options,
    });
  } catch {
    // A small-input fallback also keeps browser previews usable where workers are blocked.
    if (sourceA.length + sourceB.length > 40_000) {
      accept({ error: "WORKER_UNAVAILABLE" });
      return;
    }
    let side: Side = "old";
    try {
      validateText(sourceA);
      side = "new";
      validateText(sourceB);
      if (fieldMode.value) {
        accept({ fields: compareJsonFields(sourceA, sourceB) });
        return;
      }
      side = "old";
      const oldText = kind.value === "json" ? canonicalJson(sourceA) : sourceA;
      if (kind.value === "json") validateText(oldText);
      side = "new";
      const newText = kind.value === "json" ? canonicalJson(sourceB) : sourceB;
      if (kind.value === "json") validateText(newText);
      accept({ result: computeDiff(oldText, newText, options), oldText, newText });
    } catch (error) {
      if (error instanceof FieldError) {
        accept({ error: error.code, code: error.code, side: error.side, path: error.path });
        return;
      }
      accept({
        error: error instanceof Error ? error.message : String(error),
        side,
        code: error instanceof DiffInputError ? error.code : kind.value === "json" ? "invalidJson" : "workerFailed",
      });
    }
  }
}
function scheduleComparison() {
  // Explicit actions (open, paste, switch view, adopt, undo) should never wait
  // for a typing delay. Only successive keystrokes share a trailing worker.
  const deferred = coalesceTyping;
  coalesceTyping = false;
  if (adopting.value) {
    cancelFieldAdoption();
    announce(t("fieldStale"), true);
  }
  const request = ++generation;
  clearTimeout(timer);
  clearTimeout(watchdog);
  compareWorker?.terminate();
  compareWorker = null;
  compareError.value = "";
  if (fieldMode.value) {
    result.value = null;
    comparedA = comparedB = shownA.value = shownB.value = "";
  } else fieldRows.value = null;
  if ((!a.value && !b.value) || (fieldMode.value && (!a.value.trim() || !b.value.trim()))) {
    fieldRows.value = null;
    result.value = null;
    computing.value = false;
    return;
  }
  computing.value = true;
  if (deferred) {
    timer = setTimeout(() => runComparison(request), a.value.length + b.value.length > 40_000 ? 250 : 70);
  } else {
    runComparison(request);
  }
}
async function createPatch(): Promise<string> {
  const sourceA = a.value;
  const sourceB = b.value;
  const oldName = nameA.value || "original.txt";
  const newName = nameB.value || "modified.txt";
  return new Promise((resolve, reject) => {
    let worker: Worker;
    try {
      worker = newWorker();
    } catch {
      if (sourceA.length + sourceB.length > 40_000) {
        reject(new Error(t("workerFailed")));
        return;
      }
      try {
        resolve(exactPatch(sourceA, sourceB, oldName, newName));
      } catch (error) {
        reject(error);
      }
      return;
    }
    patchWorkers.add(worker);
    const timeout = setTimeout(() => finish(undefined, new Error(t("patchFailed"))), 4000);
    function finish(patch?: string, error?: Error) {
      clearTimeout(timeout);
      patchWorkers.delete(worker);
      worker.terminate();
      if (error) reject(error);
      else resolve(patch ?? "");
    }
    worker.onmessage = (event: MessageEvent<WorkerReply>) =>
      event.data.error ? finish(undefined, new Error(t("patchFailed"))) : finish(event.data.patch);
    worker.onerror = () => finish(undefined, new Error(t("workerFailed")));
    worker.postMessage({
      type: "patch",
      oldText: sourceA,
      newText: sourceB,
      oldName,
      newName,
      options: { mode: "lines", ignoreWhitespace: false, ignoreCase: false },
    });
  });
}
async function exportResult(copy = false) {
  if (!canExport.value) return;
  exporting.value = true;
  try {
    const fields = fieldMode.value;
    const payload = fields ? fieldTable.value?.report() : await createPatch();
    if (disposed || !payload) return;
    if (copy) {
      await copyText(payload);
      if (!disposed) announce(t(fields ? "fieldCopied" : "patchCopied"));
    } else {
      const path = await saveFile(fields ? "changes.json" : "changes.patch", payload);
      if (path && !disposed) announce(t("saved", { name: baseName(path) }));
    }
  } catch (error) {
    if (!disposed) announce(t("actionFailed", { detail: error instanceof Error ? error.message : String(error) }), true);
  } finally {
    exporting.value = false;
  }
}

// Handoffs choose exact line comparison for this session without writing over saved preferences.
watch(mode, (value) => {
  savedMode.value = value;
});
watch(kind, (value) => {
  savedKind.value = value;
});
watch(ignoreWhitespace, (value) => {
  savedWhitespace.value = value;
});
watch(ignoreCase, (value) => {
  savedCase.value = value;
});
watch([a, b, kind, byField, mode, ignoreWhitespace, ignoreCase], scheduleComparison, { immediate: true });
watch(result, () => {
  lineHighlights.value = Object.create(null);
  viewportRange.value = null;
});
watch(visibleRows, queueViewportMeasure, { flush: "post" });
watch([visiblePairs, intraline, fresh], scheduleHighlights, { flush: "post" });
watch([view, collapse], () => {
  pageStart.value = 0;
  pageTrail.value = [];
  expanded.value = new Set();
});
onMounted(() => {
  const sheet = root.value?.closest(".sheet");
  if (sheet && typeof MutationObserver !== "undefined") {
    visibilityObserver = new MutationObserver(() => {
      scheduleHighlights();
      queueViewportMeasure();
    });
    visibilityObserver.observe(sheet, { attributes: true, attributeFilter: ["inert"] });
  }
  if (resultBody.value && typeof ResizeObserver !== "undefined") {
    bodyObserver = new ResizeObserver(queueViewportMeasure);
    bodyObserver.observe(resultBody.value);
  }
  if (incomingFiles.length) void loadFiles(incomingFiles, "pair");
  offDrop = onFilesDropped(({ target, paths }) => {
    if (!root.value || root.value.closest("[inert]")) return;
    if (target === ROOT || target === ROOT + "-old" || target === ROOT + "-new") {
      void loadFiles(paths, target.endsWith("-old") ? "old" : target.endsWith("-new") ? "new" : "pair");
    }
  });
});
onBeforeUnmount(() => {
  disposed = true;
  cancelFieldAdoption();
  generation++;
  loadGeneration++;
  clearTimeout(timer);
  clearTimeout(watchdog);
  clearTimeout(noticeTimer);
  compareWorker?.terminate();
  highlightGeneration++;
  clearTimeout(highlightTimer);
  clearTimeout(highlightWatchdog);
  highlightWorker?.terminate();
  cancelAnimationFrame(scrollFrame);
  visibilityObserver?.disconnect();
  bodyObserver?.disconnect();
  cancelAnimationFrame(measureFrame);
  for (const worker of patchWorkers) worker.terminate();
  offDrop();
});
</script>

<template>
  <section
    :id="ROOT"
    ref="root"
    class="tool-page diff-workspace"
    data-file-drop-target
    @dragover.prevent
    @drop.prevent="onDomDrop($event, 'pair')"
    @keydown.alt.up.prevent="navigate(-1)"
    @keydown.alt.down.prevent="navigate(1)"
  >
    <input ref="fileInput" class="file-input" type="file" @change="onBrowserFiles" />
    <div class="workspace-toolbar">
      <div class="seg" :aria-label="t('changes')">
        <button :class="{ on: kind === 'text' }" :aria-pressed="kind === 'text'" @click="kind = 'text'">
          <Icon name="file-text" :size="14" />{{ t("text") }}
        </button>
        <button :class="{ on: kind === 'json' }" :aria-pressed="kind === 'json'" @click="kind = 'json'">
          <Icon name="braces" :size="14" />{{ t("json") }}
        </button>
      </div>
      <button
        class="icon-btn paired-open"
        :disabled="loading"
        :title="t('openPair')"
        :aria-label="t('openPair')"
        @click="chooseFiles('pair')"
      >
        <Icon name="folder-open" :size="15" />
      </button>
      <span class="local-note"><Icon name="shield-check" :size="13" />{{ t("local") }}</span>
      <span class="spacer" />
      <button
        class="icon-btn"
        :disabled="loading || (!a && !b)"
        :title="t('swap')"
        :aria-label="t('swap')"
        @click="swapSides"
      >
        <Icon name="arrow-left-right" :size="15" />
      </button>
      <button class="icon-btn" :disabled="!canUndo || loading" :title="t('undo')" :aria-label="t('undo')" @click="undo">
        <Icon name="undo-2" :size="15" />
      </button>
      <button class="btn sample-btn" :disabled="loading" @click="loadSample">{{ t("sample") }}</button>
      <button
        class="btn copy-patch"
        :disabled="!canExport"
        :title="fieldMode ? t('fieldCopy') + ' · ' + t('fieldExportHint') : t('copyPatch') + ' · ' + t('patchHint')"
        :aria-label="fieldMode ? t('fieldCopy') : t('copyPatch')"
        @click="exportResult(true)"
      >
        <Icon name="clipboard-copy" :size="14" /><span>{{ fieldMode ? t("fieldCopy") : t("copyPatch") }}</span>
      </button>
      <button
        class="btn primary"
        :disabled="!canExport"
        :title="t(fieldMode ? 'fieldExportHint' : 'patchHint')"
        @click="exportResult()"
      >
        <Icon name="download" :size="14" />{{ t(fieldMode ? "fieldExport" : "exportPatch") }}
      </button>
    </div>

    <p v-if="notice" class="notice" :class="{ 'notice-error': noticeDanger }" :role="noticeDanger ? 'alert' : 'status'">
      <Icon :name="noticeDanger ? 'circle-alert' : 'circle-check-big'" :size="14" />{{ notice }}
      <button class="icon-btn" :aria-label="t('clear')" @click="notice = ''"><Icon name="x" :size="13" /></button>
    </p>

    <div v-show="showInputs" class="inputs">
      <div
        :id="ROOT + '-old'"
        class="pane source source-old"
        data-file-drop-target
        @drop.stop.prevent="onDomDrop($event, 'old')"
      >
        <div class="pane-head source-head">
          <span class="source-dot" /><span class="source-label">{{ t("original") }}</span>
          <span class="filename" :title="nameA || t('unnamed')"
            >{{ nameA || t("unnamed") }}<span v-if="nameA && a !== baseA" class="dirty-dot">●</span></span
          >
          <span class="spacer" />
          <button
            class="icon-btn open-file"
            :title="t('open')"
            :aria-label="t('open')"
            :disabled="loading"
            @click="chooseFiles('old')"
          >
            <Icon name="folder-open" :size="14" /><span>{{ t("open") }}</span>
          </button>
          <button
            class="icon-btn"
            :disabled="!a"
            :title="t('copy')"
            :aria-label="t('copy') + ' · ' + t('original')"
            @click="copySide('old')"
          >
            <Icon name="clipboard-copy" :size="14" />
          </button>
          <button
            class="icon-btn"
            :disabled="(!a && !nameA) || loading"
            :title="t('clear')"
            :aria-label="t('clear') + ' · ' + t('original')"
            @click="clearSide('old')"
          >
            <Icon name="x" :size="14" />
          </button>
        </div>
        <textarea
          ref="editorA"
          :value="editorText(a)"
          :readonly="loading"
          :aria-label="t('original')"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          :placeholder="t('placeholderA')"
          @focus="activeSide = 'old'"
          @paste="checkPaste($event, 'old')"
          @input="onEditorInput($event, 'old')"
          @scroll="syncEditorScroll('old')"
        />
        <div class="source-footer">
          <span>{{ statsA }}</span><span class="spacer" /><span v-if="a" class="eol-label">{{
            finalNewline(a) ? (a.includes("\r\n") ? "CRLF" : "LF") : t("noEol")
          }}</span
          ><button
            class="icon-btn"
            :disabled="!a && !nameA"
            :title="t('saveText')"
            :aria-label="t('saveText') + ' · ' + t('original')"
            @click="saveSide('old')"
          >
            <Icon name="download" :size="12" />
          </button>
        </div>
      </div>
      <div
        :id="ROOT + '-new'"
        class="pane source source-new"
        data-file-drop-target
        @drop.stop.prevent="onDomDrop($event, 'new')"
      >
        <div class="pane-head source-head">
          <span class="source-dot" /><span class="source-label">{{ t("modified") }}</span>
          <span class="filename" :title="nameB || t('unnamed')"
            >{{ nameB || t("unnamed") }}<span v-if="nameB && b !== baseB" class="dirty-dot">●</span></span
          >
          <span class="spacer" />
          <button
            class="icon-btn open-file"
            :title="t('open')"
            :aria-label="t('open')"
            :disabled="loading"
            @click="chooseFiles('new')"
          >
            <Icon name="folder-open" :size="14" /><span>{{ t("open") }}</span>
          </button>
          <button
            class="icon-btn"
            :disabled="!b"
            :title="t('copy')"
            :aria-label="t('copy') + ' · ' + t('modified')"
            @click="copySide('new')"
          >
            <Icon name="clipboard-copy" :size="14" />
          </button>
          <button
            class="icon-btn"
            :disabled="(!b && !nameB) || loading"
            :title="t('clear')"
            :aria-label="t('clear') + ' · ' + t('modified')"
            @click="clearSide('new')"
          >
            <Icon name="x" :size="14" />
          </button>
        </div>
        <textarea
          ref="editorB"
          :value="editorText(b)"
          :readonly="loading"
          :aria-label="t('modified')"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          :placeholder="t('placeholderB')"
          @focus="activeSide = 'new'"
          @paste="checkPaste($event, 'new')"
          @input="onEditorInput($event, 'new')"
          @scroll="syncEditorScroll('new')"
        />
        <div class="source-footer">
          <span>{{ statsB }}</span><span class="spacer" /><span v-if="b" class="eol-label">{{
            finalNewline(b) ? (b.includes("\r\n") ? "CRLF" : "LF") : t("noEol")
          }}</span
          ><button
            class="icon-btn"
            :disabled="!b && !nameB"
            :title="t('saveText')"
            :aria-label="t('saveText') + ' · ' + t('modified')"
            @click="saveSide('new')"
          >
            <Icon name="download" :size="12" />
          </button>
        </div>
      </div>
    </div>

    <div class="comparison-options">
      <div v-if="kind === 'text'" class="seg mode-picker">
        <button
          v-for="option in MODES"
          :key="option.v"
          :class="{ on: mode === option.v }"
          :aria-pressed="mode === option.v"
          @click="mode = option.v"
        >
          {{ t(option.k) }}
        </button>
      </div>
      <template v-if="kind === 'text'">
        <label class="check"><input v-model="ignoreWhitespace" type="checkbox" />{{ t("ignoreWhitespace") }}</label>
        <label class="check"><input v-model="ignoreCase" type="checkbox" />{{ t("ignoreCase") }}</label>
      </template>
      <template v-else>
        <div class="seg mode-picker field-mode-picker">
          <button :class="{ on: byField }" :aria-pressed="byField" @click="byField = true">{{ t("byField") }}</button>
          <button :class="{ on: !byField }" :aria-pressed="!byField" @click="byField = false">{{ t("modeLines") }}</button>
        </div>
        <span class="json-note">{{ t(byField ? "fieldHint" : "jsonHint") }}</span>
      </template>
      <span class="spacer" />
      <button
        v-if="showInputs"
        class="icon-btn sync-toggle"
        :class="{ enabled: linkedScroll }"
        :aria-pressed="linkedScroll"
        :title="t('syncScroll')"
        :aria-label="t('syncScroll')"
        @click="linkedScroll = !linkedScroll"
      >
        <Icon name="link-2" :size="14" /><span>{{ t("syncScroll") }}</span>
      </button>
      <template v-if="!fieldMode">
        <button
          v-if="isLine || mode === 'lines' || kind === 'json'"
          class="icon-btn intraline-toggle"
          :class="{ enabled: intraline }"
          :aria-pressed="intraline"
          :aria-label="t('intraline')"
          :title="t('intraline')"
          @click="intraline = !intraline"
        >
          <Icon name="text-cursor" :size="14" />
        </button>
        <label v-if="isLine || mode === 'lines' || kind === 'json'" class="check"
          ><input v-model="collapse" type="checkbox" />{{ t("collapse") }}</label
        >
        <div class="seg view-picker">
          <button
            :class="{ on: view === 'side' }"
            :title="t('viewSide')"
            :aria-label="t('viewSide')"
            :aria-pressed="view === 'side'"
            @click="view = 'side'"
          >
            <Icon name="columns-2" :size="14" />
          </button>
          <button
            :class="{ on: view === 'inline' }"
            :title="t('viewInline')"
            :aria-label="t('viewInline')"
            :aria-pressed="view === 'inline'"
            @click="view = 'inline'"
          >
            <Icon name="text-align-start" :size="14" />
          </button>
        </div>
      </template>
    </div>
    <FieldChanges
      v-if="showFieldTable && fieldRows"
      ref="fieldTable"
      :rows="fieldRows"
      :inputs-visible="showInputs"
      :pending="computing || loading || adopting"
      :can-adopt="canFieldAdopt"
      :applying="adopting"
      :inert="computing || loading || adopting || undefined"
      @toggle="showInputs = !showInputs"
      @failure="announce(t('copyFailed'), true)"
      @adopt="adoptField"
      @blocked="announce(fieldAdoptionMessage($event), true)"
    />
    <section v-show="!showFieldTable" class="pane result" :aria-label="t('result')" :aria-busy="computing">
      <div class="pane-head result-head">
        <span class="result-label">{{ t("result") }}</span>
        <span v-if="loading || computing || exporting" class="working" role="status"
          ><span class="activity-dot" />{{ loading ? t("loading") : exporting ? t("exporting") : t("computing") }}</span
        >
        <span v-else-if="same" class="match"
          ><Icon name="check" :size="14" />{{ kind === "json" ? t("jsonIdentical") : t("identical") }}</span
        >
        <span v-else-if="summary" class="summary" role="status" :aria-label="summary" :title="summary"
          ><template v-if="result && result.added + result.removed > 0"
            ><span class="stat-added">+{{ result.added }}</span
            ><span class="stat-removed">−{{ result.removed }}</span></template
          ><span v-else>{{ summary }}</span></span
        >
        <span class="spacer" />
        <div v-if="blockCount > 0 && result" class="block-navigation">
          <button
            class="icon-btn"
            :disabled="!fresh"
            :title="t('previous')"
            :aria-label="t('previous')"
            @click="navigate(-1)"
          >
            <Icon name="arrow-up" :size="14" />
          </button>
          <label class="block-position" :title="t('changePosition', { current: activeBlock + 1, total: blockCount })"
            ><input
              type="number"
              :value="activeBlock + 1"
              min="1"
              :max="blockCount"
              :disabled="!fresh"
              :aria-label="t('changes')"
              @change="focusBlock(Number(($event.target as HTMLInputElement).value) - 1)"
            /><span>/ {{ blockCount }}</span></label
          >
          <button class="icon-btn" :disabled="!fresh" :title="t('next')" :aria-label="t('next')" @click="navigate(1)">
            <Icon name="arrow-down" :size="14" />
          </button>
        </div>
        <div v-if="canAdopt" class="adopt-actions">
          <button class="icon-btn" :title="t('adoptLeftHint')" :aria-label="t('adoptLeftHint')" @click="adoption('new')">
            <span>{{ t("adoptLeft") }}</span><Icon name="arrow-right" :size="13" />
          </button>
          <button class="icon-btn" :title="t('adoptRightHint')" :aria-label="t('adoptRightHint')" @click="adoption('old')">
            <Icon name="arrow-right" :size="13" class="reverse-icon" /><span>{{ t("adoptRight") }}</span>
          </button>
        </div>
        <button
          class="icon-btn"
          :title="showInputs ? t('hideInputs') : t('showInputs')"
          :aria-label="showInputs ? t('hideInputs') : t('showInputs')"
          :aria-expanded="showInputs"
          @click="showInputs = !showInputs"
        >
          <Icon :name="showInputs ? 'shrink' : 'expand'" :size="14" />
        </button>
      </div>
      <p v-if="note" class="result-note" role="status"><Icon name="circle-alert" :size="13" />{{ note }}</p>
      <p v-if="longLine" class="result-note">{{ t("longLine") }}</p>
      <div class="result-content">
        <div
          ref="resultBody"
          class="body selectable"
          :class="{ pending: computing && result }"
          @scroll.passive="queueViewportMeasure"
        >
          <div v-if="compareError" class="empty error-empty" role="alert">
            <Icon name="circle-alert" :size="28" />
            <h3>{{ t("errorTitle") }}</h3>
            <p>{{ compareError }}</p>
          </div>
          <div v-else-if="!result" class="empty">
            <div class="empty-icon"><Icon name="files" :size="28" /></div>
            <h3>{{ computing ? t("computing") : t("emptyTitle") }}</h3>
            <p>{{ t(fieldMode ? "needPair" : "empty") }}</p>
            <div class="empty-actions">
              <button class="btn primary" :disabled="loading" @click="chooseFiles('pair')">
                <Icon name="folder-open" :size="15" />{{ t("openPair") }}</button
              ><button class="btn" :disabled="loading" @click="loadSample">{{ t("sample") }}</button>
            </div>
            <small>{{ t("emptyHint") }}</small>
          </div>
          <template v-else-if="!isLine">
            <div v-if="view === 'inline'" class="text-diff">
              <template v-for="(span, i) in spanList" :key="i"
                ><del
                  v-if="span.type === 'del'"
                  :data-block="span.blockId"
                  :class="{ 'active-span': span.blockId === activeBlock }"
                  >{{ span.text }}</del
                ><ins
                  v-else-if="span.type === 'add'"
                  :data-block="span.blockId"
                  :class="{ 'active-span': span.blockId === activeBlock }"
                  >{{ span.text }}</ins
                ><span v-else>{{ span.text }}</span></template
              >
            </div>
            <div v-else class="two-col">
              <div class="text-diff">
                <template v-for="(span, i) in leftSpans" :key="i"
                  ><del
                    v-if="span.type === 'del'"
                    :data-block="span.blockId"
                    :class="{ 'active-span': span.blockId === activeBlock }"
                    >{{ span.text }}</del
                  ><span v-else>{{ span.text }}</span></template
                >
              </div>
              <div class="text-diff">
                <template v-for="(span, i) in rightSpans" :key="i"
                  ><ins
                    v-if="span.type === 'add'"
                    :data-block="span.blockId"
                    :class="{ 'active-span': span.blockId === activeBlock }"
                    >{{ span.text }}</ins
                  ><span v-else>{{ span.text }}</span></template
                >
              </div>
            </div>
          </template>
          <template v-else>
            <div class="column-heads" :class="{ 'inline-columns': view === 'inline' }">
              <span>{{ nameA || t("original") }}</span><span>{{ nameB || t("modified") }}</span>
            </div>
            <div v-if="same && flatRows.length === 0" class="same-state">{{ t("noChanges") }}</div>
            <div class="rows">
              <template v-for="(item, i) in paintedRows" :key="pageStart + i">
                <button
                  v-if="item.fold"
                  class="fold"
                  :data-source-start="rowLine(item.rows[0])"
                  :data-source-end="rowLine(item.rows[item.rows.length - 1])"
                  @click="expand(item.id)"
                >
                  <Icon name="chevrons-up-down" :size="12" />{{ t("unchanged", { n: item.rows.length }) }}
                </button>
                <div
                  v-else-if="view === 'side'"
                  class="diff-row side"
                  :class="[item.row.kind, { 'active-row': item.row.blockId === activeBlock }]"
                  :data-block="item.row.blockId"
                  :data-source-start="rowLine(item.row)"
                  :data-source-end="rowLine(item.row)"
                  @click="item.row.blockId !== undefined && (activeBlock = item.row.blockId)"
                >
                  <span class="no">{{ item.row.oldNo ?? "" }}</span><span
                    class="txt left"
                    :class="{ blank: item.row.oldNo === undefined }"
                    ><span class="line-sign">{{ item.row.kind === "del" || item.row.kind === "mod" ? "−" : "" }}</span
                    ><LineContent :text="item.row.oldText" :parts="item.row.leftParts"
                  /></span>
                  <span class="no right-no">{{ item.row.newNo ?? "" }}</span><span
                    class="txt right"
                    :class="{ blank: item.row.newNo === undefined }"
                    ><span class="line-sign">{{ item.row.kind === "add" || item.row.kind === "mod" ? "+" : "" }}</span
                    ><LineContent :text="item.row.newText" :parts="item.row.rightParts"
                  /></span>
                </div>
                <div
                  v-else
                  class="diff-row inline"
                  :class="[item.row.kind, { 'active-row': item.row.blockId === activeBlock }]"
                  :data-block="item.row.blockId"
                  :data-source-start="rowLine(item.row)"
                  :data-source-end="rowLine(item.row)"
                  @click="item.row.blockId !== undefined && (activeBlock = item.row.blockId)"
                >
                  <span class="no">{{ item.row.oldNo ?? "" }}</span><span class="no">{{ item.row.newNo ?? "" }}</span
                  ><span class="line-sign">{{ item.row.kind === "add" ? "+" : item.row.kind === "del" ? "−" : "" }}</span
                  ><span class="txt"><LineContent :text="item.row.text" :parts="item.row.parts" /></span>
                </div>
              </template>
            </div>
            <div
              v-for="block in blocks.filter((item) => item.eof)"
              :key="'eof-' + block.id"
              class="eof-note"
              :class="{ 'active-row': activeBlock === block.id }"
              :data-block="block.id"
            >
              {{ t("eof") }}
            </div>
          </template>
          <p v-if="result && same && rawDiffers" class="source-note">{{ t("sourceOnly") }}</p>
        </div>
        <div
          v-if="result && blockCount > 0"
          ref="overview"
          class="overview"
          role="slider"
          tabindex="0"
          aria-orientation="vertical"
          :aria-label="t('overview')"
          :aria-valuemin="1"
          :aria-valuemax="blockCount"
          :aria-valuenow="activeBlock + 1"
          :aria-valuetext="t('changePosition', { current: activeBlock + 1, total: blockCount })"
          :aria-disabled="!fresh"
          @pointerdown.prevent="seekOverview"
          @keydown="overviewKey"
        >
          <span v-if="isLine" class="overview-window" :style="railViewport" aria-hidden="true" />
          <span
            v-for="mark in railMarks"
            :key="mark.id"
            class="overview-mark"
            :class="[mark.kind, { active: activeBlock >= mark.id && activeBlock <= mark.lastId }]"
            :style="{
              top: `calc(${mark.start * 100}% - 1px)`,
              height: `max(3px, ${Math.min(100 - mark.start * 100, Math.max(0.35, (mark.end - mark.start) * 100))}%)`,
            }"
            aria-hidden="true"
          />
        </div>
      </div>
      <div v-if="result && isLine && (flatRows.length > visibleRows.length || pageStart > 0)" class="pagination">
        <span>{{
          t("pageRows", { from: pageStart + 1, to: pageStart + visibleRows.length, total: flatRows.length })
        }}</span><span class="spacer" />
        <button class="btn" :disabled="pageStart === 0" @click="previousPage">{{ t("previousPage") }}</button><button
          class="btn"
          :disabled="pageStart + visibleRows.length >= flatRows.length"
          @click="nextPage"
        >
          {{ t("nextPage") }}
        </button>
      </div>
    </section>
  </section>
</template>

<style scoped>
.diff-workspace {
  --diff-remove-fill: color-mix(in srgb, var(--danger) 6%, var(--panel));
  --diff-add-fill: color-mix(in srgb, var(--ok) 7%, var(--panel));
  gap: 9px;
  min-width: 0;
  container-type: inline-size;
  overflow: auto;
  scrollbar-width: thin;
}
.file-input {
  display: none;
}
.workspace-toolbar,
.comparison-options {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  flex-shrink: 0;
}
.workspace-toolbar {
  min-height: 32px;
}
.diff-workspace .btn,
.diff-workspace .icon-btn,
.diff-workspace .seg button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}
.diff-workspace .btn {
  min-height: 30px;
  border-radius: 8px;
  padding: 4px 11px;
  font-size: 11px;
  font-weight: 550;
}
.diff-workspace .icon-btn {
  min-width: 28px;
  min-height: 28px;
  padding: 3px 6px;
  border-radius: 7px;
  font-size: 11px;
}
.diff-workspace .icon-btn:disabled {
  opacity: 0.35;
  cursor: default;
}
.diff-workspace button {
  transition:
    color 140ms,
    background-color 140ms,
    border-color 140ms,
    box-shadow 140ms;
}
.diff-workspace button:focus-visible,
.diff-workspace input:focus-visible,
.diff-workspace textarea:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.diff-workspace .seg {
  background: var(--soft);
  padding: 2px;
  border-color: transparent;
  border-radius: 8px;
  gap: 1px;
}
.diff-workspace .seg button {
  min-height: 25px;
  border: 0;
  border-radius: 5px;
  padding: 3px 9px;
  color: var(--muted);
  font-size: 11px;
}
.diff-workspace .seg button:hover {
  color: var(--text);
}
.diff-workspace .seg button.on {
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 1px 3px color-mix(in srgb, var(--text) 8%, transparent);
}
.diff-workspace .mode-picker {
  padding: 0;
  background: transparent;
}
.diff-workspace .mode-picker button {
  padding-inline: 7px;
  font-size: 10px;
}
.diff-workspace .mode-picker button.on {
  color: var(--accent);
  background: var(--accent-soft);
  box-shadow: none;
}
.local-note {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--muted);
  font-size: 10px;
  white-space: nowrap;
}
.sample-btn,
.copy-patch {
  border-color: transparent;
  background: transparent;
}
.sample-btn:hover,
.copy-patch:hover {
  background: var(--soft);
}
.reverse-icon {
  transform: rotate(180deg);
}
.inputs {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0;
  flex: 0 0 clamp(150px, 25vh, 220px);
  min-height: 150px;
  max-height: 270px;
  border: 1px solid var(--line);
  border-radius: 11px;
  overflow: hidden;
  background: var(--panel);
}
.source {
  overflow: hidden;
  border: 0;
  border-radius: 0;
  transition: box-shadow 140ms;
}
.source-old {
  border-right: 1px solid var(--line);
}
.source:focus-within {
  box-shadow: inset 0 2px var(--accent);
}
.source-head {
  gap: 6px;
  padding: 4px 7px 4px 12px;
  min-height: 35px;
  background: color-mix(in srgb, var(--soft) 40%, var(--panel));
}
.source-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--danger);
  flex: none;
}
.source-new .source-dot {
  background: var(--ok);
}
.source-label {
  color: var(--muted);
  font-size: 10px;
  font-weight: 550;
  white-space: nowrap;
}
.filename {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font: 11px var(--mono);
}
.dirty-dot {
  color: var(--accent);
  margin-left: 5px;
  font-size: 8px;
}
.source textarea {
  display: block;
  flex: 1;
  width: 100%;
  min-height: 45px;
  margin: 0;
  padding: 11px 14px;
  resize: none;
  border: 0;
  border-radius: 0;
  color: var(--text);
  background: transparent;
  font: 12px/1.75 var(--mono);
  tab-size: 2;
  white-space: pre;
  overflow: auto;
  scrollbar-width: thin;
}
.source textarea:focus-visible {
  outline-offset: -1px;
  outline-width: 1px;
}
.source textarea::placeholder {
  color: var(--muted);
  opacity: 0.7;
  font-size: 11px;
}
.source-footer {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 9px 2px 13px;
  min-height: 24px;
  border-top: 1px solid color-mix(in srgb, var(--line) 55%, transparent);
  color: var(--muted);
  font: 9px var(--mono);
  font-variant-numeric: tabular-nums;
}
.source-footer .icon-btn {
  min-width: 20px;
  min-height: 19px;
  padding: 1px;
}
.eol-label {
  font-size: 9px;
  white-space: nowrap;
}
.comparison-options {
  gap: 6px 12px;
  min-height: 30px;
}
.check {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 10px;
  cursor: pointer;
  white-space: nowrap;
}
.check input {
  width: 12px;
  height: 12px;
  margin: 0;
  accent-color: var(--accent);
}
.json-note {
  flex: 1;
  max-width: 680px;
  color: var(--muted);
  font-size: 10px;
  line-height: 1.5;
}
.sync-toggle {
  gap: 4px !important;
  font-size: 10px !important;
}
.diff-workspace .icon-btn.enabled {
  color: var(--accent);
  background: var(--accent-soft);
}
.view-picker {
  margin-left: auto;
}
.result {
  flex: 1;
  min-height: 175px;
  border-radius: 11px;
  overflow: hidden;
}
.result-head {
  min-height: 42px;
  padding: 5px 8px 5px 13px;
  gap: 10px;
  flex-shrink: 0;
  flex-wrap: wrap;
  background: color-mix(in srgb, var(--soft) 25%, var(--panel));
}
.result-label {
  color: var(--text);
  font-size: 10px;
  font-weight: 650;
  white-space: nowrap;
}
.summary {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font: 10px var(--mono);
  font-variant-numeric: tabular-nums;
}
.stat-added,
.stat-removed {
  padding: 3px 6px;
  border-radius: 4px;
}
.stat-added {
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 8%, var(--panel));
}
.stat-removed {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 8%, var(--panel));
}
.match,
.working {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 10px;
}
.match {
  color: var(--ok);
}
.working {
  color: var(--accent);
}
.activity-dot {
  width: 5px;
  height: 5px;
  background: currentColor;
  border-radius: 50%;
  animation: breathe 1.3s ease-in-out infinite;
}
.block-navigation,
.adopt-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}
.block-navigation {
  padding: 0 2px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--panel);
}
.block-navigation .icon-btn {
  min-height: 25px;
  min-width: 25px;
}
.block-position {
  display: flex;
  align-items: center;
  gap: 3px;
  color: var(--muted);
  font: 10px var(--mono);
  white-space: nowrap;
}
.block-position input {
  width: 34px;
  min-height: 23px;
  padding: 2px 3px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--text);
  font: inherit;
  text-align: right;
  appearance: textfield;
}
.block-position input::-webkit-inner-spin-button {
  appearance: none;
}
.adopt-actions {
  gap: 5px;
  border-left: 1px solid var(--line);
  padding-left: 8px;
}
.adopt-actions .icon-btn {
  color: var(--text);
  font-size: 10px;
}
.adopt-actions .icon-btn:hover {
  color: var(--accent);
  background: var(--accent-soft);
}
.result-content {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.body {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: auto;
  position: relative;
  background: var(--panel);
  font: 12px/1.75 var(--mono);
  scrollbar-width: thin;
  transition: opacity 120ms;
}
.body.pending {
  opacity: 0.55;
  pointer-events: none;
}
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100%;
  padding: 23px 20px;
  box-sizing: border-box;
  text-align: center;
  color: var(--muted);
  font-family: var(--sans, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif);
}
.empty-icon {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  margin-bottom: 12px;
  border: 1px solid var(--line);
  border-radius: 12px;
  color: var(--accent);
  background: color-mix(in srgb, var(--soft) 40%, var(--panel));
}
.empty h3 {
  margin: 0 0 5px;
  color: var(--text);
  font-size: 16px;
  font-weight: 600;
  letter-spacing: -0.3px;
}
.empty p {
  margin: 0;
  max-width: 560px;
  font-size: 11px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.empty-actions {
  display: flex;
  justify-content: center;
  gap: 7px;
  margin-top: 15px;
}
.empty small {
  display: block;
  margin-top: 13px;
  font-size: 9px;
  line-height: 1.5;
}
.error-empty > :first-child {
  color: var(--danger);
  margin-bottom: 12px;
}
.error-empty p {
  color: var(--danger);
}
.column-heads {
  position: sticky;
  top: 0;
  z-index: 1;
  display: grid;
  grid-template-columns: 1fr 1fr;
  min-width: 500px;
  min-height: 27px;
  border-bottom: 1px solid var(--line);
  color: var(--muted);
  background: var(--panel);
  font: 10px/1.5 var(--mono);
}
.column-heads span {
  padding: 6px 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.column-heads span + span {
  border-left: 1px solid var(--line);
}
.column-heads.inline-columns {
  display: flex;
}
.rows {
  width: 100%;
  min-width: 500px;
}
.diff-row {
  display: grid;
  align-items: stretch;
  position: relative;
}
.diff-row.side {
  grid-template-columns: 39px minmax(0, 1fr) 39px minmax(0, 1fr);
}
.diff-row.inline {
  grid-template-columns: 39px 39px 16px minmax(0, 1fr);
}
.no {
  padding: 1px 8px 1px 2px;
  text-align: right;
  color: var(--muted);
  background: color-mix(in srgb, var(--soft) 50%, var(--panel));
  font-size: 10px;
  font-variant-numeric: tabular-nums;
  user-select: none;
}
.right-no {
  border-left: 1px solid var(--line);
}
.txt {
  min-width: 0;
  min-height: 1.75em;
  position: relative;
  padding: 1px 11px 1px 5px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
}
.line-sign {
  display: inline-block;
  width: 14px;
  flex: none;
  color: var(--muted);
  user-select: none;
}
.txt.blank {
  background: color-mix(in srgb, var(--soft) 50%, var(--panel));
}
.diff-row.side .txt.left,
.diff-row.side .txt.right {
  padding-left: 2px;
}
.diff-row.del .txt.left,
.diff-row.mod .txt.left,
.diff-row.inline.del .txt,
.diff-row.inline.del > .line-sign {
  background: var(--diff-remove-fill);
  --inline-highlight: color-mix(in srgb, var(--danger) 23%, var(--panel));
}
.diff-row.add .txt.right,
.diff-row.mod .txt.right,
.diff-row.inline.add .txt,
.diff-row.inline.add > .line-sign {
  background: var(--diff-add-fill);
  --inline-highlight: color-mix(in srgb, var(--ok) 25%, var(--panel));
}
.diff-row.del .txt.left .line-sign,
.diff-row.mod .txt.left .line-sign,
.diff-row.inline.del > .line-sign {
  color: var(--danger);
}
.diff-row.add .txt.right .line-sign,
.diff-row.mod .txt.right .line-sign,
.diff-row.inline.add > .line-sign {
  color: var(--ok);
}
.diff-row.active-row::after,
.eof-note.active-row::after {
  content: "";
  position: absolute;
  inset: 0;
  pointer-events: none;
  box-shadow: inset 2px 0 var(--accent);
}
.diff-row.active-row .no {
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 8%, var(--panel));
}
.fold {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  min-height: 28px;
  border: 0;
  border-top: 1px solid color-mix(in srgb, var(--line) 65%, transparent);
  border-bottom: 1px solid color-mix(in srgb, var(--line) 65%, transparent);
  color: var(--muted);
  background: color-mix(in srgb, var(--soft) 45%, var(--panel));
  font: 10px/1.5 var(--mono);
  padding: 5px;
}
.fold:hover {
  color: var(--accent);
  background: var(--accent-soft);
}
.two-col {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  min-height: 100%;
  min-width: 500px;
}
.two-col > :first-child {
  border-right: 1px solid var(--line);
}
.text-diff {
  padding: 14px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.text-diff del {
  color: var(--text);
  background: color-mix(in srgb, var(--danger) 19%, var(--panel));
  text-decoration-color: color-mix(in srgb, var(--danger) 60%, transparent);
  text-decoration-thickness: 1px;
  border-radius: 2px;
}
.text-diff ins {
  color: var(--text);
  background: color-mix(in srgb, var(--ok) 22%, var(--panel));
  text-decoration: none;
  border-radius: 2px;
}
.text-diff .active-span {
  outline: 1px solid var(--accent);
  outline-offset: 1px;
}
.overview {
  flex: 0 0 22px;
  position: relative;
  min-height: 60px;
  border-left: 1px solid var(--line);
  background: color-mix(in srgb, var(--soft) 65%, var(--panel));
  cursor: crosshair;
  overflow: hidden;
  touch-action: none;
}
.overview:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.overview[aria-disabled="true"] {
  opacity: 0.5;
  cursor: wait;
}
.overview-window {
  position: absolute;
  left: 2px;
  right: 2px;
  border: 1px solid color-mix(in srgb, var(--muted) 28%, transparent);
  background: color-mix(in srgb, var(--muted) 6%, transparent);
  border-radius: 3px;
  pointer-events: none;
}
.overview-mark {
  position: absolute;
  left: 7px;
  width: 7px;
  border-radius: 2px;
  background: var(--accent);
  pointer-events: none;
  opacity: 0.58;
  transition:
    opacity 120ms,
    width 120ms,
    left 120ms;
}
.overview-mark.add {
  background: var(--ok);
}
.overview-mark.del {
  background: var(--danger);
}
.overview-mark.active {
  left: 5px;
  width: 11px;
  background: var(--accent);
  opacity: 1;
  box-shadow: 0 0 0 1px var(--panel);
}
.result-note,
.source-note,
.eof-note {
  margin: 0;
  padding: 6px 12px;
  color: var(--muted);
  background: var(--soft);
  border-bottom: 1px solid var(--line);
  font-size: 10px;
  line-height: 1.6;
}
.result-note {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.source-note {
  background: transparent;
  border: 0;
}
.eof-note {
  position: relative;
  border-top: 1px solid var(--line);
}
.same-state {
  padding: 18px;
  color: var(--muted);
}
.pagination {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 10px;
  border-top: 1px solid var(--line);
  color: var(--muted);
  font: 10px var(--mono);
}
.pagination .btn {
  min-height: 24px;
  font-size: 10px;
}
.notice {
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 0;
  padding: 3px 8px 3px 11px;
  border: 1px solid color-mix(in srgb, var(--ok) 18%, var(--line));
  border-radius: 8px;
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 5%, var(--panel));
  font-size: 11px;
}
.notice .icon-btn {
  margin-left: auto;
  min-height: 20px;
}
.notice-error {
  border-color: color-mix(in srgb, var(--danger) 22%, var(--line));
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 5%, var(--panel));
}
.diff-workspace.file-drop-target-active .inputs,
.source.file-drop-target-active {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
  background: var(--accent-soft);
}
@keyframes breathe {
  50% {
    opacity: 0.3;
  }
}
@container (max-width: 850px) {
  .json-note,
  .local-note {
    display: none;
  }
  .source-head .open-file span:not(.wb-icon) {
    display: none;
  }
  .sync-toggle > span:not(.wb-icon) {
    display: none;
  }
  .comparison-options {
    gap: 6px 7px;
  }
  .copy-patch > span:not(.wb-icon) {
    display: none;
  }
  .copy-patch {
    padding-inline: 7px;
  }
  .result-label {
    display: none;
  }
}
@container (max-width: 620px) {
  .workspace-toolbar {
    gap: 4px;
  }
  .workspace-toolbar .btn {
    padding: 4px 8px;
    font-size: 10px;
  }
  .workspace-toolbar .seg button {
    padding: 3px 7px;
    font-size: 10px;
  }
  .copy-patch > span:not(.wb-icon) {
    display: none;
  }
  .copy-patch {
    padding: 3px 6px !important;
  }
  .source-label {
    font-size: 9px;
  }
  .source-head {
    gap: 4px;
    padding-left: 8px;
  }
  .filename {
    font-size: 10px;
  }
  .source textarea {
    padding: 9px 10px;
    font-size: 11px;
  }
  .source-footer {
    padding-left: 9px;
    gap: 4px;
  }
  .check {
    font-size: 9px;
    gap: 4px;
  }
  .comparison-options {
    gap: 5px 7px;
  }
  .diff-workspace .mode-picker button {
    padding: 3px 6px;
    font-size: 10px;
  }
  .result-head {
    min-height: 39px;
    gap: 5px 8px;
  }
  .adopt-actions {
    padding-left: 4px;
    gap: 2px;
  }
  .adopt-actions .icon-btn > span:not(.wb-icon) {
    display: none;
  }
  .adopt-actions .icon-btn {
    min-width: 25px;
    padding: 3px;
  }
  .block-position {
    font-size: 9px;
  }
  .overview {
    flex-basis: 18px;
  }
  .overview-mark {
    left: 5px;
  }
  .overview-mark.active {
    left: 3px;
  }
}
@container (max-width: 450px) {
  .inputs {
    grid-template-columns: minmax(0, 1fr);
    min-height: 238px;
    flex-basis: 238px;
  }
  .source-old {
    border-right: 0;
    border-bottom: 1px solid var(--line);
  }
  .source-head {
    min-height: 29px;
  }
  .source-footer {
    min-height: 21px;
  }
  .source textarea {
    min-height: 45px;
    padding: 7px 10px;
  }
  .json-note {
    flex-basis: 100%;
  }
  .empty {
    padding: 20px 15px;
  }
  .empty h3 {
    font-size: 15px;
  }
  .empty small {
    font-size: 9px;
  }
}
@media (max-height: 680px) {
  .empty {
    padding-block: 12px;
  }
  .empty-icon {
    display: none;
  }
  .empty h3 {
    font-size: 14px;
    margin-bottom: 3px;
  }
  .empty-actions {
    margin-top: 10px;
  }
  .empty small {
    margin-top: 8px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .diff-workspace *,
  .diff-workspace *::after {
    animation: none !important;
    transition: none !important;
    scroll-behavior: auto !important;
  }
}
</style>
