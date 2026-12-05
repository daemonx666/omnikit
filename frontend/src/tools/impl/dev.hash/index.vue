<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { copyText } from "../../toolkit/clipboard";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import { ALGOS, encodeUtf8, formatDigest, hashBlob, hashBytes, matchExpected, type Algo, type DigestResult, type Encoding } from "./hash";

const ID = "dev.hash";
const { t, locale } = useToolI18n(messages);

const mode = usePersisted<"text" | "file">(ID, "mode", "text");
const encoding = usePersisted<Encoding>(ID, "encoding", "hex");
const useHmac = usePersisted(ID, "hmac", false);
const key = ref(""); // a secret: never persisted
const text = ref("");
const fileAlgos = usePersisted<Algo[]>(ID, "fileAlgos", ["md5", "sha1", "sha256"]);
const expected = ref("");

const file = shallowRef<File | null>(null);
const results = ref<DigestResult[]>([]);
const busy = ref(false);
const progress = ref({ done: 0, total: 0 });
const message = ref("");
const failed = ref(false);
const copiedAlgo = ref<Algo | "">("");

const hmacKey = computed(() => (useHmac.value ? encodeUtf8(key.value) : undefined));
const activeAlgos = computed<Algo[]>(() => {
  const base = mode.value === "file" ? ALGOS.filter((a) => fileAlgos.value.includes(a.id)) : ALGOS;
  return base.filter((a) => !useHmac.value || a.hmac).map((a) => a.id);
});

let seq = 0;
let ctl: AbortController | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;

function schedule() {
  clearTimeout(timer);
  ctl?.abort();
  const my = ++seq;
  message.value = "";
  failed.value = false;
  if (mode.value === "text") {
    busy.value = false;
    timer = setTimeout(async () => {
      try {
        const r = await hashBytes(encodeUtf8(text.value), activeAlgos.value, hmacKey.value);
        if (my === seq) results.value = r;
      } catch (e) {
        if (my === seq) fail(e);
      }
    }, 60);
    return;
  }
  const f = file.value;
  if (!f || activeAlgos.value.length === 0) {
    results.value = [];
    busy.value = false;
    return;
  }
  busy.value = true;
  results.value = [];
  timer = setTimeout(async () => {
    const started = performance.now();
    ctl = new AbortController();
    progress.value = { done: 0, total: f.size };
    try {
      const r = await hashBlob(f, activeAlgos.value, {
        hmacKey: hmacKey.value,
        signal: ctl.signal,
        onProgress: (done, total) => {
          if (my === seq) progress.value = { done, total };
        },
      });
      if (my !== seq) return;
      results.value = r;
      message.value = t("done", { sec: ((performance.now() - started) / 1000).toFixed(2) });
    } catch (e) {
      if (my !== seq) return;
      if (e instanceof DOMException && e.name === "AbortError") message.value = t("cancelled");
      else fail(e);
    } finally {
      if (my === seq) busy.value = false;
    }
  }, 300);
}
function fail(e: unknown) {
  failed.value = true;
  message.value = t("failed", { message: e instanceof Error ? e.message : String(e) });
  busy.value = false;
}
watch([mode, text, file, fileAlgos, useHmac, key], schedule, { immediate: true, deep: true });
onBeforeUnmount(() => {
  clearTimeout(timer);
  ctl?.abort();
  seq++;
});

function cancel() {
  ctl?.abort();
}
function pickFile() {
  const el = document.createElement("input");
  el.type = "file";
  el.onchange = () => {
    const f = el.files?.[0];
    if (f) file.value = f;
  };
  el.click();
}
function toggleAlgo(a: Algo) {
  const set = new Set(fileAlgos.value);
  set.has(a) ? set.delete(a) : set.add(a);
  fileAlgos.value = ALGOS.map((x) => x.id).filter((x) => set.has(x));
}

const rows = computed(() =>
  results.value.map((r) => ({
    algo: r.algo,
    label: ALGOS.find((a) => a.id === r.algo)!.label,
    value: formatDigest(r.bytes, encoding.value),
  })),
);
async function copyRow(algo: Algo, value: string) {
  await copyText(value);
  copiedAlgo.value = algo;
  setTimeout(() => (copiedAlgo.value = ""), 1200);
}

const matched = computed(() => (expected.value.trim() ? matchExpected(expected.value, results.value) : null));
const compareState = computed<"" | "match" | "mismatch">(() => {
  if (!expected.value.trim() || results.value.length === 0) return "";
  return matched.value ? "match" : "mismatch";
});
const matchedLabel = computed(() => ALGOS.find((a) => a.id === matched.value)?.label ?? "");

const fmtSize = (n: number) => {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) (v /= 1024), i++;
  return `${i === 0 ? v : v.toFixed(2)} ${units[i]}`;
};
const pct = computed(() => (progress.value.total ? Math.floor((progress.value.done / progress.value.total) * 100) : 100));
const textBytes = computed(() => encodeUtf8(text.value).length.toLocaleString(locale.value));
const ENCODINGS: { v: Encoding; key: "hexLower" | "hexUpper" | "base64" }[] = [
  { v: "hex", key: "hexLower" },
  { v: "HEX", key: "hexUpper" },
  { v: "base64", key: "base64" },
];
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <div class="seg">
        <button :class="{ on: mode === 'text' }" @click="mode = 'text'">{{ t("text") }}</button>
        <button :class="{ on: mode === 'file' }" @click="mode = 'file'">{{ t("file") }}</button>
      </div>
      <div class="seg">
        <button v-for="e in ENCODINGS" :key="e.v" :class="{ on: encoding === e.v }" @click="encoding = e.v">{{ t(e.key) }}</button>
      </div>
      <label class="check"><input v-model="useHmac" type="checkbox" /> {{ t("hmac") }}</label>
      <input
        v-if="useHmac"
        v-model="key"
        type="text"
        class="mono keyin"
        spellcheck="false"
        autocomplete="off"
        :placeholder="t('hmacKeyPlaceholder')"
        :aria-label="t('hmacKey')"
      />
      <span v-if="useHmac" class="hint">{{ t("hmacNote") }}</span>
      <span class="spacer" />
      <span v-if="message" class="status" :class="failed ? 'danger' : 'ok'">{{ message }}</span>
      <span v-else-if="mode === 'text' && text" class="status muted">{{ t("textStatus", { n: textBytes }) }}</span>
    </div>

    <div class="cols">
      <div class="pane">
        <template v-if="mode === 'text'">
          <div class="pane-head">
            {{ t("input") }}<span class="spacer" />
            <button class="icon-btn" @click="text = 'OmniKit 你好 😀'">{{ t("sample") }}</button>
            <button class="icon-btn" :disabled="!text" @click="text = ''">{{ t("clear") }}</button>
          </div>
          <textarea v-model="text" class="mono grow" spellcheck="false" autocomplete="off" :placeholder="t('textPlaceholder')" autofocus />
        </template>
        <template v-else>
          <div class="pane-head">
            {{ t("file") }}<span class="spacer" />
            <button class="icon-btn" :disabled="busy" @click="pickFile">{{ file ? t("changeFile") : t("pickFile") }}</button>
          </div>
          <div class="filebody">
            <div v-if="file" class="fileinfo">
              <b class="fname" :title="file.name">{{ file.name }}</b>
              <span class="muted">{{ fmtSize(file.size) }}</span>
            </div>
            <p v-else class="muted">{{ t("noFile") }}</p>
            <button v-if="!file" class="btn primary" @click="pickFile">{{ t("pickFile") }}</button>
            <div v-if="busy" class="prog">
              <progress :value="progress.done" :max="progress.total || 1" />
              <div class="row">
                <span class="muted">{{ t("hashing") }} {{ t("progress", { done: fmtSize(progress.done), total: fmtSize(progress.total), pct }) }}</span>
                <span class="spacer" />
                <button class="btn" @click="cancel">{{ t("cancel") }}</button>
              </div>
            </div>
            <div class="field algos">
              <div class="label">{{ t("algorithms") }}</div>
              <div class="chips">
                <label v-for="a in ALGOS.filter((x) => !useHmac || x.hmac)" :key="a.id" class="check chip">
                  <input type="checkbox" :checked="fileAlgos.includes(a.id)" @change="toggleAlgo(a.id)" /> {{ a.label }}
                </label>
              </div>
            </div>
          </div>
        </template>
      </div>

      <div class="pane">
        <div class="pane-head">{{ t("results") }}</div>
        <div class="list">
          <table v-if="rows.length" class="data">
            <thead>
              <tr>
                <th>{{ t("algorithm") }}</th>
                <th>{{ t("value") }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in rows" :key="r.algo" :class="{ hit: matched === r.algo }">
                <td class="alg">{{ r.label }}</td>
                <td class="mono val selectable">{{ r.value }}</td>
                <td class="num"><button class="btn" @click="copyRow(r.algo, r.value)">{{ copiedAlgo === r.algo ? t("copied") : t("copy") }}</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div class="compare pane">
      <span class="muted nowrap">{{ t("compare") }}</span>
      <input v-model="expected" type="text" class="mono grow-in" spellcheck="false" autocomplete="off" :placeholder="t('comparePlaceholder')" />
      <span v-if="compareState === 'match'" class="ok nowrap">{{ t("match", { algo: matchedLabel }) }}</span>
      <span v-else-if="compareState === 'mismatch'" class="danger nowrap">{{ t("mismatch") }}</span>
    </div>
    <p class="hint">{{ t("note") }}</p>
  </div>
</template>

<style scoped>
.keyin {
  width: 220px;
}
.status {
  max-width: 50%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.cols {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
  gap: 12px;
}
.grow {
  flex: 1;
  min-height: 0;
  resize: none;
  border: 0;
  outline: none;
  background: transparent;
  padding: 10px 12px;
  font: 12.5px/1.55 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
.filebody {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.fileinfo {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.fname {
  overflow-wrap: anywhere;
}
.prog progress {
  width: 100%;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.algos {
  margin-bottom: 0;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.alg {
  white-space: nowrap;
  font-weight: 500;
}
.val {
  overflow-wrap: anywhere;
  word-break: break-all;
}
tr.hit td {
  background: color-mix(in srgb, var(--ok) 14%, transparent);
}
.compare {
  flex-direction: row;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  flex: none;
}
.grow-in {
  flex: 1;
  min-width: 0;
}
.nowrap {
  white-space: nowrap;
}
</style>
