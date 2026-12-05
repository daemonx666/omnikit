<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { copyText } from "../../toolkit/clipboard";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import { secureLoad, secureSave } from "../../toolkit/secure";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import {
  ALGORITHMS,
  type Account,
  type Algorithm,
  exportText,
  fromDraft,
  generateCode,
  groupCode,
  importUris,
  newId,
  parseAccounts,
  secondsRemaining,
  serializeAccounts,
} from "./totp";

const ID = "security.totp";
const { t } = useToolI18n(messages);
type Key = Parameters<typeof t>[0];

const accounts = ref<Account[]>([]);
const state = ref<"loading" | "ready" | "unreadable">("loading");
const droppedCount = ref(0);
const saveError = ref("");
const query = ref("");
const now = ref(Date.now());
let timer: ReturnType<typeof setInterval> | undefined;

// add panel
const pending = takePendingInput(ID);
const adding = ref(!!pending && /^otpauth:\/\//i.test(pending.trim()));
const addTab = ref<"uri" | "manual">("uri");
const uriText = ref(adding.value ? pending!.trim() : "");
const addMessage = ref<{ text: string; ok: boolean } | null>(null);
const draft = ref({ issuer: "", label: "", secret: "", digits: 6 as 6 | 8, period: 30, algorithm: "SHA1" as Algorithm });

// per-card state
const confirmId = ref("");
const editId = ref("");
const editIssuer = ref("");
const editLabel = ref("");
const copiedId = ref("");
const resetArmed = ref(false);

// export
const exporting = ref(false);
const exportMessage = ref("");

onMounted(async () => {
  try {
    const r = parseAccounts(await secureLoad("totp"));
    if (r.ok) {
      accounts.value = r.accounts;
      droppedCount.value = r.dropped;
      state.value = "ready";
    } else state.value = "unreadable";
  } catch {
    state.value = "unreadable";
  }
  timer = setInterval(() => (now.value = Date.now()), 500);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  accounts.value = [];
  draft.value.secret = "";
  uriText.value = "";
});

async function persist() {
  if (state.value !== "ready") return;
  try {
    await secureSave("totp", serializeAccounts(accounts.value));
    saveError.value = "";
  } catch (e) {
    saveError.value = t("saveFailed", { message: e instanceof Error ? e.message : String(e) });
  }
}

function startFresh() {
  if (!resetArmed.value) return void (resetArmed.value = true);
  accounts.value = [];
  state.value = "ready";
  resetArmed.value = false;
}

// ---- codes ----
const codeCache = new Map<string, string>();
function codeOf(a: Account): string {
  const counter = Math.floor(now.value / 1000 / a.period);
  const key = `${a.id}:${counter}:${a.secret}:${a.algorithm}:${a.digits}:${a.period}`;
  let c = codeCache.get(key);
  if (c === undefined) {
    if (codeCache.size > 500) codeCache.clear();
    c = generateCode(a, now.value);
    codeCache.set(key, c);
  }
  return c;
}

const RING = 2 * Math.PI * 15;
const rows = computed(() => {
  const q = query.value.trim().toLowerCase();
  return accounts.value
    .filter((a) => !q || `${a.issuer} ${a.label}`.toLowerCase().includes(q))
    .map((a) => {
      const left = secondsRemaining(a.period, now.value);
      const frac = (left - (now.value % 1000) / 1000) / a.period;
      return {
        a,
        code: codeOf(a),
        left,
        offset: RING * (1 - Math.max(0, Math.min(1, frac))),
        name: a.issuer || a.label || t("noName"),
      };
    });
});

async function copy(a: Account, code: string) {
  await copyText(code);
  copiedId.value = a.id;
  setTimeout(() => {
    if (copiedId.value === a.id) copiedId.value = "";
  }, 1200);
}

// ---- add ----
async function addFromUris() {
  const r = importUris(uriText.value, accounts.value);
  if (!r.added.length && !r.errors.length && !r.duplicates) return;
  accounts.value = [...accounts.value, ...r.added];
  let text = t("importResult", { added: r.added.length });
  if (r.duplicates) text += t("importDuplicates", { n: r.duplicates });
  if (r.errors.length) text += t("importErrors", { n: r.errors.length, first: r.errors[0].line, reason: t(`err_${r.errors[0].error}` as Key) });
  addMessage.value = { text, ok: r.errors.length === 0 };
  if (r.added.length) {
    await persist();
    if (!r.errors.length) uriText.value = "";
  }
}
async function addManual() {
  const r = fromDraft(draft.value);
  if (!r.ok) return void (addMessage.value = { text: t(`err_${r.error}` as Key), ok: false });
  accounts.value = [...accounts.value, { id: newId(), ...r.account }];
  draft.value = { issuer: "", label: "", secret: "", digits: 6, period: 30, algorithm: "SHA1" };
  addMessage.value = { text: t("importResult", { added: 1 }), ok: true };
  await persist();
}

// ---- edit / delete ----
function startEdit(a: Account) {
  confirmId.value = "";
  editId.value = a.id;
  editIssuer.value = a.issuer;
  editLabel.value = a.label;
}
async function saveEdit() {
  if (!editIssuer.value.trim() && !editLabel.value.trim()) return;
  accounts.value = accounts.value.map((a) => (a.id === editId.value ? { ...a, issuer: editIssuer.value.trim(), label: editLabel.value.trim() } : a));
  editId.value = "";
  await persist();
}
async function remove(id: string) {
  accounts.value = accounts.value.filter((a) => a.id !== id);
  confirmId.value = "";
  await persist();
}

// ---- export ----
async function doExport() {
  if (!accounts.value.length) return;
  const p = await saveFile("omnikit-totp-accounts.txt", exportText(accounts.value));
  exportMessage.value = p ? t("exportSaved", { path: p }) : "";
  if (p) exporting.value = false;
}
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <input v-model="query" type="text" class="q" spellcheck="false" :placeholder="t('search')" />
      <span class="spacer"></span>
      <button class="btn" :disabled="state !== 'ready' || !accounts.length" @click="exporting = !exporting; exportMessage = ''">{{ t("export") }}</button>
      <button class="btn primary" :disabled="state !== 'ready'" @click="adding = !adding; addMessage = null">{{ t("add") }}</button>
    </div>

    <div v-if="state === 'unreadable'" class="pane box">
      <p class="danger">{{ t("loadFailed") }}</p>
      <div><button class="btn" @click="startFresh">{{ resetArmed ? t("startFreshConfirm") : t("startFresh") }}</button></div>
    </div>

    <div v-if="exporting" class="pane box">
      <b>{{ t("exportTitle") }}</b>
      <p class="danger">{{ t("exportWarn") }}</p>
      <div class="line">
        <button class="btn primary" @click="doExport">{{ t("exportSave") }}</button>
        <button class="btn" @click="exporting = false">{{ t("cancel") }}</button>
      </div>
    </div>
    <p v-if="exportMessage" class="hint ok">{{ exportMessage }}</p>

    <div v-if="adding && state === 'ready'" class="pane box">
      <div class="line">
        <div class="seg">
          <button :class="{ on: addTab === 'uri' }" @click="addTab = 'uri'">{{ t("byUri") }}</button>
          <button :class="{ on: addTab === 'manual' }" @click="addTab = 'manual'">{{ t("manual") }}</button>
        </div>
        <span class="spacer"></span>
        <button class="icon-btn" @click="adding = false">{{ t("close") }}</button>
      </div>
      <template v-if="addTab === 'uri'">
        <textarea v-model="uriText" class="input uri mono" spellcheck="false" :placeholder="t('uriPlaceholder')"></textarea>
        <div class="line">
          <button class="btn primary" :disabled="!uriText.trim()" @click="addFromUris">{{ t("addUri") }}</button>
        </div>
      </template>
      <template v-else>
        <div class="form">
          <div class="field"><label>{{ t("issuer") }}</label><input v-model="draft.issuer" type="text" /></div>
          <div class="field"><label>{{ t("account") }}</label><input v-model="draft.label" type="text" /></div>
          <div class="field wide"><label>{{ t("secret") }}</label><input v-model="draft.secret" type="text" class="mono" autocomplete="off" spellcheck="false" :placeholder="t('secretPlaceholder')" /></div>
          <div class="field">
            <label>{{ t("digits") }}</label>
            <div class="seg"><button v-for="d in [6, 8] as const" :key="d" :class="{ on: draft.digits === d }" @click="draft.digits = d">{{ d }}</button></div>
          </div>
          <div class="field">
            <label>{{ t("period") }}</label>
            <div class="seg"><button v-for="p in [30, 60]" :key="p" :class="{ on: draft.period === p }" @click="draft.period = p">{{ p }}</button></div>
          </div>
          <div class="field">
            <label>{{ t("algorithm") }}</label>
            <select v-model="draft.algorithm"><option v-for="x in ALGORITHMS" :key="x" :value="x">{{ x }}</option></select>
          </div>
        </div>
        <div class="line"><button class="btn primary" @click="addManual">{{ t("addManual") }}</button></div>
      </template>
      <p v-if="addMessage" class="hint" :class="addMessage.ok ? 'ok' : 'danger'">{{ addMessage.text }}</p>
    </div>

    <p v-if="saveError" class="danger">{{ saveError }}</p>
    <p v-if="droppedCount" class="hint">{{ t("droppedNote", { n: droppedCount }) }}</p>

    <div class="list">
      <p v-if="state === 'loading'" class="muted">{{ t("loading") }}</p>
      <p v-else-if="state === 'ready' && !accounts.length" class="muted">{{ t("empty") }}</p>
      <p v-else-if="state === 'ready' && !rows.length" class="muted">{{ t("noMatch") }}</p>
      <div class="cards">
        <div v-for="r in rows" :key="r.a.id" class="card pane">
          <template v-if="editId === r.a.id">
            <div class="edit">
              <input v-model="editIssuer" type="text" :placeholder="t('issuer')" />
              <input v-model="editLabel" type="text" :placeholder="t('account')" @keydown.enter="saveEdit" />
              <div class="line">
                <button class="btn primary" @click="saveEdit">{{ t("save") }}</button>
                <button class="btn" @click="editId = ''">{{ t("cancel") }}</button>
              </div>
            </div>
          </template>
          <template v-else>
            <div class="head">
              <div class="who">
                <b class="ellip">{{ r.a.issuer || r.a.label || t("noName") }}</b>
                <span v-if="r.a.issuer" class="muted ellip">{{ r.a.label }}</span>
              </div>
              <button class="icon-btn" @click="startEdit(r.a)">{{ t("edit") }}</button>
              <button class="icon-btn" @click="confirmId = r.a.id">{{ t("delete") }}</button>
            </div>
            <div class="codeline">
              <button class="code mono" :title="t('copyHint')" @click="copy(r.a, r.code)">
                {{ groupCode(r.code) }}
              </button>
              <span class="hint copied" :class="{ ok: copiedId === r.a.id }">{{ copiedId === r.a.id ? t("copied") : "" }}</span>
              <svg class="ring" viewBox="0 0 36 36" :class="{ low: r.left <= 5 }">
                <circle cx="18" cy="18" r="15" class="track" />
                <circle cx="18" cy="18" r="15" class="arc" :stroke-dasharray="RING" :stroke-dashoffset="r.offset" transform="rotate(-90 18 18)" />
                <text x="18" y="22" text-anchor="middle">{{ r.left }}</text>
              </svg>
            </div>
            <div v-if="confirmId === r.a.id" class="confirm">
              <span class="danger">{{ t("confirmDelete", { name: r.name }) }}</span>
              <div class="line">
                <button class="btn" @click="remove(r.a.id)">{{ t("confirmYes") }}</button>
                <button class="btn" @click="confirmId = ''">{{ t("cancel") }}</button>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>
    <p class="hint">{{ t("storageNote") }}</p>
  </div>
</template>

<style scoped>
.q {
  width: 240px;
}
.box {
  padding: 10px 12px;
  gap: 8px;
  flex: none;
}
.box p {
  margin: 0;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.uri {
  width: 100%;
  height: 72px;
  resize: none;
  font-size: 12px;
}
.form {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0 12px;
}
.form .field.wide {
  grid-column: span 3;
}
.form .field {
  margin-bottom: 8px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 10px;
}
.card {
  padding: 10px 12px;
  gap: 4px;
}
.head {
  display: flex;
  align-items: center;
  gap: 2px;
}
.who {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.ellip {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.codeline {
  display: flex;
  align-items: center;
  gap: 8px;
}
.code {
  border: 0;
  background: none;
  padding: 2px 4px;
  margin-left: -4px;
  border-radius: 6px;
  font-size: 28px;
  letter-spacing: 1px;
  color: var(--accent);
  font-variant-numeric: tabular-nums;
}
.code:hover {
  background: var(--soft);
}
.copied {
  flex: 1;
}
.ring {
  width: 38px;
  height: 38px;
  flex: none;
}
.ring .track {
  fill: none;
  stroke: var(--soft);
  stroke-width: 3;
}
.ring .arc {
  fill: none;
  stroke: var(--accent);
  stroke-width: 3;
  stroke-linecap: round;
}
.ring text {
  fill: var(--muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.ring.low .arc {
  stroke: var(--danger);
}
.ring.low text {
  fill: var(--danger);
}
.confirm,
.edit {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.confirm {
  font-size: 12px;
  border-top: 1px solid var(--line);
  padding-top: 6px;
}
</style>
