<script setup lang="ts">
// ai.chat-files: ask questions about your own files. Files are indexed on this
// computer (SQLite + full-text search, optionally embeddings); a question sends
// only the best-matching passages and the question to the AI provider.
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { Browser } from "@wailsio/runtime";
import { isInApp, settings } from "../../../stores/settings";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { formatBytes, onFilesDropped, openPath, pickFiles, pickFolder, reveal } from "../../toolkit/files";
import { copyText } from "../../toolkit/clipboard";
import { aiConfigured, aiErrorText, effectiveModel, fetchProviderModels, needsSetup, useAiRun, type AiError, type Usage } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import { loadMarkdown, type MarkdownLib } from "../text.markdown/render";
import messages from "./messages";
import * as DQ from "./docqa";
import { SYSTEM_PROMPT, buildMessages, citedNumbers, fitPassages, linkCitations, retrievalQuery, sentChars, type Passage } from "./prompts";

const ID = "ai.chat-files";
const { t, locale } = useToolI18n(messages);
const inApp = isInApp();

// ---- knowledge bases ----
const collections = ref<DQ.Collection[]>([]);
const selectedId = usePersisted(ID, "kb", "");
const sel = computed(() => collections.value.find((c) => c.id === selectedId.value) ?? null);
const status = ref<DQ.IndexStatus | null>(null);
const files = ref<DQ.FileEntry[]>([]);
const showFiles = ref(false);
const exts = ref<string[]>([]);
const creating = ref(false);
const newName = ref("");
const confirmDelete = ref(false);
const note = ref("");
const err = ref("");

async function refresh() {
  collections.value = await DQ.listCollections();
  if (selectedId.value && !sel.value) selectedId.value = "";
  if (!selectedId.value && collections.value.length) selectedId.value = collections.value[0].id;
}
async function refreshStatus() {
  if (!sel.value) {
    status.value = null;
    return;
  }
  try {
    status.value = await DQ.indexStatus(sel.value.id);
  } catch {
    status.value = null;
  }
}
async function refreshFiles() {
  files.value = sel.value && showFiles.value ? await DQ.listFiles(sel.value.id).catch(() => []) : [];
}
let timer: ReturnType<typeof setInterval> | undefined;
let wasRunning = false;
async function tick() {
  await refreshStatus();
  const running = !!status.value?.running;
  if (wasRunning && !running) {
    await refresh();
    await refreshFiles();
  }
  wasRunning = running;
}

let offDrop: () => void = () => {};
onMounted(async () => {
  if (!inApp) return;
  md.value = await loadMarkdown();
  exts.value = await DQ.supportedExts();
  await refresh();
  await tick();
  timer = setInterval(tick, 700);
  offDrop = onFilesDropped((p) => {
    if (p.target === "docqa-drop" && sel.value) void add(p.paths);
  });
});
onUnmounted(() => {
  clearInterval(timer);
  offDrop();
});
watch(selectedId, async () => {
  confirmDelete.value = false;
  note.value = "";
  err.value = "";
  preview.value = null;
  syncEmbeddingDraft();
  wasRunning = false;
  await tick();
  await refreshFiles();
});
watch(showFiles, refreshFiles);

function fail(e: unknown) {
  const code = DQ.errorCode(e);
  const msg = DQ.errorMessage(e);
  err.value = code === "DOCQA_UNSUPPORTED" ? t("errUnsupported", { list: msg }) : code === "DOCQA_BUSY" ? t("errBusy") : msg;
}

async function createKb() {
  const name = newName.value.trim();
  if (!name) return;
  err.value = "";
  try {
    const c = await DQ.createCollection(name);
    creating.value = false;
    newName.value = "";
    await refresh();
    selectedId.value = c.id;
  } catch (e) {
    fail(e);
  }
}
async function add(paths: string[]) {
  if (!sel.value || !paths.length) return;
  err.value = "";
  try {
    await DQ.addPaths(sel.value.id, paths);
    await refresh();
    await tick();
  } catch (e) {
    fail(e);
  }
}
const addFiles = async () => add(await pickFiles({ exts: exts.value.map((e) => e.replace(/^\./, "")), filterName: t("addFiles") }));
const addFolder = async () => {
  const p = await pickFolder();
  if (p) await add([p]);
};
async function dropSource(path: string) {
  if (!sel.value) return;
  try {
    await DQ.removeSource(sel.value.id, path);
    await refresh();
    await refreshFiles();
    await tick();
  } catch (e) {
    fail(e);
  }
}
async function reindex(force: boolean) {
  if (!sel.value) return;
  err.value = "";
  try {
    await DQ.startIndex(sel.value.id, force);
    await tick();
  } catch (e) {
    fail(e);
  }
}
async function removeKb() {
  if (!sel.value) return;
  try {
    await DQ.deleteCollection(sel.value.id);
    confirmDelete.value = false;
    turns.splice(0);
    selectedId.value = "";
    await refresh();
  } catch (e) {
    fail(e);
  }
}

const indexText = computed(() => {
  const s = status.value;
  if (!s || s.phase === "idle") return sel.value?.updatedAt ? t("lastIndexed", { time: new Date(sel.value.updatedAt).toLocaleString(locale.value) }) : t("idle");
  if (s.running && s.phase === "scan") return t("scanning");
  if (s.running) return t("indexing", { done: s.done, total: s.total, file: s.current.split(/[\\/]/).pop() ?? "" });
  if (s.phase === "error") return t("error", { error: s.error });
  if (s.phase === "cancelled") return t("cancelled");
  return t("doneSummary", { added: s.added, updated: s.updated, removed: s.removed, skipped: s.skipped });
});
const pct = computed(() => (status.value && status.value.total ? Math.round((100 * status.value.done) / status.value.total) : 0));
const fileStatus = (f: DQ.FileEntry) =>
  f.status === "error" ? f.error : f.status === "empty" ? t("fileEmpty") : (f.pages ? t("fileOkPages", { pages: f.pages, n: f.chunks }) : t("fileOk", { n: f.chunks })) + (f.truncated ? " · " + t("fileTruncated") : "");

// ---- embedding model ----
const embProvider = ref("");
const embModel = ref("");
const embModels = ref<string[]>([]);
const embProviders = computed(() => (settings.aiProviders ?? []).filter((p) => p.enabled && p.protocol !== "anthropic"));
function syncEmbeddingDraft() {
  embProvider.value = sel.value?.embedding.provider ?? "";
  embModel.value = sel.value?.embedding.model ?? "";
  embModels.value = [];
}
watch(() => sel.value?.embedding, syncEmbeddingDraft, { immediate: true });
async function listEmbModels() {
  if (!embProvider.value) return;
  try {
    embModels.value = (await fetchProviderModels(embProvider.value)).filter((m) => /embed|bge|e5|gte|minilm|nomic/i.test(m));
  } catch (e) {
    err.value = String((e as Error)?.message ?? e);
  }
}
async function saveEmbedding() {
  if (!sel.value) return;
  err.value = "";
  try {
    const on = !!embProvider.value && !!embModel.value.trim();
    await DQ.setEmbedding(sel.value.id, { provider: on ? embProvider.value : "", model: on ? embModel.value.trim() : "" });
    await refresh();
    if (on || sel.value.files) await reindex(false);
    note.value = t("embeddingSaved");
  } catch (e) {
    fail(e);
  }
}
const embeddingOn = computed(() => !!sel.value?.embedding.model);

// ---- asking ----
const question = ref("");
const topK = usePersisted(ID, "topk", 6);
interface PassageView extends Passage {
  on: boolean;
}
const preview = ref<{ question: string; passages: PassageView[]; mode: string; warning: string } | null>(null);
interface TurnView {
  question: string;
  passages: Passage[]; // exactly what was sent
  chars: number;
  answer: string;
  error: AiError | null;
  usage: Usage | null;
  running: boolean;
  warning: string;
  mode: string;
  none: boolean; // nothing found, nothing sent
}
const turns = reactive<TurnView[]>([]);
const run = useAiRun();
const busy = ref(false);
const md = ref<MarkdownLib | null>(null);
const chat = ref<HTMLElement | null>(null);
const expanded = reactive(new Set<string>());

const canAsk = computed(() => !!sel.value && !!question.value.trim() && !busy.value && !run.running.value && (sel.value?.files ?? 0) > 0);
const history = () => turns.filter((x) => x.answer.trim() && !x.error).map((x) => ({ question: x.question, answer: x.answer }));

async function retrieve(q: string) {
  const res = await DQ.search(sel.value!.id, retrievalQuery(q, history()), topK.value, embeddingOn.value);
  return { passages: (res.passages ?? []) as Passage[], mode: res.mode, warning: res.warning };
}
async function doPreview() {
  if (!sel.value || !question.value.trim()) return;
  err.value = "";
  busy.value = true;
  try {
    const q = question.value.trim();
    const r = await retrieve(q);
    preview.value = { question: q, mode: r.mode, warning: r.warning, passages: r.passages.map((p) => ({ ...p, on: true })) };
  } catch (e) {
    fail(e);
  } finally {
    busy.value = false;
  }
}
async function ask() {
  if (!canAsk.value || !sel.value) return;
  const q = question.value.trim();
  err.value = "";
  busy.value = true;
  let found: Passage[];
  let mode = "bm25";
  let warning = "";
  try {
    if (preview.value && preview.value.question === q) {
      found = preview.value.passages.filter((p) => p.on);
      mode = preview.value.mode;
      warning = preview.value.warning;
    } else {
      const r = await retrieve(q);
      found = r.passages;
      mode = r.mode;
      warning = r.warning;
    }
  } catch (e) {
    fail(e);
    busy.value = false;
    return;
  }
  busy.value = false;
  preview.value = null;
  question.value = "";
  const sent = fitPassages(found);
  const turn = reactive<TurnView>({ question: q, passages: sent, chars: sent.length ? sentChars(q, sent) : 0, answer: "", error: null, usage: null, running: false, warning, mode, none: sent.length === 0 });
  const prior = history();
  turns.push(turn);
  scrollDown();
  if (!sent.length) return;
  await stream(turn, prior);
}
async function stream(turn: TurnView, prior: { question: string; answer: string }[]) {
  turn.running = true;
  turn.answer = "";
  turn.error = null;
  await run.run({ toolId: ID, system: SYSTEM_PROMPT, messages: buildMessages(prior, turn.question, turn.passages), temperature: 0.2 }, (d) => {
    turn.answer += d;
    scrollDown(true);
  });
  turn.running = false;
  turn.error = run.error.value;
  turn.usage = run.usage.value;
}
async function regenerate() {
  const last = turns[turns.length - 1];
  if (!last || last.running || last.none) return;
  await stream(last, history().filter((h) => h.question !== last.question || h.answer !== last.answer));
}
function scrollDown(soft = false) {
  void nextTick(() => {
    const el = chat.value;
    if (!el) return;
    if (!soft || el.scrollHeight - el.scrollTop - el.clientHeight < 140) el.scrollTop = el.scrollHeight;
  });
}
function clearChat() {
  run.stop();
  turns.splice(0);
  expanded.clear();
  preview.value = null;
}
const html = (turn: TurnView) => (md.value ? md.value.render(linkCitations(turn.answer, turn.passages.length), { remoteImages: false }) : "");
function onAnswerClick(e: MouseEvent, ti: number) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  const m = /^#cite-(\d+)$/.exec(href);
  if (m) {
    expanded.add(`${ti}-${m[1]}`);
    void nextTick(() => document.getElementById(`dq-p-${ti}-${m[1]}`)?.scrollIntoView({ block: "nearest", behavior: "smooth" }));
  } else if (/^https?:\/\//i.test(href)) {
    void Browser.OpenURL(href).catch(() => window.open(href, "_blank", "noopener"));
  }
}
const toggle = (key: string) => (expanded.has(key) ? expanded.delete(key) : expanded.add(key));
const where = (p: Passage) => (p.page > 0 ? `${p.name} · ${t("page", { n: p.page })}` : p.name);
const copied = ref(-1);
async function copyAnswer(i: number) {
  await copyText(turns[i].answer);
  copied.value = i;
  setTimeout(() => (copied.value = -1), 1200);
}
const sendNote = computed(() => {
  const m = effectiveModel(ID);
  let s = m ? t("sendNote", { k: topK.value, model: m.label }) : t("sendNoteNoModel");
  if (embeddingOn.value && sel.value) s += " " + t("sendNoteEmbed", { emb: `${sel.value.embedding.provider}/${sel.value.embedding.model}` });
  return s;
});
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    void ask();
  }
}
</script>

<template>
  <div v-if="!inApp" class="tool-page">
    <div class="pane empty-box">
      <p class="muted">{{ t("needApp") }}</p>
    </div>
  </div>
  <div v-else class="tool-page dq">
    <!-- knowledge bases -->
    <aside id="docqa-drop" class="pane dq-side" data-file-drop-target>
      <div class="pane-head">
        <b>{{ t("kbs") }}</b>
        <span class="spacer" />
        <button class="btn" @click="creating = !creating">{{ t("newKb") }}</button>
      </div>
      <div class="dq-side-body">
        <form v-if="creating" class="dq-new" @submit.prevent="createKb">
          <input v-model="newName" type="text" :placeholder="t('kbNamePh')" maxlength="80" autofocus />
          <button class="btn primary" type="submit" :disabled="!newName.trim()">{{ t("create") }}</button>
          <button class="btn" type="button" @click="creating = false">{{ t("cancel") }}</button>
        </form>
        <ul v-if="collections.length" class="dq-list">
          <li v-for="c in collections" :key="c.id">
            <button :class="{ on: c.id === selectedId }" @click="selectedId = c.id">
              <b>{{ c.name }}</b>
              <small class="muted">{{ t("kbStats", { files: c.files, chunks: c.chunks }) }}</small>
            </button>
          </li>
        </ul>
        <p v-else-if="!creating" class="muted dq-hint">{{ t("noKbBody") }}</p>

        <template v-if="sel">
          <div class="dq-actions">
            <button class="btn" @click="addFiles">{{ t("addFiles") }}</button>
            <button class="btn" @click="addFolder">{{ t("addFolder") }}</button>
          </div>
          <p class="muted dq-hint">{{ t("dropHint") }}</p>
          <div class="section-title">{{ t("sources") }}</div>
          <ul v-if="sel.sources?.length" class="dq-sources">
            <li v-for="s in sel.sources" :key="s">
              <span class="mono" :title="s">{{ s }}</span>
              <button class="icon-btn" :title="t('removeSource')" @click="dropSource(s)">✕</button>
            </li>
          </ul>
          <p v-else class="muted dq-hint">{{ t("noSources", { exts: exts.join(" ") }) }}</p>

          <div class="dq-index">
            <div v-if="status?.running" class="dq-bar"><i :style="{ width: (status.phase === 'scan' ? 4 : Math.max(pct, 3)) + '%' }" /></div>
            <small :class="status?.phase === 'error' ? 'danger' : 'muted'">{{ indexText }}</small>
            <small v-if="status && status.failed > 0 && !status.running" class="danger">{{ t("failedFiles", { n: status.failed }) }}</small>
            <small v-if="status?.missing?.length" class="danger">{{ t("missingSources", { list: status.missing.join(", ") }) }}</small>
            <div class="dq-actions">
              <button v-if="status?.running" class="btn" @click="DQ.cancelIndex(sel.id)">{{ t("stopIndex") }}</button>
              <template v-else>
                <button class="btn" :disabled="!sel.sources?.length" @click="reindex(false)">{{ t("update") }}</button>
                <button class="btn" :disabled="!sel.sources?.length" @click="reindex(true)">{{ t("rebuild") }}</button>
              </template>
            </div>
          </div>

          <button class="dq-link" @click="showFiles = !showFiles">{{ showFiles ? t("hideFiles") : t("files", { n: sel.files }) }}</button>
          <ul v-if="showFiles" class="dq-files">
            <li v-for="f in files" :key="f.path" :class="{ bad: f.status !== 'ok' }">
              <span class="mono" :title="f.path">{{ f.path.split(/[\\/]/).pop() }}</span>
              <small :class="f.status === 'error' ? 'danger' : 'muted'">{{ fileStatus(f) }}</small>
            </li>
          </ul>

          <details class="dq-emb">
            <summary>{{ t("embedding") }}{{ embeddingOn ? " ✓" : "" }}</summary>
            <p class="muted dq-hint">{{ t("embeddingNote") }}</p>
            <label class="field">
              <span>{{ t("provider") }}</span>
              <select v-model="embProvider" @change="embModels = []">
                <option value="">{{ t("embeddingOff") }}</option>
                <option v-for="p in embProviders" :key="p.id" :value="p.id">{{ p.name }}</option>
              </select>
            </label>
            <template v-if="embProvider">
              <input v-model="embModel" type="text" list="dq-emb-models" :placeholder="t('modelPh')" />
              <datalist id="dq-emb-models"><option v-for="m in embModels" :key="m" :value="m" /></datalist>
              <button class="btn" @click="listEmbModels">{{ t("listModels") }}</button>
            </template>
            <button class="btn primary" @click="saveEmbedding">{{ t("saveEmbedding") }}</button>
          </details>

          <div class="dq-foot">
            <small class="muted">{{ t("dbSize", { size: formatBytes(sel.dbBytes, locale) }) }}</small>
            <template v-if="!confirmDelete">
              <button class="btn" @click="confirmDelete = true">{{ t("deleteKb") }}</button>
            </template>
            <template v-else>
              <small class="danger">{{ t("deleteConfirm") }}</small>
              <div class="dq-actions">
                <button class="btn" @click="removeKb">{{ t("confirmDelete") }}</button>
                <button class="btn" @click="confirmDelete = false">{{ t("cancel") }}</button>
              </div>
            </template>
          </div>
        </template>
        <p v-if="note" class="ok dq-hint">{{ note }}</p>
        <p v-if="err" class="danger dq-hint">{{ err }}</p>
      </div>
    </aside>

    <!-- chat -->
    <section class="dq-main">
      <div class="opts-row">
        <AiModelPicker :tool-id="ID" />
        <label class="dq-k">
          <select v-model.number="topK">
            <option v-for="n in [3, 6, 10, 15]" :key="n" :value="n">{{ t("topK", { n }) }}</option>
          </select>
        </label>
        <span class="spacer" />
        <button class="btn" :disabled="!turns.length" @click="clearChat">{{ t("clear") }}</button>
      </div>
      <AiSetup v-if="!aiConfigured" compact />

      <div ref="chat" class="pane dq-chat selectable">
        <div v-if="!turns.length && !preview" class="dq-empty">
          <b>{{ sel ? t("emptyChatTitle") : t("noKbTitle") }}</b>
          <p class="muted">{{ sel ? t("emptyChatBody") : t("pickKb") }}</p>
        </div>

        <article v-for="(turn, ti) in turns" :key="ti" class="dq-turn">
          <div class="dq-q">
            <small class="muted">{{ t("you") }}</small>
            <p>{{ turn.question }}</p>
          </div>
          <p v-if="turn.none" class="muted">{{ t("noPassages") }}</p>
          <template v-else>
            <p v-if="turn.warning" class="danger dq-warn">{{ t("embedFallback", { error: turn.warning }) }}</p>
            <div class="dq-a">
              <p v-if="!turn.answer && turn.running" class="muted">{{ t("thinking") }}</p>
              <div v-if="turn.answer" class="md-body" @click="onAnswerClick($event, ti)" v-html="html(turn)" />
              <p v-if="turn.error" class="danger">
                {{ aiErrorText(turn.error) }}
                <RouterLink v-if="needsSetup(turn.error)" to="/settings/ai">{{ t("openSettings") }}</RouterLink>
              </p>
              <div class="dq-a-bar">
                <small v-if="turn.usage && (turn.usage.inputTokens || turn.usage.outputTokens)" class="muted">
                  {{ t("tokens", { in: turn.usage.inputTokens, out: turn.usage.outputTokens }) }}
                </small>
                <span class="spacer" />
                <button v-if="turn.running" class="btn" @click="run.stop()">{{ t("stop") }}</button>
                <template v-else>
                  <button v-if="ti === turns.length - 1" class="btn" @click="regenerate">{{ t("regenerate") }}</button>
                  <button v-if="turn.answer" class="btn" @click="copyAnswer(ti)">{{ copied === ti ? t("copied") : t("copy") }}</button>
                </template>
              </div>
            </div>
            <div class="dq-sent">
              <div class="dq-sent-title muted">
                {{ t("sentTitle", { n: turn.passages.length, chars: turn.chars.toLocaleString(locale) }) }} ·
                {{ turn.mode === "hybrid" ? t("modeHybrid") : t("modeBm25") }}
              </div>
              <div
                v-for="(p, pi) in turn.passages"
                :id="`dq-p-${ti}-${pi + 1}`"
                :key="p.id"
                class="dq-p"
                :class="{ cited: citedNumbers(turn.answer).includes(pi + 1) }"
              >
                <div class="dq-p-head">
                  <b class="dq-n">[{{ pi + 1 }}]</b>
                  <span class="dq-p-name" :title="p.path">{{ where(p) }}</span>
                  <span class="spacer" />
                  <button class="icon-btn" :title="t('open')" @click="openPath(p.path)">↗</button>
                  <button class="icon-btn" :title="t('reveal')" @click="reveal(p.path)">⌕</button>
                  <button class="icon-btn" @click="toggle(`${ti}-${pi + 1}`)">{{ expanded.has(`${ti}-${pi + 1}`) ? t("hideText") : t("showText") }}</button>
                </div>
                <pre v-if="expanded.has(`${ti}-${pi + 1}`)" class="dq-p-text">{{ p.text }}</pre>
              </div>
            </div>
          </template>
        </article>

        <div v-if="preview" class="dq-preview">
          <div class="dq-sent-title">
            <b>{{ t("previewTitle", { n: preview.passages.filter((p) => p.on).length }) }}</b>
            · <span class="muted">{{ preview.mode === "hybrid" ? t("modeHybrid") : t("modeBm25") }}</span>
          </div>
          <p class="muted dq-hint">{{ t("previewHint") }}</p>
          <p v-if="preview.warning" class="danger dq-warn">{{ t("embedFallback", { error: preview.warning }) }}</p>
          <p v-if="!preview.passages.length" class="muted">{{ t("noPassages") }}</p>
          <div v-for="(p, pi) in preview.passages" :key="p.id" class="dq-p">
            <label class="dq-p-head">
              <input v-model="p.on" type="checkbox" />
              <b class="dq-n">{{ pi + 1 }}</b>
              <span class="dq-p-name" :title="p.path">{{ where(p) }}</span>
            </label>
            <pre class="dq-p-text">{{ p.text.length > 600 ? p.text.slice(0, 600) + "…" : p.text }}</pre>
          </div>
        </div>
      </div>

      <div class="dq-input">
        <textarea v-model="question" rows="2" :placeholder="t('askPh')" :disabled="!sel" @keydown="onKey" />
        <div class="dq-input-bar">
          <small class="muted dq-note">{{ sendNote }}</small>
          <button class="btn" :disabled="!sel || !question.trim() || busy" @click="doPreview">{{ t("preview") }}</button>
          <button v-if="run.running.value" class="btn" @click="run.stop()">{{ t("stop") }}</button>
          <button v-else class="btn primary" :disabled="!canAsk || !aiConfigured" @click="ask">{{ t("ask") }}</button>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.dq {
  flex-direction: row;
  gap: 12px;
}
.dq-side {
  width: 270px;
  flex: none;
}
.dq-side-body {
  flex: 1;
  overflow: auto;
  padding: 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.dq-new {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.dq-new input {
  flex: 1 1 100%;
}
.dq-list,
.dq-sources,
.dq-files {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.dq-list button {
  width: 100%;
  text-align: left;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  padding: 5px 8px;
  display: flex;
  flex-direction: column;
}
.dq-list button.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.dq-actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.dq-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
}
.dq-sources li,
.dq-files li {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  min-width: 0;
}
.dq-sources span,
.dq-files span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dq-files li {
  flex-direction: column;
  align-items: flex-start;
  gap: 0;
}
.dq-files li.bad small {
  white-space: normal;
}
.dq-index {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px;
  background: var(--soft);
  border-radius: 6px;
}
.dq-bar {
  height: 4px;
  border-radius: 2px;
  background: var(--line);
  overflow: hidden;
}
.dq-bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.3s;
}
.dq-link {
  align-self: flex-start;
  border: 0;
  background: none;
  color: var(--accent);
  padding: 0;
  font-size: 12px;
}
.dq-emb {
  font-size: 12px;
}
.dq-emb summary {
  cursor: pointer;
  margin-bottom: 6px;
}
.dq-emb > * {
  margin-bottom: 6px;
}
.dq-emb input,
.dq-emb select {
  width: 100%;
}
.dq-foot {
  margin-top: auto;
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: flex-start;
  padding-top: 8px;
}
.dq-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.dq-chat {
  flex: 1;
  overflow: auto;
  padding: 12px 14px;
  gap: 14px;
}
.dq-empty {
  margin: auto;
  max-width: 380px;
  text-align: center;
}
.dq-turn {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.dq-q p {
  margin: 2px 0 0;
  white-space: pre-wrap;
  font-weight: 600;
}
.dq-a {
  line-height: 1.6;
}
.dq-a p {
  margin: 0 0 6px;
}
.dq-a-bar {
  display: flex;
  align-items: center;
  gap: 6px;
}
.dq-warn {
  margin: 0;
  font-size: 12px;
}
.dq-sent {
  border-left: 2px solid var(--line);
  padding-left: 10px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.dq-sent-title {
  font-size: 12px;
}
.dq-p {
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 4px 8px;
  background: var(--panel);
}
.dq-p.cited {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.dq-p-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  min-width: 0;
}
.dq-p-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dq-n {
  color: var(--accent);
  font-family: var(--mono);
}
.dq-p-text {
  margin: 4px 0 2px;
  white-space: pre-wrap;
  word-break: break-word;
  font: 12px/1.5 var(--mono);
  max-height: 220px;
  overflow: auto;
  color: var(--text);
}
.dq-preview {
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-top: 1px dashed var(--line);
  padding-top: 10px;
}
.dq-input {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.dq-input textarea {
  width: 100%;
  resize: none;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 8px 10px;
  color: var(--text);
  font: inherit;
}
.dq-input-bar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.dq-note {
  flex: 1;
  line-height: 1.4;
}
.empty-box {
  padding: 24px;
  text-align: center;
}
.md-body :deep(pre) {
  background: var(--soft);
  padding: 10px 12px;
  border-radius: 6px;
  overflow: auto;
}
.md-body :deep(code) {
  font-family: var(--mono);
  font-size: 12px;
}
.md-body :deep(table) {
  border-collapse: collapse;
}
.md-body :deep(th),
.md-body :deep(td) {
  border: 1px solid var(--line);
  padding: 4px 8px;
}
.md-body :deep(a[href^="#cite-"]) {
  color: var(--accent);
  font-family: var(--mono);
  font-size: 11px;
  vertical-align: super;
  text-decoration: none;
}
.dq-chat > *,
.dq-side-body > * {
  flex: none;
}
</style>
