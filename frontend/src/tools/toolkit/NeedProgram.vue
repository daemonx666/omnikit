<script setup lang="ts">
// Shown by tools that need an external program (FFmpeg, whisper-cli) when it is missing.
// Usage: <NeedProgram name="ffmpeg" @ready="onReady" /> — renders nothing once the program is found.
import { onMounted, ref } from "vue";
import { isInApp } from "../../stores/settings";
import { defineMessages, useToolI18n } from "./i18n";
import { pickFiles } from "./files";
import { programStatus, setProgramPath, type ProgramStatus } from "./media";

const props = defineProps<{ name: "ffmpeg" | "whisper-cli"; /** Show even when found (as a status line). */ showFound?: boolean }>();
const emit = defineEmits<{ (e: "ready", st: ProgramStatus): void }>();

const { t } = useToolI18n(
  defineMessages({
    "zh-CN": {
      missing: "没有找到 {name}",
      ffmpegWhy: "音视频工具使用 FFmpeg 处理文件。正式版会内置 FFmpeg（LGPL 版本）；开发版或自行构建时请先安装。",
      whisperWhy: "语音识别使用 whisper.cpp 的命令行程序 whisper-cli。正式版会内置；开发版或自行构建时请先安装。",
      mac: "macOS：在终端运行",
      win: "Windows：在终端运行",
      or: "或者把程序放到下面任一位置，再点“重新检测”：",
      choose: "选择程序…",
      recheck: "重新检测",
      found: "已找到 {name}：{path}",
      reset: "改回自动查找",
      needApp: "需要在 OmniKit 桌面应用中运行。",
    },
    en: {
      missing: "{name} not found",
      ffmpegWhy: "Audio and video tools use FFmpeg. Release builds include an LGPL build of FFmpeg; for development or your own builds, install it first.",
      whisperWhy: "Speech recognition uses whisper-cli from whisper.cpp. Release builds include it; for development or your own builds, install it first.",
      mac: "macOS: run in Terminal",
      win: "Windows: run in a terminal",
      or: "Or put the program in one of these places and click Check again:",
      choose: "Choose program…",
      recheck: "Check again",
      found: "Using {name}: {path}",
      reset: "Back to automatic",
      needApp: "Runs in the OmniKit desktop app.",
    },
  }),
);

const st = ref<ProgramStatus | null>(null);
const checked = ref(false);
const isMac = navigator.userAgent.includes("Mac");
const install = {
  ffmpeg: { mac: "brew install ffmpeg", win: "winget install Gyan.FFmpeg" },
  "whisper-cli": { mac: "brew install whisper-cpp", win: "https://github.com/ggml-org/whisper.cpp/releases → whisper-bin-x64.zip" },
}[props.name];

async function check() {
  st.value = await programStatus(props.name);
  checked.value = true;
  if (st.value?.found) emit("ready", st.value);
}
async function choose() {
  const [p] = await pickFiles({ multiple: false, title: props.name });
  if (!p) return;
  st.value = await setProgramPath(props.name, p);
  if (st.value.found) emit("ready", st.value);
}
async function reset() {
  st.value = await setProgramPath(props.name, "");
  if (st.value.found) emit("ready", st.value);
}
onMounted(check);
defineExpose({ check });
</script>

<template>
  <div v-if="!isInApp()" class="np hint">{{ t("needApp") }}</div>
  <div v-else-if="checked && st && !st.found" class="np pane">
    <b>{{ t("missing", { name }) }}</b>
    <p class="muted">{{ name === "ffmpeg" ? t("ffmpegWhy") : t("whisperWhy") }}</p>
    <p>
      {{ isMac ? t("mac") : t("win") }} <code class="mono">{{ isMac ? install.mac : install.win }}</code>
    </p>
    <details>
      <summary class="muted">{{ t("or") }}</summary>
      <ul class="mono">
        <li v-for="c in st.candidates" :key="c">{{ c }}</li>
      </ul>
    </details>
    <div class="np-acts">
      <button class="btn primary" @click="check">{{ t("recheck") }}</button>
      <button class="btn" @click="choose">{{ t("choose") }}</button>
    </div>
  </div>
  <div v-else-if="showFound && st?.found" class="np-found hint">
    {{ t("found", { name, path: st.path }) }}
    <button class="icon-btn" @click="reset">{{ t("reset") }}</button>
  </div>
</template>

<style scoped>
.np.pane {
  padding: 14px 16px;
  gap: 6px;
}
.np p {
  margin: 0;
}
.np code {
  background: var(--soft);
  padding: 1px 6px;
  border-radius: 4px;
  user-select: text;
}
.np ul {
  margin: 6px 0 0;
  padding-left: 18px;
  font-size: 11px;
  max-height: 120px;
  overflow: auto;
  user-select: text;
}
.np-acts {
  display: flex;
  gap: 8px;
  margin-top: 6px;
}
.np-found {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
