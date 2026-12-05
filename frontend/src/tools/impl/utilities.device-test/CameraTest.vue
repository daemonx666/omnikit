<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import { errKey, hasMedia, listDevices, type DeviceOption } from "./devices";
import { formatSize, measuredFps, mediaErrorKind, PRESETS, presetSupported, snapshotName, videoConstraints } from "./logic";
import messages from "./messages";

const { t } = useToolI18n(messages);
const ID = "utilities.device-test";
const prefs = usePersisted(ID, "camera", { deviceId: "", preset: "auto", mirror: true });

const video = ref<HTMLVideoElement | null>(null);
const devices = ref<DeviceOption[]>([]);
const running = ref(false);
const error = ref("");
const note = ref("");
const saved = ref("");
const size = ref("—");
const fpsSet = ref<number | null>(null);
const fpsReal = ref<number | null>(null);
const label = ref("");
const caps = ref<MediaTrackCapabilities | null>(null);

let stream: MediaStream | null = null;
let vfc = 0;
let frames = 0;
let winStart = 0;
let seq = 0; // guards against a start() finishing after stop()

const PRESET_KEY = { auto: "presetAuto", "720p": "preset720p", "1080p": "preset1080p", "4k": "preset4k" } as const;
const presets = computed(() => PRESETS.map((p) => ({ ...p, ok: presetSupported(p, caps.value as never) })));

async function refresh() {
  devices.value = await listDevices("videoinput", (n) => t("cameraN", { n }));
  if (prefs.value.deviceId && !devices.value.some((d) => d.id === prefs.value.deviceId)) prefs.value.deviceId = "";
}

function fail(e: unknown) {
  const k = mediaErrorKind(e);
  const key = errKey(k, "Cam");
  error.value = key === "errOther" ? t("errOther", { msg: String((e as Error)?.message ?? e) }) : t(key);
}

function release() {
  seq++;
  stream?.getTracks().forEach((tr) => tr.stop());
  stream = null;
  if (video.value) video.value.srcObject = null;
  vfc = 0;
  running.value = false;
  fpsReal.value = null;
}

function readSettings() {
  const tr = stream?.getVideoTracks()[0];
  if (!tr) return;
  const s = tr.getSettings();
  size.value = formatSize(s.width, s.height);
  fpsSet.value = s.frameRate ? Math.round(s.frameRate * 10) / 10 : null;
  label.value = tr.label;
  try {
    caps.value = tr.getCapabilities?.() ?? null;
  } catch {
    caps.value = null;
  }
  const p = PRESETS.find((x) => x.id === prefs.value.preset);
  note.value = p && p.id !== "auto" && s.width && s.height && (s.width < p.w || s.height < p.h) ? t("presetMismatch", { want: formatSize(p.w, p.h), got: formatSize(s.width, s.height) }) : "";
}

function countFrames() {
  const v = video.value as (HTMLVideoElement & { requestVideoFrameCallback?: (cb: () => void) => number }) | null;
  if (!v?.requestVideoFrameCallback) return;
  frames = 0;
  winStart = performance.now();
  const tick = () => {
    frames++;
    const now = performance.now();
    if (now - winStart >= 1000) {
      fpsReal.value = measuredFps(frames, now - winStart);
      frames = 0;
      winStart = now;
    }
    vfc = v.requestVideoFrameCallback!(tick);
  };
  vfc = v.requestVideoFrameCallback(tick);
}

async function start() {
  release();
  error.value = "";
  saved.value = "";
  if (!hasMedia) {
    error.value = t("errUnsupported");
    return;
  }
  const my = ++seq;
  const preset = PRESETS.find((p) => p.id === prefs.value.preset) ?? PRESETS[0];
  let s: MediaStream;
  try {
    s = await navigator.mediaDevices.getUserMedia({ video: videoConstraints(prefs.value.deviceId, preset), audio: false });
  } catch (e) {
    if (my !== seq) return;
    if (mediaErrorKind(e) === "constraint" && (prefs.value.deviceId || prefs.value.preset !== "auto")) {
      // The saved device vanished or cannot do the preset: fall back to defaults and say so.
      prefs.value.deviceId = "";
      prefs.value.preset = "auto";
      fail(e);
      void refresh();
      return;
    }
    fail(e);
    return;
  }
  if (my !== seq) {
    s.getTracks().forEach((tr) => tr.stop());
    return;
  }
  stream = s;
  s.getVideoTracks()[0]?.addEventListener("ended", () => {
    if (stream === s) {
      release();
      error.value = t("errBusyCam");
    }
  });
  const v = video.value;
  if (v) {
    v.srcObject = s;
    try {
      await v.play();
    } catch {
      /* autoplay is allowed for muted streams; ignore interruptions */
    }
  }
  running.value = true;
  readSettings();
  countFrames();
  void refresh(); // labels exist now
}

async function snap() {
  const v = video.value;
  if (!v || !v.videoWidth) return;
  saved.value = "";
  const c = document.createElement("canvas");
  c.width = v.videoWidth;
  c.height = v.videoHeight;
  const g = c.getContext("2d");
  if (!g) return;
  if (prefs.value.mirror) {
    g.translate(c.width, 0);
    g.scale(-1, 1);
  }
  g.drawImage(v, 0, 0);
  const blob = await new Promise<Blob | null>((r) => c.toBlob(r, "image/png"));
  if (!blob) return;
  try {
    const p = await saveFile(snapshotName(new Date()), blob);
    if (p) saved.value = t("snapshotSaved", { path: p });
  } catch (e) {
    error.value = t("snapshotFailed", { msg: String((e as Error)?.message ?? e) });
  }
}

watch(
  () => [prefs.value.deviceId, prefs.value.preset],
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
});
</script>

<template>
  <div class="cam">
    <div class="ctl">
      <div class="field grow">
        <label for="cam-dev">{{ t("camera") }}</label>
        <select id="cam-dev" v-model="prefs.deviceId">
          <option value="">{{ t("defaultDevice") }}</option>
          <option v-for="d in devices" :key="d.id" :value="d.id">{{ d.label }}</option>
        </select>
      </div>
      <div class="field">
        <label for="cam-res">{{ t("resolution") }}</label>
        <select id="cam-res" v-model="prefs.preset">
          <option v-for="p in presets" :key="p.id" :value="p.id" :disabled="!p.ok">
            {{ t(PRESET_KEY[p.id]) }}{{ p.ok ? "" : " " + t("presetUnsupported") }}
          </option>
        </select>
      </div>
      <label class="check"><input v-model="prefs.mirror" type="checkbox" /> {{ t("mirror") }}</label>
      <button class="btn" @click="refresh">{{ t("refresh") }}</button>
      <button v-if="!running" class="btn primary" :disabled="!hasMedia" @click="start">{{ t("start") }}</button>
      <template v-else>
        <button class="btn" @click="snap">{{ t("snapshot") }}</button>
        <button class="btn primary" @click="release">{{ t("stop") }}</button>
      </template>
    </div>

    <div class="stage">
      <video v-show="running" ref="video" class="vid" :class="{ mirror: prefs.mirror }" muted playsinline autoplay />
      <p v-if="!running" class="muted idle">{{ t("camIdle") }}</p>
    </div>

    <div v-if="running" class="stats">
      <div class="stat"><small>{{ t("actual") }}</small><b>{{ size }}</b></div>
      <div class="stat">
        <small>{{ t("fps") }}</small>
        <b>{{ fpsReal ?? fpsSet ?? "—" }}</b>
        <small v-if="fpsSet !== null && fpsReal !== null">{{ t("fpsSetting", { n: fpsSet }) }}</small>
        <small v-else-if="fpsReal !== null">{{ t("fpsMeasured", { n: fpsReal }) }}</small>
      </div>
      <div class="stat dev"><small>{{ t("deviceLabel") }}</small><b class="devname" :title="label">{{ label || "—" }}</b></div>
    </div>
    <p v-if="note" class="hint">{{ note }}</p>
    <p v-if="saved" class="hint ok">{{ saved }}</p>
    <p v-if="error" class="hint danger">{{ error }}</p>
  </div>
</template>

<style scoped>
.cam {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  flex: 1;
}
.ctl {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  flex-wrap: wrap;
}
.grow {
  flex: 1 1 220px;
  min-width: 0;
  margin: 0;
}
.field {
  margin: 0;
}
.stage {
  flex: 1;
  min-height: 160px;
  background: var(--soft);
  border: 1px solid var(--line);
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.vid {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  background: #000;
}
.vid.mirror {
  transform: scaleX(-1);
}
.idle {
  padding: 24px;
  text-align: center;
}
.stats {
  display: flex;
  gap: 12px;
  flex: none;
}
.stats .stat {
  flex: 0 0 auto;
}
.stats .dev {
  flex: 1;
  min-width: 0;
}
.devname {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14px;
}
</style>
