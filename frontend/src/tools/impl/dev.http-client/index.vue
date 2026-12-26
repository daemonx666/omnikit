<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { isInApp } from "../../../stores/settings";
import { networkAllowed } from "../../toolkit/network";
import { secureLoad, secureSave } from "../../toolkit/secure";
import { copyText } from "../../toolkit/clipboard";
import { baseName, formatBytes, pickFiles, pickSavePath } from "../../toolkit/files";
import { takePendingInput } from "../../../stores/handoff";
import * as DevService from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/service";
import type { HttpResponse } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/devtools/models";
import messages from "./messages";
import RowsEditor from "./RowsEditor.vue";
import { CurlParseError, parseCurl, toCurl } from "./curl";
import { buildRequest, fromCurl, METHODS, RAW_TYPES, type BodyKind, type PartRow, type RequestModel } from "./request";
import { emptyDoc, pushHistory, serializeDoc, type HistoryItem } from "./history";
import { DocumentLoadError, loadDocument, mergeLoadedDocument } from "./documentStore";
import { classify, decodeB64, decodeText, formatMs, hexDump, mimeOf, prettyJson, type BodyView } from "./response";

const ID = "dev.http-client";
const STORE = "http-client";
const TEXT_CAP = 2_000_000;
const { t, locale } = useToolI18n(messages);

const inApp = isInApp();
const allowed = computed(() => networkAllowed(ID));

// ---- stored document (history, variables, current request): encrypted ----
const doc = reactive(emptyDoc());
const m = computed<RequestModel>(() => doc.current);
const ready = ref(false);
const storeLoading = ref(false);
const storeError = ref("");
const baseline = emptyDoc();
let applyingStore = false;
let dirty = false;
let disposed = false;
let loadRevision = 0;
let saveTimer: ReturnType<typeof setTimeout> | undefined;

async function restoreDocument() {
  if (storeLoading.value || ready.value) return;
  const revision = ++loadRevision;
  storeLoading.value = true;
  storeError.value = "";
  try {
    const stored = await loadDocument(() => secureLoad(STORE));
    if (disposed || revision !== loadRevision) return;
    applyingStore = true;
    try {
      Object.assign(doc, mergeLoadedDocument(stored, baseline, doc));
    } finally {
      applyingStore = false;
    }
    ready.value = true;
    if (dirty) saveTimer = setTimeout(persist, 600);
  } catch (e) {
    if (!disposed && revision === loadRevision) {
      storeError.value = t(e instanceof DocumentLoadError && e.code === "timeout" ? "storeTimeout" : "storeReadError");
    }
  } finally {
    if (!disposed && revision === loadRevision) storeLoading.value = false;
  }
}
onMounted(() => {
  const pending = takePendingInput(ID);
  if (pending && /^\s*(\$\s+)?curl(\.exe)?\s/i.test(pending)) {
    importText.value = pending;
    doImport();
  }
  void restoreDocument();
});
watch(
  doc,
  () => {
    if (applyingStore) return;
    dirty = true;
    if (!ready.value) return;
    clearTimeout(saveTimer);
    saveTimer = setTimeout(persist, 600);
  },
  { deep: true, flush: "sync" },
);
async function persist() {
  if (!ready.value || !dirty) return;
  const snapshot = serializeDoc(doc);
  try {
    await secureSave(STORE, snapshot);
    if (serializeDoc(doc) === snapshot) dirty = false;
    storeError.value = "";
  } catch (e) {
    storeError.value = String(e instanceof Error ? e.message : e);
  }
}
onBeforeUnmount(() => {
  disposed = true;
  loadRevision++;
  clearTimeout(saveTimer);
  clearTimeout(flashTimer);
  if (ready.value && dirty) void persist();
  revokeImage();
});

// ---- tabs ----
type ReqTab = "params" | "headers" | "auth" | "body" | "options" | "vars" | "history";
type ResTab = "body" | "headers" | "cookies" | "timing";
const reqTab = usePersisted<ReqTab>(ID, "reqTab", "params");
const resTab = ref<ResTab>("body");
const REQ_TABS: ReqTab[] = ["params", "headers", "auth", "body", "options", "vars", "history"];
const reqTabLabel = (k: ReqTab) =>
  ({
    params: t("tabParams"),
    headers: t("tabHeaders"),
    auth: t("tabAuth"),
    body: t("tabBody"),
    options: t("tabOptions"),
    vars: t("tabVars"),
    history: t("tabHistory"),
  })[k];
const enabledCount = (k: ReqTab) => {
  const c = m.value;
  if (k === "params") return c.params.filter((r) => r.enabled && r.name).length;
  if (k === "headers") return c.headers.filter((r) => r.enabled && r.name).length;
  if (k === "vars") return doc.vars.filter((r) => r.enabled && r.name).length;
  if (k === "history") return doc.history.length;
  if (k === "auth") return c.auth.type !== "none" ? 1 : 0;
  if (k === "body") return c.body.kind !== "none" ? 1 : 0;
  return 0;
};

// ---- status line ----
const message = ref("");
const messageKind = ref<"ok" | "danger" | "muted">("muted");
let flashTimer: ReturnType<typeof setTimeout> | undefined;
function flash(msg: string, kind: "ok" | "danger" | "muted" = "ok") {
  message.value = msg;
  messageKind.value = kind;
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => (message.value = ""), 5000);
}

// ---- send ----
const busy = ref(false);
const error = ref("");
const notice = ref("");
const resp = shallowRef<HttpResponse | null>(null);
let currentId = "";
let cancelled = false;

interface Shown {
  kind: BodyView;
  bytes: Uint8Array;
  text: string;
  pretty: string | null;
  imageUrl: string;
}
const shown = shallowRef<Shown | null>(null);
const bodyMode = usePersisted<"pretty" | "raw">(ID, "bodyMode", "pretty");
const wrap = usePersisted(ID, "wrap", true);

const canSend = computed(() => inApp && allowed.value && !busy.value && m.value.url.trim() !== "");

function newId() {
  return typeof crypto !== "undefined" && "randomUUID" in crypto
    ? crypto.randomUUID()
    : String(Date.now()) + Math.random().toString(16).slice(2);
}
function revokeImage() {
  if (shown.value?.imageUrl) URL.revokeObjectURL(shown.value.imageUrl);
}

function errorText(e: unknown, timeoutSec: number, started: number): string {
  const s = (e instanceof Error ? e.message : String(e)).trim();
  if (cancelled || /^cancelled$/i.test(s)) return t("errCancelled");
  if (s.includes("network-disabled")) return t("errNetworkOff");
  if (
    /^timeout$/i.test(s) ||
    (timeoutSec > 0 && Date.now() - started >= timeoutSec * 1000 - 300 && /deadline|timeout|timed out/i.test(s))
  )
    return t("errTimeout");
  return t("errGeneric", { message: s });
}

async function send() {
  if (!canSend.value) return;
  const c = m.value;
  // A new attempt owns an empty result, including validation / transport failures.
  revokeImage();
  shown.value = null;
  resp.value = null;
  error.value = "";
  notice.value = "";
  if (c.body.kind === "file" && !c.body.filePath) return void (error.value = t("errFile"));
  if (c.body.kind === "multipart" && c.body.parts.some((p) => p.enabled && p.file && !p.filePath))
    return void (error.value = t("errFile"));
  let prepared: ReturnType<typeof buildRequest>;
  try {
    prepared = buildRequest(c, doc.vars, newId());
  } catch (e) {
    error.value = t("errGeneric", { message: String((e as Error)?.message ?? e) });
    return;
  }
  const { req, missing } = prepared;
  if (missing.length) notice.value = t("varsMissing", { list: missing.join(", ") });
  currentId = req.id;
  cancelled = false;
  busy.value = true;
  const started = Date.now();
  const snapshot = JSON.parse(JSON.stringify(c)) as RequestModel;
  try {
    const r = await DevService.HttpDo(req);
    if (!r) throw new Error("empty response");
    showResponse(r);
    addHistory(snapshot, r.status, r.timing.total);
  } catch (e) {
    error.value = errorText(e, req.timeoutSec, started);
    addHistory(snapshot, 0, Date.now() - started);
  } finally {
    busy.value = false;
  }
}
function cancel() {
  cancelled = true;
  if (currentId) void DevService.HttpCancel(currentId);
}

function showResponse(r: HttpResponse) {
  revokeImage();
  const bytes = decodeB64(r.bodyB64);
  const kind = classify(r.contentType, bytes);
  let text = "";
  let pretty: string | null = null;
  let imageUrl = "";
  if (kind === "text" || kind === "json") {
    text = decodeText(bytes, r.contentType);
    if (kind === "json" && text.length <= TEXT_CAP) pretty = prettyJson(text);
  } else if (kind === "image" && !r.truncated) {
    imageUrl = URL.createObjectURL(new Blob([bytes as BlobPart], { type: mimeOf(r.contentType) }));
  }
  shown.value = { kind, bytes, text, pretty, imageUrl };
  resp.value = r;
  resTab.value = "body";
}

function addHistory(request: RequestModel, status: number, ms: number) {
  const item: HistoryItem = { id: newId(), at: Date.now(), status, ms, request };
  doc.history = pushHistory(doc.history, item);
}

// ---- response display ----
const shownText = computed(() => {
  const s = shown.value;
  if (!s) return "";
  const full = bodyMode.value === "pretty" && s.pretty !== null ? s.pretty : s.text;
  return full.length > TEXT_CAP ? full.slice(0, TEXT_CAP) : full;
});
const textCut = computed(() => (shown.value?.text.length ?? 0) > TEXT_CAP);
const hex = computed(() => (shown.value?.kind === "binary" ? hexDump(shown.value.bytes, 512) : ""));
const copyBodyText = computed(() => shown.value?.text ?? "");
const statusClass = computed(() => {
  const s = resp.value?.status ?? 0;
  return s >= 200 && s < 300 ? "ok" : s >= 400 ? "danger" : "muted";
});
const timingRows = computed(() => {
  const tm = resp.value?.timing;
  if (!tm) return [];
  const rest = Math.max(0, tm.total - tm.dns - tm.connect - tm.tls - tm.firstByte);
  return [
    { label: t("dns"), v: tm.dns },
    { label: t("connect"), v: tm.connect },
    { label: t("tlsHandshake"), v: tm.tls },
    { label: t("firstByte"), v: tm.firstByte },
    { label: t("download"), v: rest },
  ].map((r) => ({ ...r, pct: tm.total > 0 ? Math.max(r.v > 0 ? 1 : 0, (r.v / tm.total) * 100) : 0 }));
});
const headerList = computed(() => resp.value?.headers ?? []);
const cookieList = computed(() => resp.value?.cookies ?? []);

function cookieAttrs(c: {
  domain: string;
  path: string;
  expires: string;
  maxAge: number;
  secure: boolean;
  httpOnly: boolean;
  sameSite: string;
}): string {
  const a: string[] = [];
  if (c.domain) a.push(`Domain=${c.domain}`);
  if (c.path) a.push(`Path=${c.path}`);
  if (c.expires) a.push(`Expires=${c.expires}`);
  if (c.maxAge) a.push(`Max-Age=${c.maxAge}`);
  if (c.secure) a.push("Secure");
  if (c.httpOnly) a.push("HttpOnly");
  if (c.sameSite) a.push(`SameSite=${c.sameSite}`);
  return a.join("; ");
}

const EXT: Record<string, string> = {
  "application/json": ".json",
  "text/html": ".html",
  "text/plain": ".txt",
  "text/css": ".css",
  "text/csv": ".csv",
  "application/xml": ".xml",
  "text/xml": ".xml",
  "application/pdf": ".pdf",
  "application/zip": ".zip",
  "image/png": ".png",
  "image/jpeg": ".jpg",
  "image/gif": ".gif",
  "image/webp": ".webp",
  "image/svg+xml": ".svg",
};
async function saveBody() {
  const r = resp.value;
  if (!r) return;
  let name = "response";
  try {
    const seg = decodeURIComponent(new URL(r.finalUrl).pathname.split("/").filter(Boolean).pop() ?? "");
    if (seg) name = seg;
  } catch {
    /* keep default */
  }
  if (!/\.[A-Za-z0-9]{1,5}$/.test(name)) name += EXT[mimeOf(r.contentType)] ?? ".bin";
  const path = await pickSavePath(name);
  if (!path) return;
  try {
    flash(t("savedTo", { path: await DevService.HttpSaveBody(r.id, path) }));
  } catch (e) {
    flash(t("saveFailed", { message: e instanceof Error ? e.message : String(e) }), "danger");
  }
}

// ---- request editing ----
const jsonError = computed(() => {
  const b = m.value.body;
  if (b.kind !== "json" || !b.text.trim() || /\{\{/.test(b.text)) return "";
  try {
    JSON.parse(b.text);
    return "";
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
});
function formatJsonBody() {
  const p = prettyJson(m.value.body.text);
  if (p !== null) m.value.body.text = p;
  else flash(t("prettyFallback"), "muted");
}
const BODY_KINDS: BodyKind[] = ["none", "json", "raw", "form", "multipart", "file"];
const bodyLabel = (k: BodyKind) =>
  ({
    none: t("bodyNone"),
    json: t("bodyJson"),
    raw: t("bodyRaw"),
    form: t("bodyForm"),
    multipart: t("bodyMultipart"),
    file: t("bodyFile"),
  })[k];

function addPart(file: boolean) {
  m.value.body.parts.push({ enabled: true, name: "", value: "", filePath: "", fileName: "", contentType: "", file });
}
async function choosePartFile(p: PartRow) {
  const [path] = await pickFiles({ multiple: false });
  if (path) {
    p.filePath = path;
    p.fileName = "";
    if (!p.name) p.name = "file";
  }
}
async function chooseBodyFile() {
  const [path] = await pickFiles({ multiple: false });
  if (path) m.value.body.filePath = path;
}

const proxyMode = computed({
  get: () => (m.value.proxy === "" ? "env" : m.value.proxy === "none" ? "none" : "custom"),
  set: (v: string) => {
    m.value.proxy =
      v === "env"
        ? ""
        : v === "none"
          ? "none"
          : m.value.proxy && m.value.proxy !== "none"
            ? m.value.proxy
            : "http://127.0.0.1:8080";
  },
});

// ---- cURL ----
const showImport = ref(false);
const importText = ref("");
const importError = ref("");
function doImport() {
  importError.value = "";
  try {
    const c = parseCurl(importText.value);
    doc.current = fromCurl(c);
    showImport.value = false;
    importText.value = "";
    reqTab.value = c.body.kind !== "none" ? "body" : "params";
    flash(
      c.warnings.length ? `${t("importDone")} · ${t("importIgnored", { list: c.warnings.join(" ") })}` : t("importDone"),
      c.warnings.length ? "muted" : "ok",
    );
  } catch (e) {
    const s = e instanceof CurlParseError ? e.message : String(e);
    importError.value =
      s === "not a curl command"
        ? t("importErrNotCurl")
        : s === "no URL"
          ? t("importErrNoUrl")
          : s.startsWith("unterminated")
            ? t("importErrQuote")
            : s;
  }
}
async function copyCurl() {
  error.value = "";
  try {
    const { req } = buildRequest(m.value, doc.vars, "");
    if (!req.url) return void (error.value = t("errUrl"));
    await copyText(toCurl(req));
    flash(t("copied"));
  } catch (e) {
    error.value = String((e as Error)?.message ?? e);
  }
}

// ---- history ----
function loadHistory(h: HistoryItem) {
  doc.current = JSON.parse(JSON.stringify(h.request)) as RequestModel;
}
function clearHistory() {
  doc.history = [];
}
function when(ts: number): string {
  return new Date(ts).toLocaleString(locale.value, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}
</script>

<template>
  <div class="tool-page hc">
    <div v-if="!inApp" class="banner">{{ t("needApp") }}</div>
    <div v-else-if="!allowed" class="banner warn">
      <b>{{ t("netOffTitle") }}</b>
      <span>{{ t("netOffBody") }}</span>
    </div>

    <div class="reqline">
      <select v-model="m.method" class="method" :aria-label="t('tabParams')">
        <option v-for="x in METHODS" :key="x" :value="x">{{ x }}</option>
      </select>
      <input
        v-model="m.url"
        type="text"
        class="url mono"
        spellcheck="false"
        autocomplete="off"
        :placeholder="t('urlPlaceholder')"
        @keydown.enter="send"
      />
      <button v-if="!busy" class="btn primary" :disabled="!canSend" @click="send">{{ t("send") }}</button>
      <button v-else class="btn" @click="cancel">{{ t("cancel") }}</button>
      <button class="btn" @click="showImport = !showImport">{{ t("importCurl") }}</button>
      <button class="btn" @click="copyCurl">{{ t("copyCurl") }}</button>
    </div>

    <div v-if="showImport" class="import pane">
      <div class="pane-head">{{ t("importTitle") }}</div>
      <textarea v-model="importText" class="mono" spellcheck="false" :placeholder="t('importPlaceholder')" />
      <div class="opts-row foot">
        <button class="btn primary" :disabled="!importText.trim()" @click="doImport">{{ t("importDo") }}</button>
        <button class="btn" @click="showImport = false">{{ t("cancel") }}</button>
        <span v-if="importError" class="danger">{{ importError }}</span>
      </div>
    </div>

    <div v-if="message || storeError || storeLoading || !m.verifyTls" class="opts-row status" aria-live="polite">
      <span v-if="!m.verifyTls" class="danger">⚠ {{ t("tlsOffWarn") }}</span>
      <span v-if="message" :class="messageKind" :title="message">{{ message }}</span>
      <span v-if="storeLoading" class="muted">{{ t("storeLoading") }}</span>
      <span v-if="storeError" class="danger">{{ storeError }}</span>
      <button v-if="!ready && !storeLoading && storeError" class="btn" @click="restoreDocument">
        {{ t("storeRetry") }}
      </button>
    </div>

    <div class="split">
      <!-- request -->
      <div class="pane">
        <div class="pane-head tabs">
          <div class="seg">
            <button v-for="k in REQ_TABS" :key="k" :class="{ on: reqTab === k }" @click="reqTab = k">
              {{ reqTabLabel(k) }}<sup v-if="enabledCount(k)" class="cnt">{{ enabledCount(k) }}</sup>
            </button>
          </div>
        </div>
        <div class="pane-body">
          <template v-if="reqTab === 'params'">
            <RowsEditor
              :rows="m.params"
              :name-placeholder="t('name')"
              :value-placeholder="t('value')"
              :add-label="t('add')"
              :remove-label="t('remove')"
            />
            <p class="hint">{{ t("paramsHint") }}</p>
          </template>

          <template v-else-if="reqTab === 'headers'">
            <RowsEditor
              :rows="m.headers"
              :name-placeholder="t('name')"
              :value-placeholder="t('value')"
              :add-label="t('add')"
              :remove-label="t('remove')"
              mono
            />
            <p class="hint">{{ t("headersHint") }}</p>
          </template>

          <template v-else-if="reqTab === 'auth'">
            <div class="seg">
              <button :class="{ on: m.auth.type === 'none' }" @click="m.auth.type = 'none'">{{ t("authNone") }}</button>
              <button :class="{ on: m.auth.type === 'bearer' }" @click="m.auth.type = 'bearer'">
                {{ t("authBearer") }}
              </button>
              <button :class="{ on: m.auth.type === 'basic' }" @click="m.auth.type = 'basic'">{{ t("authBasic") }}</button>
            </div>
            <div v-if="m.auth.type === 'bearer'" class="field top">
              <label>{{ t("token") }}</label>
              <input v-model="m.auth.token" type="text" class="mono" spellcheck="false" autocomplete="off" />
            </div>
            <template v-if="m.auth.type === 'basic'">
              <div class="field top">
                <label>{{ t("user") }}</label>
                <input v-model="m.auth.user" type="text" spellcheck="false" autocomplete="off" />
              </div>
              <div class="field">
                <label>{{ t("pass") }}</label>
                <input v-model="m.auth.pass" type="password" autocomplete="off" />
              </div>
            </template>
            <p v-if="m.auth.type !== 'none'" class="hint">{{ t("authHint") }}</p>
          </template>

          <template v-else-if="reqTab === 'body'">
            <div class="seg">
              <button v-for="k in BODY_KINDS" :key="k" :class="{ on: m.body.kind === k }" @click="m.body.kind = k">
                {{ bodyLabel(k) }}
              </button>
            </div>
            <div v-if="m.body.kind === 'json' || m.body.kind === 'raw'" class="textwrap">
              <div v-if="m.body.kind === 'raw'" class="opts-row">
                <label class="muted">{{ t("contentType") }}</label>
                <input v-model="m.body.contentType" type="text" list="hc-types" class="mono ct" spellcheck="false" />
                <datalist id="hc-types">
                  <option v-for="x in RAW_TYPES" :key="x" :value="x" />
                </datalist>
              </div>
              <div v-else class="opts-row">
                <button class="btn" :disabled="!m.body.text.trim() || !!jsonError" @click="formatJsonBody">
                  {{ t("jsonFormat") }}
                </button>
                <span v-if="jsonError" class="danger small">{{ t("jsonInvalid", { message: jsonError }) }}</span>
              </div>
              <textarea
                v-model="m.body.text"
                class="mono code"
                spellcheck="false"
                autocomplete="off"
                :placeholder="m.body.kind === 'json' ? t('bodyPlaceholderJson') : t('bodyPlaceholderRaw')"
              />
            </div>
            <RowsEditor
              v-else-if="m.body.kind === 'form'"
              class="top"
              :rows="m.body.form"
              :name-placeholder="t('name')"
              :value-placeholder="t('value')"
              :add-label="t('add')"
              :remove-label="t('remove')"
            />
            <div v-else-if="m.body.kind === 'multipart'" class="rows top">
              <div v-for="(p, i) in m.body.parts" :key="i" class="part">
                <input v-model="p.enabled" type="checkbox" />
                <input v-model="p.name" type="text" :placeholder="t('name')" spellcheck="false" />
                <span class="muted kind">{{ p.file ? t("partFile") : t("partText") }}</span>
                <input v-if="!p.file" v-model="p.value" type="text" :placeholder="t('value')" spellcheck="false" />
                <button v-else class="btn pick" :title="p.filePath" @click="choosePartFile(p)">
                  {{ p.filePath ? baseName(p.filePath) : t("chooseFile") }}
                </button>
                <button class="icon-btn" :title="t('remove')" :aria-label="t('remove')" @click="m.body.parts.splice(i, 1)">
                  ✕
                </button>
              </div>
              <div class="opts-row">
                <button class="btn" @click="addPart(false)">+ {{ t("add") }}</button>
                <button class="btn" @click="addPart(true)">+ {{ t("addFile") }}</button>
              </div>
            </div>
            <div v-else-if="m.body.kind === 'file'" class="field top">
              <div class="opts-row">
                <button class="btn" @click="chooseBodyFile">{{ t("chooseFile") }}</button>
                <span class="mono path" :title="m.body.filePath">{{ m.body.filePath || t("noFile") }}</span>
              </div>
              <p class="hint">{{ t("fileBodyHint") }}</p>
            </div>
          </template>

          <template v-else-if="reqTab === 'options'">
            <div class="field">
              <label>{{ t("timeout") }}</label>
              <input v-model.number="m.timeoutSec" type="number" min="0" step="1" class="num" />
            </div>
            <label class="check"><input v-model="m.follow" type="checkbox" /> {{ t("follow") }}</label>
            <div>
              <label class="check"><input v-model="m.verifyTls" type="checkbox" /> {{ t("verifyTls") }}</label>
              <p v-if="!m.verifyTls" class="danger hint">⚠ {{ t("tlsOffWarn") }}</p>
            </div>
            <div class="field top">
              <label>{{ t("proxy") }}</label>
              <select v-model="proxyMode">
                <option value="env">{{ t("proxyEnv") }}</option>
                <option value="none">{{ t("proxyNone") }}</option>
                <option value="custom">{{ t("proxyCustom") }}</option>
              </select>
              <input
                v-if="proxyMode === 'custom'"
                v-model="m.proxy"
                type="text"
                class="mono"
                :placeholder="t('proxyUrl')"
                spellcheck="false"
              />
            </div>
          </template>

          <template v-else-if="reqTab === 'vars'">
            <RowsEditor
              :rows="doc.vars"
              :name-placeholder="t('name')"
              :value-placeholder="t('value')"
              :add-label="t('add')"
              :remove-label="t('remove')"
              mono
            />
            <p class="hint">{{ t("varsHint") }}</p>
          </template>

          <template v-else>
            <div v-if="!doc.history.length" class="muted">{{ t("historyEmpty") }}</div>
            <template v-else>
              <button class="btn" @click="clearHistory">{{ t("historyClear") }}</button>
              <ul class="hist">
                <li v-for="h in doc.history" :key="h.id">
                  <button class="hist-item" :title="h.request.url" @click="loadHistory(h)">
                    <span class="verb mono">{{ h.request.method }}</span>
                    <span class="hurl mono">{{ h.request.url || "—" }}</span>
                    <span class="hmeta" :class="h.status >= 200 && h.status < 400 ? 'ok' : 'danger'">{{
                      h.status || t("historyFailed")
                    }}</span>
                    <span class="hmeta muted">{{ when(h.at) }}</span>
                  </button>
                </li>
              </ul>
            </template>
          </template>
        </div>
      </div>

      <!-- response -->
      <div class="pane">
        <div class="pane-head tabs">
          <div class="seg">
            <button :class="{ on: resTab === 'body' }" @click="resTab = 'body'">{{ t("resBody") }}</button>
            <button :class="{ on: resTab === 'headers' }" @click="resTab = 'headers'">
              {{ t("resHeaders") }}<sup v-if="headerList.length" class="cnt">{{ headerList.length }}</sup>
            </button>
            <button :class="{ on: resTab === 'cookies' }" @click="resTab = 'cookies'">
              {{ t("resCookies") }}<sup v-if="cookieList.length" class="cnt">{{ cookieList.length }}</sup>
            </button>
            <button :class="{ on: resTab === 'timing' }" @click="resTab = 'timing'">{{ t("resTiming") }}</button>
          </div>
          <span class="spacer" />
          <template v-if="resp">
            <span class="badge" :class="statusClass">{{ resp.status }} {{ resp.statusText }}</span>
            <span class="muted">{{ formatMs(resp.timing.total, locale) }} · {{ formatBytes(resp.size, locale) }}</span>
          </template>
        </div>
        <div class="pane-body res-body">
          <div v-if="busy" class="muted">{{ t("sending") }}</div>
          <div v-else-if="error" class="danger err">{{ error }}</div>
          <div v-else-if="!resp" class="muted">{{ t("resEmpty") }}</div>
          <template v-else>
            <p v-if="notice" class="danger hint">{{ notice }}</p>
            <template v-if="resTab === 'body' && shown">
              <div class="opts-row">
                <div v-if="shown.kind === 'json' && shown.pretty !== null" class="seg">
                  <button :class="{ on: bodyMode === 'pretty' }" @click="bodyMode = 'pretty'">{{ t("viewPretty") }}</button>
                  <button :class="{ on: bodyMode === 'raw' }" @click="bodyMode = 'raw'">{{ t("viewRaw") }}</button>
                </div>
                <label v-if="shown.kind === 'json' || shown.kind === 'text'" class="check"
                  ><input v-model="wrap" type="checkbox" /> {{ t("wrap") }}</label
                >
                <span class="spacer" />
                <button v-if="shown.kind === 'json' || shown.kind === 'text'" class="btn" @click="copyText(copyBodyText)">
                  {{ t("copyBody") }}
                </button>
                <button class="btn" @click="saveBody">{{ t("saveBody") }}</button>
              </div>
              <p v-if="shown.kind === 'json' && shown.pretty === null" class="muted hint" role="status">
                {{ t("prettyFallback") }}
              </p>
              <p v-if="resp.truncated" class="danger hint">
                {{
                  t("truncated", { size: formatBytes(resp.size, locale), shown: formatBytes(shown.bytes.length, locale) })
                }}
              </p>
              <p v-if="textCut" class="muted hint">{{ t("textCut", { n: TEXT_CAP.toLocaleString(locale) }) }}</p>
              <p v-if="resp.redirects && resp.redirects.length" class="muted hint">
                {{ t("redirects", { n: resp.redirects.length, url: resp.finalUrl }) }}
              </p>
              <div v-if="shown.kind === 'empty'" class="muted">{{ t("emptyBody") }}</div>
              <pre
                v-else-if="shown.kind === 'json' || shown.kind === 'text'"
                class="mono selectable out"
                :class="{ wrap }"
                >{{ shownText }}</pre>
              <div v-else-if="shown.kind === 'image'" class="img">
                <img v-if="shown.imageUrl" :src="shown.imageUrl" :alt="t('imageAlt')" />
                <pre v-else class="mono selectable out">{{ hexDump(shown.bytes, 512) }}</pre>
              </div>
              <template v-else>
                <p class="muted hint">
                  {{ t("binaryNote", { type: mimeOf(resp.contentType) || "?", n: Math.min(512, shown.bytes.length) }) }}
                </p>
                <pre class="mono selectable out">{{ hex }}</pre>
              </template>
            </template>

            <table v-else-if="resTab === 'headers'" class="data">
              <tbody>
                <tr v-for="(h, i) in headerList" :key="i">
                  <td class="mono hname">{{ h.name }}</td>
                  <td class="mono selectable hval">{{ h.value }}</td>
                </tr>
                <tr v-if="!headerList.length">
                  <td class="muted">{{ t("noHeaders") }}</td>
                </tr>
              </tbody>
            </table>

            <template v-else-if="resTab === 'cookies'">
              <p v-if="!cookieList.length" class="muted">{{ t("noCookies") }}</p>
              <table v-else class="data">
                <thead>
                  <tr>
                    <th>{{ t("cookieName") }}</th>
                    <th>{{ t("cookieValue") }}</th>
                    <th>{{ t("cookieAttrs") }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(c, i) in cookieList" :key="i">
                    <td class="mono">{{ c.name }}</td>
                    <td class="mono selectable hval">{{ c.value }}</td>
                    <td class="muted small">{{ cookieAttrs(c) }}</td>
                  </tr>
                </tbody>
              </table>
            </template>

            <template v-else-if="resTab === 'timing'">
              <div v-for="r in timingRows" :key="r.label" class="trow">
                <span class="tl">{{ r.label }}</span>
                <span class="bar"><i :style="{ width: r.pct + '%' }" /></span>
                <span class="tv mono">{{ formatMs(r.v, locale) }}</span>
              </div>
              <div class="trow total">
                <span class="tl">{{ t("total") }}</span>
                <span class="bar" />
                <span class="tv mono">{{ formatMs(resp.timing.total, locale) }}</span>
              </div>
              <p class="hint">{{ t("timingReused") }}</p>
              <table class="data meta">
                <tbody>
                  <tr v-if="resp.proto">
                    <td class="muted">{{ t("protocol") }}</td>
                    <td class="mono">{{ resp.proto }}</td>
                  </tr>
                  <tr v-if="resp.tlsVersion">
                    <td class="muted">{{ t("tls") }}</td>
                    <td class="mono">{{ resp.tlsVersion }}</td>
                  </tr>
                  <tr v-if="resp.remoteAddr">
                    <td class="muted">{{ t("remote") }}</td>
                    <td class="mono">{{ resp.remoteAddr }}</td>
                  </tr>
                </tbody>
              </table>
            </template>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.hc {
  gap: 8px;
  min-width: 0;
}
.banner {
  padding: 8px 12px;
  border-radius: var(--radius);
  background: var(--accent-soft);
  border: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.banner.warn {
  background: var(--soft);
}
.reqline {
  display: flex;
  gap: 6px;
  align-items: center;
}
.method {
  width: 96px;
  font-weight: 600;
}
.url {
  flex: 1;
  min-width: 0;
  padding: 5px 8px;
}
.import textarea {
  height: 90px;
  border: 0;
  border-bottom: 1px solid var(--line);
  padding: 8px 12px;
  background: transparent;
  resize: none;
  outline: none;
}
.foot {
  padding: 6px 10px;
}
.status {
  min-height: 0;
  font-size: 12px;
}
.split {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 10px;
}
.tabs {
  padding: 4px 8px;
}
.tabs .seg button {
  padding: 2px 8px;
  white-space: nowrap;
}
.cnt {
  margin-left: 2px;
  font-size: 10px;
  opacity: 0.8;
}
.pane-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.top {
  margin-top: 4px;
}
.field {
  margin-bottom: 0;
}
.num {
  width: 100px;
}
.textwrap {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
  min-height: 160px;
}
.code {
  flex: 1;
  min-height: 140px;
  resize: none;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 8px;
  tab-size: 2;
  white-space: pre;
}
.ct {
  width: 220px;
}
.part {
  display: grid;
  grid-template-columns: 18px minmax(0, 1fr) 40px minmax(0, 1.4fr) 28px;
  gap: 6px;
  align-items: center;
}
.part input[type="text"] {
  min-width: 0;
  width: 100%;
}
.pick {
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}
.kind,
.small {
  font-size: 11px;
}
.path {
  overflow-wrap: anywhere;
  font-size: 12px;
}
.hist {
  list-style: none;
  margin: 6px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.hist-item {
  width: 100%;
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr) auto;
  grid-template-areas: "v u s" "v u t";
  gap: 0 8px;
  text-align: left;
  border: 0;
  background: none;
  padding: 4px 6px;
  border-radius: 6px;
}
.hist-item:hover {
  background: var(--soft);
}
.verb {
  grid-area: v;
  font-weight: 600;
  font-size: 11px;
}
.hurl {
  grid-area: u;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
}
.hmeta {
  font-size: 11px;
  text-align: right;
}
.badge {
  font-weight: 600;
  padding: 1px 8px;
  border-radius: 10px;
  background: var(--soft);
  white-space: nowrap;
}
.badge.ok {
  color: var(--ok);
}
.badge.danger {
  color: var(--danger);
}
.res-body pre.out {
  margin: 0;
  flex: 1;
  min-height: 0;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre;
  overflow: auto;
}
.res-body pre.out.wrap {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.err {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.img {
  overflow: auto;
}
.img img {
  max-width: 100%;
  background: repeating-conic-gradient(var(--soft) 0 25%, var(--panel) 0 50%) 0 0 / 16px 16px;
  border: 1px solid var(--line);
}
.hname {
  white-space: nowrap;
  vertical-align: top;
  color: var(--muted);
  width: 1%;
}
.hval {
  overflow-wrap: anywhere;
}
.trow {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr) 80px;
  align-items: center;
  gap: 8px;
}
.trow .bar {
  height: 8px;
  border-radius: 4px;
  background: var(--soft);
  overflow: hidden;
}
.trow .bar i {
  display: block;
  height: 100%;
  background: var(--accent);
}
.trow .tv {
  text-align: right;
  font-size: 12px;
}
.trow.total {
  font-weight: 600;
  border-top: 1px solid var(--line);
  padding-top: 6px;
}
.meta td {
  border-bottom: 0;
}
</style>
