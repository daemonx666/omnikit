<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import NeedProgram from "../../toolkit/NeedProgram.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import { baseName, formatBytes, openPath, pickFolder, reveal } from "../../toolkit/files";
import { ffmpegInfo } from "../../toolkit/media";
import { isInApp } from "../../../stores/settings";
import * as MediaTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/mediatools/service";
import type { ScreenDevices } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/mediatools/models";
import { classifyRecError, clock, needsFpsWarning, parseRegion, tailLines } from "./capture";
import { rs } from "./state";
import messages from "./messages";

const ID = "video.screen-recorder";
const { t, locale } = useToolI18n(messages);
const inApp = isInApp();
const isMac = navigator.userAgent.includes("Mac");

const o = usePersisted(ID, "opts", {
  screen: 0,
  display: 1,
  audio: "",
  fps: 30,
  maxHeight: 0,
  cursor: true,
  showClicks: true,
  regionOn: false,
  folder: "",
});
const region = ref({ x: 0 as number | null, y: 0 as number | null, w: 1280 as number | null, h: 720 as number | null });

const hasFF = ref(false);
const devs = ref<ScreenDevices | null>(null);
const error = ref("");
const showPerm = ref(false);
const stalled = ref(false);
const tick = ref(0);
let poll = 0;

const regionParsed = computed(() => (o.value.regionOn ? parseRegion(region.value) : { region: null, error: "" as const }));
const canStart = computed(
  () => inApp && hasFF.value && !!devs.value?.supported && rs.phase === "idle" && !regionParsed.value.error,
);
const elapsed = computed(() => (rs.phase === "recording" ? (tick.value, Date.now() - rs.startedAt) : 0));
const folder = computed(() => o.value.folder || devs.value?.defaultFolder || "");
const warn60 = computed(() => needsFpsWarning(o.value.fps, !!devs.value?.hardware));
const screens = computed(() => devs.value?.screens ?? []);
const mics = computed(() => devs.value?.audio ?? []);
const isWin = computed(() => devs.value?.platform === "windows");

async function load() {
  if (!inApp) return;
  hasFF.value = !!(await ffmpegInfo());
  if (!hasFF.value) return;
  try {
    devs.value = await MediaTools.ScreenRecorderDevices();
    if (devs.value.platform === "darwin") {
      const list = devs.value.screens ?? [];
      if (!list.some((s) => s.index === o.value.screen)) o.value.screen = list[0]?.index ?? 0;
      if (o.value.audio && !(devs.value.audio ?? []).some((a) => String(a.index) === o.value.audio)) o.value.audio = "";
    } else if (devs.value.platform === "windows") {
      if (o.value.audio && !(devs.value.audio ?? []).some((a) => a.name === o.value.audio)) o.value.audio = "";
    }
  } catch (e) {
    error.value = t("errOther", { msg: tailLines(String((e as Error)?.message ?? e)) });
  }
}

async function chooseFolder() {
  const p = await pickFolder();
  if (p) o.value.folder = p;
}

function showFailure(msg: string) {
  if (classifyRecError(msg) === "noFrames") {
    error.value = t("errNoFrames");
    showPerm.value = isMac;
  } else {
    error.value = t("errOther", { msg: tailLines(msg) });
    showPerm.value = isMac && /avfoundation|capture|permission|device/i.test(msg);
  }
}

async function start() {
  if (!canStart.value) return;
  error.value = "";
  stalled.value = false;
  showPerm.value = false;
  rs.phase = "starting";
  try {
    const mac = devs.value?.platform === "darwin";
    rs.id = await MediaTools.ScreenRecorderStart({
      screen: mac ? o.value.screen : Math.max(0, o.value.display - 1),
      audio: o.value.audio,
      fps: o.value.fps,
      region: regionParsed.value.region,
      showClicks: o.value.showClicks,
      cursor: o.value.cursor,
      maxHeight: o.value.maxHeight,
      folder: o.value.folder,
      pixelFormat: "",
    });
    rs.startedAt = Date.now();
    rs.phase = "recording";
    beginPolling();
  } catch (e) {
    rs.phase = "idle";
    error.value = t("startFailed", { msg: tailLines(String((e as Error)?.message ?? e)) });
    showPerm.value = isMac;
  }
}

function beginPolling() {
  clearInterval(poll);
  poll = window.setInterval(async () => {
    tick.value++;
    if (rs.phase !== "recording") return;
    try {
      const st = await MediaTools.ScreenRecorderStatus(rs.id);
      stalled.value = !!st.stalled;
      if (st.stalled) showPerm.value = isMac;
      if (!st.running) {
        // ffmpeg ended by itself: collect what it said and clean up.
        clearInterval(poll);
        const msg = st.error || "";
        rs.phase = "idle";
        try {
          await MediaTools.ScreenRecorderStop(rs.id);
        } catch {
          /* the file was discarded */
        }
        showFailure(msg);
      }
    } catch {
      clearInterval(poll);
      rs.phase = "idle";
    }
  }, 500);
}

async function stop() {
  if (rs.phase !== "recording") return;
  clearInterval(poll);
  rs.phase = "stopping";
  try {
    const r = await MediaTools.ScreenRecorderStop(rs.id);
    rs.recordings.unshift(r);
  } catch (e) {
    showFailure(String((e as Error)?.message ?? e));
  } finally {
    rs.phase = "idle";
    stalled.value = false;
  }
}

onMounted(async () => {
  await load();
  if (rs.phase === "recording") beginPolling();
});
onUnmounted(() => clearInterval(poll));
</script>

<template>
  <div class="tool-page sr">
    <NeedProgram name="ffmpeg" @ready="hasFF = true" />
    <div class="grid">
      <div class="pane opts">
        <div class="scroll">
          <div v-if="inApp && devs && !devs.supported" class="hint danger">{{ t("unsupported") }}</div>
          <div v-if="devs?.platform === 'darwin' && screens.length" class="field">
            <label for="sr-screen">{{ t("screen") }}</label>
            <select id="sr-screen" v-model.number="o.screen" :disabled="rs.phase !== 'idle'">
              <option v-for="(s, i) in screens" :key="s.index" :value="s.index">{{ t("screenN", { n: i + 1 }) }} ({{ s.name }})</option>
            </select>
          </div>
          <div v-else-if="isWin" class="field">
            <label for="sr-disp">{{ t("display") }}</label>
            <input id="sr-disp" v-model.number="o.display" type="number" min="1" max="8" :disabled="rs.phase !== 'idle'" />
          </div>
          <div class="field">
            <label for="sr-mic">{{ t("mic") }}</label>
            <select id="sr-mic" v-model="o.audio" :disabled="rs.phase !== 'idle'">
              <option value="">{{ t("micNone") }}</option>
              <option v-for="a in mics" :key="a.index" :value="isWin ? a.name : String(a.index)">{{ a.name }}</option>
            </select>
          </div>
          <div class="field">
            <span class="label">{{ t("fps") }}</span>
            <div class="seg">
              <button v-for="f in [15, 30, 60]" :key="f" :class="{ on: o.fps === f }" :disabled="rs.phase !== 'idle'" @click="o.fps = f">{{ f }}</button>
            </div>
            <p v-if="warn60" class="hint danger">{{ t("warn60") }}</p>
          </div>
          <div class="field">
            <label for="sr-h">{{ t("maxRes") }}</label>
            <select id="sr-h" v-model.number="o.maxHeight" :disabled="rs.phase !== 'idle'">
              <option :value="0">{{ t("keep") }}</option>
              <option :value="1080">1080p</option>
              <option :value="720">720p</option>
            </select>
          </div>
          <div class="field">
            <label class="check"><input v-model="o.regionOn" type="checkbox" :disabled="rs.phase !== 'idle'" /> {{ t("region") }}</label>
            <template v-if="o.regionOn">
              <div class="region">
                <label>{{ t("regionX") }}<input v-model.number="region.x" type="number" min="0" :disabled="rs.phase !== 'idle'" /></label>
                <label>{{ t("regionY") }}<input v-model.number="region.y" type="number" min="0" :disabled="rs.phase !== 'idle'" /></label>
                <label>{{ t("regionW") }}<input v-model.number="region.w" type="number" min="16" :disabled="rs.phase !== 'idle'" /></label>
                <label>{{ t("regionH") }}<input v-model.number="region.h" type="number" min="16" :disabled="rs.phase !== 'idle'" /></label>
              </div>
              <p v-if="regionParsed.error" class="hint danger">{{ t(regionParsed.error) }}</p>
              <p v-else class="hint">{{ t("regionHint") }}</p>
            </template>
          </div>
          <div class="field">
            <label class="check"><input v-model="o.cursor" type="checkbox" :disabled="rs.phase !== 'idle'" /> {{ t("cursor") }}</label>
            <label v-if="devs?.platform === 'darwin'" class="check"><input v-model="o.showClicks" type="checkbox" :disabled="rs.phase !== 'idle' || !o.cursor" /> {{ t("clicks") }}</label>
          </div>
          <div v-if="inApp" class="field">
            <label>{{ t("folder") }}</label>
            <div class="folder">
              <span class="mono path" :title="folder">{{ folder }}</span>
              <button class="btn" :disabled="rs.phase !== 'idle'" @click="chooseFolder">{{ t("chooseFolder") }}</button>
            </div>
          </div>
          <p v-if="devs?.encoder" class="hint">{{ t(devs.hardware ? "encoderHw" : "encoderSw", { name: devs.encoder }) }}</p>
          <p class="hint">{{ t("noSysAudio") }}</p>
        </div>
      </div>

      <div class="pane main">
        <div class="stage">
          <div class="clock mono" :class="{ live: rs.phase === 'recording' }">{{ clock(elapsed) }}</div>
          <button v-if="rs.phase !== 'recording' && rs.phase !== 'stopping'" class="btn primary big" :disabled="!canStart" @click="start">
            ● {{ rs.phase === "starting" ? t("starting") : t("start") }}
          </button>
          <button v-else class="btn primary big" :disabled="rs.phase === 'stopping'" @click="stop">■ {{ rs.phase === "stopping" ? t("stopping") : t("stop") }}</button>
          <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
          <p v-if="stalled" class="hint danger msg">{{ t("stalled") }}</p>
          <p v-if="error" class="hint danger msg">{{ error }}</p>
          <div v-if="showPerm" class="perm">
            <b>{{ t("permTitle") }}</b>
            <p>{{ t("permBody") }}</p>
          </div>
          <p v-if="!error && !stalled" class="hint">{{ t("hint") }}</p>
        </div>
        <div class="pane-head list-head">
          <span>{{ t("recordings") }}</span>
        </div>
        <div class="list">
          <p v-if="!rs.recordings.length" class="muted empty">{{ t("noRecordings") }}</p>
          <div v-for="r in rs.recordings" :key="r.path" class="rec">
            <span class="name" :title="r.path">{{ baseName(r.path) }}</span>
            <span class="muted mono">{{ clock(r.durationMs) }} · {{ formatBytes(r.size, locale) }}</span>
            <span class="spacer" />
            <button class="btn" @click="openPath(r.path)">{{ t("open") }}</button>
            <button class="btn" @click="reveal(r.path)">{{ isMac ? t("reveal") : t("revealWin") }}</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.grid {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  gap: 12px;
}
.opts,
.main {
  min-height: 0;
}
.opts .scroll {
  flex: 1;
  overflow: auto;
  padding: 12px;
}
.field .seg {
  align-self: flex-start;
}
.region {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.region label {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
  color: var(--muted);
}
.region input {
  width: 100%;
}
.folder {
  display: flex;
  gap: 6px;
  align-items: center;
}
.path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  direction: rtl;
  text-align: left;
}
.stage {
  padding: 18px 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  border-bottom: 1px solid var(--line);
}
.clock {
  font-size: 48px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.clock.live {
  color: var(--danger);
}
.btn.big {
  padding: 8px 28px;
  font-size: 14px;
}
.msg {
  max-width: 560px;
  text-align: center;
  font-size: 12px;
  line-height: 1.5;
}
.perm {
  max-width: 560px;
  background: var(--soft);
  border-radius: 8px;
  padding: 10px 12px;
  font-size: 12px;
  line-height: 1.5;
}
.perm p {
  margin: 4px 0 0;
  color: var(--muted);
}
.list-head {
  border-bottom: 1px solid var(--line);
}
.list {
  flex: 1;
  overflow: auto;
  min-height: 0;
}
.empty {
  text-align: center;
  padding: 20px;
}
.rec {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
}
.rec .name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 0 1 auto;
  user-select: text;
}
</style>
