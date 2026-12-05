<script setup lang="ts">
// Pick a local model of a group; download it (after showing size + license), cancel, delete.
// v-model is the selected model id. Emits "ready" with the installed model id.
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Browser } from "@wailsio/runtime";
import { isInApp } from "../../stores/settings";
import { defineMessages, useToolI18n } from "./i18n";
import { formatBytes } from "./files";
import { networkAllowed } from "./network";
import { cancelModel, deleteModel, downloadModel, listModels, onModelProgress, type ModelStatus } from "./media";

const props = defineProps<{ group: string; toolId: string }>();
const model = defineModel<string>({ default: "" });

const { t, locale } = useToolI18n(
  defineMessages({
    "zh-CN": {
      model: "模型",
      installed: "已下载",
      notInstalled: "未下载",
      recommended: "推荐",
      download: "下载（{size}）",
      downloading: "下载中 {pct}%",
      verifying: "校验中…",
      cancel: "取消",
      delete: "删除",
      license: "许可证：{license}",
      source: "来源",
      note: "模型从 {host} 下载，保存在本机，下载后可离线使用。",
      netOff: "联网已关闭：请在 设置 → 隐私 中允许本工具联网，才能下载模型。",
      failed: "下载失败：{error}",
      none: "没有可用的模型",
    },
    en: {
      model: "Model",
      installed: "Downloaded",
      notInstalled: "Not downloaded",
      recommended: "Recommended",
      download: "Download ({size})",
      downloading: "Downloading {pct}%",
      verifying: "Verifying…",
      cancel: "Cancel",
      delete: "Delete",
      license: "License: {license}",
      source: "Source",
      note: "Downloaded from {host} and kept on this computer; works offline afterwards.",
      netOff: "Network is off for this tool. Allow it in Settings → Privacy to download the model.",
      failed: "Download failed: {error}",
      none: "No models available",
    },
  }),
);
const emit = defineEmits<{ (e: "ready", id: string): void }>();

const list = ref<ModelStatus[]>([]);
const progress = ref<Record<string, { pct: number; state: string }>>({});
const error = ref("");
const current = computed(() => list.value.find((m) => m.id === model.value));
const host = computed(() => {
  try {
    return new URL(current.value?.url ?? "").host;
  } catch {
    return "";
  }
});
const loc = (m: { [k: string]: string | undefined } | null | undefined) => (m ? (m[locale.value] ?? m.en ?? "") : "");

async function refresh() {
  list.value = await listModels(props.group);
  if (!model.value || !list.value.some((m) => m.id === model.value)) {
    model.value = (list.value.find((m) => m.installed) ?? list.value.find((m) => m.recommended) ?? list.value[0])?.id ?? "";
  }
  if (current.value?.installed) emit("ready", current.value.id);
}
watch(model, () => {
  error.value = "";
  if (current.value?.installed) emit("ready", current.value.id);
});

async function download() {
  if (!current.value) return;
  error.value = "";
  try {
    await downloadModel(current.value.id);
    progress.value[current.value.id] = { pct: 0, state: "downloading" };
  } catch (e) {
    error.value = String((e as Error)?.message ?? e).includes("NETWORK_DISABLED") ? t("netOff") : String(e);
  }
}
async function remove() {
  if (!current.value) return;
  await deleteModel(current.value.id);
  await refresh();
}
const stop = onModelProgress((p) => {
  if (!list.value.some((m) => m.id === p.id)) return;
  if (p.state === "downloading" || p.state === "verifying") progress.value[p.id] = { pct: Math.floor(p.progress * 100), state: p.state };
  else {
    delete progress.value[p.id];
    if (p.state === "failed" && p.id === model.value) error.value = t("failed", { error: p.error ?? "" });
    void refresh();
  }
});
onMounted(refresh);
onUnmounted(stop);
defineExpose({ refresh });
</script>

<template>
  <div class="field mp">
    <label>{{ t("model") }}</label>
    <select v-model="model" :disabled="!isInApp() || !list.length">
      <option v-if="!list.length" value="">{{ t("none") }}</option>
      <option v-for="m in list" :key="m.id" :value="m.id">
        {{ loc(m.name) }} · {{ formatBytes(m.size, locale) }} · {{ m.installed ? t("installed") : t("notInstalled") }}{{ m.recommended ? " · " + t("recommended") : "" }}
      </option>
    </select>
    <template v-if="current">
      <p class="hint">{{ loc(current.description) }}</p>
      <p class="hint">
        {{ t("license", { license: current.license }) }}
        <a v-if="current.licenseUrl" href="#" @click.prevent="Browser.OpenURL(current.licenseUrl)">↗</a>
        · <a v-if="current.source" href="#" @click.prevent="Browser.OpenURL(current.source)">{{ t("source") }}</a>
      </p>
      <div v-if="!current.installed" class="mp-dl">
        <template v-if="progress[current.id]">
          <div class="mp-bar"><i :style="{ width: progress[current.id].pct + '%' }" /></div>
          <span class="hint">{{ progress[current.id].state === "verifying" ? t("verifying") : t("downloading", { pct: progress[current.id].pct }) }}</span>
          <button class="btn" @click="cancelModel(current.id)">{{ t("cancel") }}</button>
        </template>
        <template v-else>
          <button class="btn primary" :disabled="!isInApp()" @click="download">{{ t("download", { size: formatBytes(current.size, locale) }) }}</button>
          <p class="hint">{{ t("note", { host }) }}</p>
          <p v-if="!networkAllowed(toolId)" class="hint danger">{{ t("netOff") }}</p>
        </template>
      </div>
      <button v-else class="icon-btn mp-del" @click="remove">{{ t("delete") }}</button>
      <p v-if="error" class="hint danger">{{ error }}</p>
    </template>
  </div>
</template>

<style scoped>
.mp select {
  width: 100%;
}
.mp .hint {
  margin: 0;
}
.mp a {
  color: var(--accent);
}
.mp-dl {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: stretch;
}
.mp-bar {
  height: 5px;
  background: var(--soft);
  border-radius: 3px;
  overflow: hidden;
}
.mp-bar i {
  display: block;
  height: 100%;
  background: var(--accent);
}
.mp-del {
  align-self: flex-start;
  color: var(--danger);
}
</style>
