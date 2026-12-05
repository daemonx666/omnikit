<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { pickSavePath, reveal, formatBytes, baseName } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { ffmpegInfo } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import * as MediaTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/mediatools/service";
import { blobToBase64, extForMime, formatClock, levelFromRms, micErrorKind, pickMime, rmsOf, takeName } from "./recorder";
import messages from "./messages";

const ID = "audio.recorder";
const { t, locale } = useToolI18n(messages);

interface Take {
  id: number;
  name: string;
  blob: Blob;
  url: string;
  ms: number;
  mime: string;
  saving: boolean;
  savedPath: string;
  error: string;
}

const prefs = usePersisted(ID, "opts", { deviceId: "", raw: false, format: "m4a" });
const devices = ref<{ id: string; label: string }[]>([]);
const state = ref<"idle" | "recording" | "paused">("idle");
const elapsed = ref(0);
const level = ref(0);
const peak = ref(0);
const error = ref("");
const takes = ref<Take[]>([]);
const formats = ref<string[]>([]); // formats Go can write; empty = raw only
const ffOk = ref(false);
const supported = typeof MediaRecorder !== "undefined" && !!navigator.mediaDevices?.getUserMedia;

let seq = 0;
let stream: MediaStream | null = null;
let rec: MediaRecorder | null = null;
let ctx: AudioContext | null = null;
let analyser: AnalyserNode | null = null;
let raf = 0;
let timer = 0;
let chunks: Blob[] = [];
let segStart = 0;
let before = 0;

const rawExt = computed(() => extForMime(takes.value[0]?.mime ?? pickMime((m) => typeof MediaRecorder !== "undefined" && MediaRecorder.isTypeSupported(m))));
const saveFormats = computed(() => (ffOk.value && formats.value.length ? formats.value : ["raw"]));
const curFormat = computed(() => (saveFormats.value.includes(prefs.value.format) ? prefs.value.format : saveFormats.value[0]));
const FORMAT_LABEL: Record<string, string> = { m4a: "M4A (AAC)", mp3: "MP3", wav: "WAV", opus: "OPUS", flac: "FLAC" };

async function refreshDevices() {
  try {
    const all = await navigator.mediaDevices.enumerateDevices();
    devices.value = all
      .filter((d) => d.kind === "audioinput" && d.deviceId !== "default" && d.deviceId !== "communications")
      .map((d, i) => ({ id: d.deviceId, label: d.label || t("deviceN", { n: i + 1 }) }));
    if (prefs.value.deviceId && !devices.value.some((d) => d.id === prefs.value.deviceId)) prefs.value.deviceId = "";
  } catch {
    devices.value = [];
  }
}

function showError(e: unknown) {
  const kind = micErrorKind(e);
  const map = { denied: "errDenied", notFound: "errNotFound", busy: "errBusy", insecure: "errInsecure", unsupported: "errUnsupported" } as const;
  error.value = kind === "other" ? t("errOther", { msg: String((e as Error)?.message ?? e) }) : t(map[kind]);
}

async function openStream(): Promise<MediaStream> {
  const raw = prefs.value.raw;
  const base = { echoCancellation: !raw, noiseSuppression: !raw, autoGainControl: !raw };
  try {
    return await navigator.mediaDevices.getUserMedia({ audio: prefs.value.deviceId ? { ...base, deviceId: { exact: prefs.value.deviceId } } : base });
  } catch (e) {
    // The saved device vanished: fall back to the default one.
    if (prefs.value.deviceId && (e as Error)?.name === "OverconstrainedError") {
      prefs.value.deviceId = "";
      return navigator.mediaDevices.getUserMedia({ audio: base });
    }
    throw e;
  }
}

function startMeter(s: MediaStream) {
  const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
  if (!AC) return;
  ctx = new AC();
  const src = ctx.createMediaStreamSource(s);
  analyser = ctx.createAnalyser();
  analyser.fftSize = 1024;
  src.connect(analyser);
  const buf = new Float32Array(analyser.fftSize);
  let held = 0;
  const tick = () => {
    analyser!.getFloatTimeDomainData(buf);
    const v = levelFromRms(rmsOf(buf));
    level.value = Math.max(v, level.value * 0.85); // fast attack, slow release
    held = v >= peak.value ? 30 : held - 1;
    peak.value = held > 0 ? Math.max(peak.value, v) : v;
    raf = requestAnimationFrame(tick);
  };
  tick();
}

function stopMeter() {
  cancelAnimationFrame(raf);
  level.value = 0;
  peak.value = 0;
  void ctx?.close();
  ctx = analyser = null;
}

async function begin() {
  error.value = "";
  if (!supported) {
    error.value = t("errUnsupported");
    return;
  }
  try {
    stream = await openStream();
  } catch (e) {
    showError(e);
    return;
  }
  void refreshDevices(); // labels are available now
  startMeter(stream);
  const mime = pickMime((m) => MediaRecorder.isTypeSupported(m));
  rec = new MediaRecorder(stream, mime ? { mimeType: mime } : undefined);
  chunks = [];
  rec.ondataavailable = (e) => e.data.size && chunks.push(e.data);
  rec.onstop = finish;
  rec.onerror = () => {
    error.value = t("errBusy");
    cleanup();
  };
  rec.start(500);
  before = 0;
  segStart = performance.now();
  elapsed.value = 0;
  state.value = "recording";
  timer = window.setInterval(() => (elapsed.value = before + (state.value === "recording" ? performance.now() - segStart : 0)), 100);
}

function togglePause() {
  if (!rec) return;
  if (state.value === "recording") {
    rec.pause();
    before += performance.now() - segStart;
    state.value = "paused";
  } else if (state.value === "paused") {
    rec.resume();
    segStart = performance.now();
    state.value = "recording";
  }
}

function stop() {
  if (!rec || state.value === "idle") return;
  if (state.value === "recording") before += performance.now() - segStart;
  elapsed.value = before;
  if (rec.state !== "inactive") rec.stop();
  else finish();
}

function finish() {
  const mime = rec?.mimeType || chunks[0]?.type || "";
  const ms = before;
  const blob = new Blob(chunks, { type: mime });
  cleanup();
  if (!blob.size) return;
  takes.value.unshift({ id: ++seq, name: takeName(t("takePrefix"), new Date()), blob, url: URL.createObjectURL(blob), ms, mime, saving: false, savedPath: "", error: "" });
}

function cleanup() {
  clearInterval(timer);
  stopMeter();
  stream?.getTracks().forEach((tr) => tr.stop());
  stream = null;
  rec = null;
  chunks = [];
  state.value = "idle";
}

async function save(take: Take) {
  take.error = "";
  try {
    if (!isInApp() || !ffOk.value || curFormat.value === "raw") {
      const p = await saveFile(`${take.name}.${extForMime(take.mime)}`, take.blob);
      if (p) take.savedPath = p;
      return;
    }
    const path = await pickSavePath(`${take.name}.${curFormat.value}`);
    if (!path) return;
    take.saving = true;
    const data = await blobToBase64(take.blob);
    take.savedPath = await MediaTools.RecorderSave({ data, mime: take.mime, format: curFormat.value, path });
  } catch (e) {
    take.error = t("saveFailed", { msg: String((e as Error)?.message ?? e) });
  } finally {
    take.saving = false;
  }
}

function remove(take: Take) {
  URL.revokeObjectURL(take.url);
  takes.value = takes.value.filter((x) => x.id !== take.id);
}

onMounted(async () => {
  if (isInApp()) {
    const info = await ffmpegInfo();
    ffOk.value = !!info;
    if (info) {
      try {
        formats.value = (await MediaTools.RecorderFormats()) ?? [];
      } catch {
        formats.value = [];
      }
    }
  }
  if (!supported) return;
  await refreshDevices(); // device names are blank until permission was granted once
  navigator.mediaDevices.addEventListener?.("devicechange", refreshDevices);
});

onUnmounted(() => {
  navigator.mediaDevices?.removeEventListener?.("devicechange", refreshDevices);
  if (rec && rec.state !== "inactive") {
    rec.onstop = null;
    rec.stop();
  }
  cleanup();
  takes.value.forEach((x) => URL.revokeObjectURL(x.url));
});

const busy = computed(() => state.value !== "idle");
const levelPct = computed(() => `${Math.round(level.value * 100)}%`);
const peakPct = computed(() => `${Math.round(peak.value * 100)}%`);
</script>

<template>
  <div class="tool-page rec">
    <NeedProgram v-if="isInApp()" name="ffmpeg" />
    <div class="pane ctl">
      <div class="row">
        <div class="field dev">
          <label for="rec-dev">{{ t("device") }}</label>
          <div class="devrow">
            <select id="rec-dev" v-model="prefs.deviceId" :disabled="busy">
              <option value="">{{ t("defaultDevice") }}</option>
              <option v-for="d in devices" :key="d.id" :value="d.id">{{ d.label }}</option>
            </select>
            <button class="btn" :disabled="busy" @click="refreshDevices">{{ t("refresh") }}</button>
          </div>
        </div>
        <label class="check raw"><input v-model="prefs.raw" type="checkbox" :disabled="busy" /> {{ t("raw") }}</label>
      </div>
      <div class="row main">
        <div class="clock mono" :class="{ live: state === 'recording' }" aria-live="off">{{ formatClock(elapsed) }}</div>
        <div class="meter" role="meter" :aria-label="t('level')" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round(level * 100)">
          <i class="bar" :style="{ width: levelPct }" />
          <i class="peak" :style="{ left: peakPct }" />
        </div>
        <div class="btns">
          <button v-if="state === 'idle'" class="btn primary" :disabled="!supported" @click="begin">● {{ t("record") }}</button>
          <template v-else>
            <button class="btn" @click="togglePause">{{ state === "paused" ? t("resume") : t("pause") }}</button>
            <button class="btn primary" @click="stop">■ {{ t("stop") }}</button>
          </template>
        </div>
      </div>
      <p v-if="error" class="hint danger err">{{ error }}</p>
      <p v-else-if="isInApp() && !ffOk" class="hint">{{ t("needFFmpeg", { ext: rawExt }) }}</p>
      <p v-else class="hint">{{ t("hint") }}</p>
    </div>

    <div class="pane takes">
      <div class="pane-head">
        <span>{{ t("takes") }}</span>
        <span class="spacer" />
        <label class="saveas">
          {{ t("saveAs") }}
          <select :value="curFormat" :disabled="saveFormats.length < 2" :aria-label="t('saveAs')" @change="prefs.format = ($event.target as HTMLSelectElement).value">
            <option v-for="f in saveFormats" :key="f" :value="f">{{ f === "raw" ? t("original", { ext: rawExt }) : FORMAT_LABEL[f] }}</option>
          </select>
        </label>
      </div>
      <div class="list">
        <p v-if="!takes.length" class="muted empty">{{ t("noTakes") }}</p>
        <div v-for="x in takes" :key="x.id" class="take">
          <div class="top">
            <b class="name" :title="x.name">{{ x.name }}</b>
            <span class="muted mono">{{ formatClock(x.ms) }} · {{ formatBytes(x.blob.size, locale) }}</span>
            <span class="spacer" />
            <span v-if="x.saving" class="muted">{{ t("saving") }}</span>
            <span v-else-if="x.savedPath" class="ok saved" :title="x.savedPath">✓ {{ t("saved") }}: {{ baseName(x.savedPath) }}</span>
            <button v-if="x.savedPath && isInApp()" class="icon-btn" @click="reveal(x.savedPath)">{{ t("reveal") }}</button>
            <button class="btn" :disabled="x.saving" @click="save(x)">{{ curFormat === "raw" ? t("saveRaw") : t("save") }}</button>
            <button class="icon-btn" :title="t('remove')" :aria-label="t('remove')" @click="remove(x)">×</button>
          </div>
          <audio :src="x.url" controls preload="metadata" />
          <p v-if="x.error" class="hint danger">{{ x.error }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ctl {
  padding: 12px 14px;
  gap: 10px;
  flex: none;
}
.row {
  display: flex;
  align-items: flex-end;
  gap: 16px;
  flex-wrap: wrap;
}
.row.main {
  align-items: center;
  flex-wrap: nowrap;
}
.dev {
  flex: 1 1 300px;
  margin: 0;
  min-width: 0;
}
.devrow {
  display: flex;
  gap: 8px;
}
.devrow select {
  flex: 1;
  min-width: 0;
}
.raw {
  padding-bottom: 4px;
}
.clock {
  font-size: 34px;
  font-weight: 600;
  min-width: 150px;
  font-variant-numeric: tabular-nums;
}
.clock.live {
  color: var(--danger);
}
.meter {
  position: relative;
  flex: 1;
  min-width: 80px;
  height: 14px;
  background: var(--soft);
  border-radius: 7px;
  overflow: hidden;
}
.meter .bar {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--ok);
  transition: width 0.06s linear;
}
.meter .peak {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 2px;
  background: var(--text);
  opacity: 0.6;
}
.btns {
  display: flex;
  gap: 8px;
  flex: none;
}
.err {
  font-size: 12px;
  line-height: 1.5;
}
.takes {
  flex: 1;
  min-height: 0;
}
.saveas {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 12px;
}
.list {
  flex: 1;
  overflow: auto;
  min-height: 0;
  padding: 0 12px;
}
.empty {
  padding: 24px 0;
  text-align: center;
}
.take {
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.take .top {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.take .name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 340px;
}
.saved {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 260px;
}
audio {
  width: 100%;
  height: 34px;
}
</style>
