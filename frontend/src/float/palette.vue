<script setup lang="ts">
// Floating command palette, opened by the global shortcut. Picking a tool opens
// it in the main window; if the clipboard holds something a tool understands,
// that tool is offered first.
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Clipboard } from "@wailsio/runtime";
import PalettePanel from "../components/PalettePanel.vue";
import { detect, type Detection } from "../lib/detect";
import { getTool } from "../tools/registry";
import { settings } from "../stores/settings";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { hideFloat, onFloatShow, showMain } from "../tools/toolkit/desktop";
import type { ToolManifest } from "../tools/types";

const { t, locale } = useI18n();
const panel = ref<InstanceType<typeof PalettePanel>>();
const clip = ref<{ text: string; detection: Detection } | null>(null);
const clipTool = computed(() => (clip.value ? getTool(clip.value.detection.toolId) : undefined));
const isMac = /Mac/.test(navigator.userAgent);
const preview = computed(() => clip.value?.text.trim().replace(/\s+/g, " ").slice(0, 60) ?? "");

async function refresh() {
  clip.value = null;
  panel.value?.reset();
  if (!settings.clipboardDetect) return;
  try {
    const text = (await Clipboard.Text()) ?? "";
    const d = detect(text);
    if (d) clip.value = { text, detection: d };
  } catch {
    /* outside the app */
  }
}

async function close() {
  await hideFloat("palette");
}
async function pick(tool: ToolManifest) {
  await close();
  await showMain(`/tool/${tool.id}`);
}
async function useClipboard() {
  if (!clip.value) return;
  const { text, detection } = clip.value;
  await close();
  await showMain(`/tool/${detection.toolId}`, { toolId: detection.toolId, text });
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && clip.value) {
    e.preventDefault();
    void useClipboard();
  }
}

let off = () => {};
onMounted(() => {
  off = onFloatShow("palette", refresh);
  window.addEventListener("keydown", onKey, true);
  void refresh();
});
onUnmounted(() => {
  off();
  window.removeEventListener("keydown", onKey, true);
});
</script>

<template>
  <div class="float-palette">
    <PalettePanel ref="panel" @pick="pick" @close="close">
      <template #top>
        <button v-if="clip && clipTool" class="clip" @click="useClipboard">
          <span>📋 {{ t(`clipboard.${clip.detection.kind}` as MessageKey) }}</span>
          <code>{{ preview }}</code>
          <span class="spacer" />
          <span class="muted">{{ t("clipboard.open", { tool: clipTool.name[locale] }) }}</span>
          <kbd>{{ isMac ? "⌘↵" : "Ctrl+↵" }}</kbd>
        </button>
      </template>
    </PalettePanel>
  </div>
</template>

<style scoped>
.float-palette {
  height: 100vh;
  display: flex;
}
.float-palette :deep(.palette) {
  width: 100%;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  flex: 1;
}
.float-palette :deep(ul) {
  max-height: none;
  flex: 1;
}
.clip {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 6px 6px 0;
  padding: 7px 10px;
  border: 0;
  border-radius: 6px;
  background: var(--accent-soft);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.clip code {
  font: 12px var(--mono);
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.spacer {
  flex: 1;
}
kbd {
  font: 11px var(--mono);
  color: var(--muted);
}
</style>
