<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { errKey, hasMedia, listDevices, type DeviceOption } from "./devices";
import { formatDb, mediaErrorKind, meterPos, peakOf, pickMime, rmsOf, toDb } from "./logic";
import messages from "./messages";

const { t } = useToolI18n(messages);
const ID = "utilities.device-test";
const prefs = usePersisted(ID, "mic", { deviceId: "", echo: true, noise: true, agc: true });

const devices = ref<DeviceOption[]>([]);
const running = ref(false);
const error = ref("");
const rmsDb = ref(-90);
const peakDb = ref(-90);
const holdDb = ref(-90);
const applied = ref("");
const recLeft = ref(0);
const clipUrl = ref("");

let stream: MediaStream | null = null;
let ctx: AudioContext | null = null;
let raf = 0;
let seq = 0;
let rec: MediaRecorder | null = null;
let recTimer = 0;
let chunks: Blob[] = [];

const recording = computed(() => recLeft.value > 0);
const level = computed(() => `${Math.round(meterPos(rmsDb.value) * 100)}%`);
const peakPos = computed(() => `${Math.round(meterPos(holdDb.value) * 100)}%`);

async function refresh() {
  devices.value = await listDevices("audioinput", (n) => t("micN", { n }));
  if (prefs.value.deviceId && !devices.value.some((d) => d.id === prefs.value.deviceId)) prefs.value.deviceId = "";
}

function fail(e: unknown) {
  const key = errKey(mediaErrorKind(e), "Mic");
  error.value = key === "errOther" ? t("errOther", { msg: String((e as Error)?.message ?? e) }) : t(key);
}

function dropClip() {
  if (clipUrl.value) URL.revokeObjectURL(clipUrl.value);
  clipUrl.value = "";
}

function stopRecording(discard: boolean) {
  clearInterval(recTimer);
  recLeft.value = 0;
  if (rec && rec.state !== "inactive") {
    if (discard) rec.onstop = null;
    rec.stop();
  }
  if (discard) rec = null;
}

function release() {
  seq++;
  cancelAnimationFrame(raf);
  stopRecording(true);
  stream?.getTracks().forEach((tr) => tr.stop());
  stream = null;
  void ctx?.close();
  ctx = null;
  running.value = false;
  rmsDb.value = peakDb.value = holdDb.value = -90;
}

function yn(v: boolean | undefined) {
  return v === undefined ? t("unknown") : v ? t("on") : t("off");
}

async function start() {
  release();
  error.value = "";
  if (!hasMedia) {
    error.value = t("errUnsupported");
    return;
  }
  const my = ++seq;
  const audio: MediaTrackConstraints = { echoCancellation: prefs.value.echo, noiseSuppression: prefs.value.noise, autoGainControl: prefs.value.agc };
  if (prefs.value.deviceId) audio.deviceId = { exact: prefs.value.deviceId };
  let s: MediaStream;
  try {
    s = await navigator.mediaDevices.getUserMedia({ audio, video: false });
  } catch (e) {
    if (my !== seq) return;
    if (mediaErrorKind(e) === "constraint" && prefs.value.deviceId) prefs.value.deviceId = ""; // saved device vanished
    fail(e);
    return;
  }
  if (my !== seq) {
    s.getTracks().forEach((tr) => tr.stop());
    return;
  }
  stream = s;
  const st = s.getAudioTracks()[0]?.getSettings();
  applied.value = t("applied", { ec: yn(st?.echoCancellation), ns: yn(st?.noiseSuppression), agc: yn(st?.autoGainControl) });
  const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
  if (AC) {
    ctx = new AC();
    const an = ctx.createAnalyser();
    an.fftSize = 2048;
    ctx.createMediaStreamSource(s).connect(an);
    const buf = new Float32Array(an.fftSize);
    let hold = 0;
    const tick = () => {
      an.getFloatTimeDomainData(buf);
      const r = toDb(rmsOf(buf));
      const p = toDb(peakOf(buf));
      rmsDb.value = Math.max(r, rmsDb.value - 1.5); // fast attack, slow release
      peakDb.value = p;
      hold = p >= holdDb.value ? 45 : hold - 1;
      holdDb.value = hold > 0 ? Math.max(holdDb.value, p) : Math.max(p, holdDb.value - 1);
      raf = requestAnimationFrame(tick);
    };
    tick();
  }
  running.value = true;
  void refresh();
}

function record() {
  if (!stream || recording.value || typeof MediaRecorder === "undefined") return;
  dropClip();
  const mime = pickMime((m) => MediaRecorder.isTypeSupported(m));
  const r = new MediaRecorder(stream, mime ? { mimeType: mime } : undefined);
  rec = r;
  chunks = [];
  r.ondataavailable = (e) => e.data.size && chunks.push(e.data);
  r.onstop = () => {
    const blob = new Blob(chunks, { type: r.mimeType || chunks[0]?.type || "" });
    chunks = [];
    if (blob.size) clipUrl.value = URL.createObjectURL(blob);
  };
  r.start(250);
  const end = performance.now() + 5000;
  recLeft.value = 5;
  recTimer = window.setInterval(() => {
    const left = Math.ceil((end - performance.now()) / 1000);
    if (left <= 0) {
      stopRecording(false);
    } else {
      recLeft.value = left;
    }
  }, 200);
}

// Changing a processing option or the device while listening restarts the stream.
watch(
  () => [prefs.value.deviceId, prefs.value.echo, prefs.value.noise, prefs.value.agc],
  () => {
    if (running.value) void start();
  },
);

onMounted(async () => {
  if (!hasMedia) return;
  await refresh();
  navigator.mediaDevices.addEventListener?.("devicechange", refresh);
});
onUnmounted(() => {
  navigator.mediaDevices?.removeEventListener?.("devicechange", refresh);
  release();
  dropClip();
});
</script>

<template>
  <div class="mic">
    <div class="ctl">
      <div class="field grow">
        <label for="mic-dev">{{ t("mic") }}</label>
        <select id="mic-dev" v-model="prefs.deviceId">
          <option value="">{{ t("defaultDevice") }}</option>
          <option v-for="d in devices" :key="d.id" :value="d.id">{{ d.label }}</option>
        </select>
      </div>
      <button class="btn" @click="refresh">{{ t("refresh") }}</button>
      <button v-if="!running" class="btn primary" :disabled="!hasMedia" @click="start">{{ t("listen") }}</button>
      <button v-else class="btn primary" @click="release">{{ t("stop") }}</button>
    </div>
    <div class="opts">
      <label class="check"><input v-model="prefs.echo" type="checkbox" /> {{ t("echoCancellation") }}</label>
      <label class="check"><input v-model="prefs.noise" type="checkbox" /> {{ t("noiseSuppression") }}</label>
      <label class="check"><input v-model="prefs.agc" type="checkbox" /> {{ t("autoGain") }}</label>
    </div>

    <div class="pane meterbox">
      <div class="meter" role="meter" :aria-label="t('level')" aria-valuemin="-90" aria-valuemax="0" :aria-valuenow="Math.round(rmsDb)">
        <i class="bar" :style="{ width: level }" />
        <i class="peak" :style="{ left: peakPos }" />
      </div>
      <div class="scale mono muted"><span>-60</span><span>-45</span><span>-30</span><span>-15</span><span>0 dBFS</span></div>
      <div class="stats">
        <div class="stat"><small>{{ t("rms") }}</small><b class="mono">{{ formatDb(rmsDb) }}</b></div>
        <div class="stat"><small>{{ t("peak") }}</small><b class="mono">{{ formatDb(peakDb) }}</b></div>
      </div>
      <p v-if="running" class="hint">{{ applied }}</p>
      <p v-else class="muted">{{ t("micIdle") }}</p>
    </div>

    <div class="pane rec">
      <button class="btn" :disabled="!running || recording" @click="record">{{ recording ? t("recording", { n: recLeft }) : t("record5") }}</button>
      <span v-if="!running" class="muted">{{ t("needListen") }}</span>
      <audio v-if="clipUrl" :src="clipUrl" controls :aria-label="t('playback')" />
    </div>
    <p v-if="error" class="hint danger">{{ error }}</p>
  </div>
</template>

<style scoped>
.mic {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  flex: 1;
  overflow: auto;
}
.ctl {
  display: flex;
  align-items: flex-end;
  gap: 12px;
}
.grow {
  flex: 1;
  min-width: 0;
  margin: 0;
}
.opts {
  display: flex;
  gap: 18px;
  flex-wrap: wrap;
}
.meterbox {
  padding: 14px;
  gap: 8px;
  flex: none;
}
.meter {
  position: relative;
  height: 22px;
  background: var(--soft);
  border-radius: 6px;
  overflow: hidden;
}
.meter .bar {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--ok);
  transition: width 0.05s linear;
}
.meter .peak {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 2px;
  background: var(--text);
  opacity: 0.7;
}
.scale {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
}
.rec {
  flex-direction: row;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  flex: none;
}
audio {
  flex: 1;
  min-width: 0;
  height: 34px;
}
</style>
