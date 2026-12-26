<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Clipboard } from "@wailsio/runtime";
import PalettePanel from "../components/PalettePanel.vue";
import ToolGlyph from "../workbench/tools/ToolGlyph.vue";
import { detect, type Detection } from "../lib/detect";
import { getTool } from "../tools/registry";
import { settings } from "../stores/settings";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { hideFloat, onFloatShow, showMain } from "../tools/toolkit/desktop";
import { lang } from "../workbench/store";
import type { ToolManifest } from "../tools/types";
const { t, locale } = useI18n();
const panel = ref<InstanceType<typeof PalettePanel>>();
const clip = ref<{ text: string; detection: Detection } | null>(null);
const clipTool = computed(() => (clip.value ? getTool(clip.value.detection.toolId) : undefined));
const preview = computed(() => clip.value?.text.trim().replace(/\s+/g, " ").slice(0, 72) ?? "");
const isMac = /Mac/.test(navigator.userAgent);
const launchError = ref(""),
  launching = ref(false);
let revision = 0,
  launchRevision = 0;
async function refresh() {
  const current = ++revision;
  launchRevision++;
  clip.value = null;
  launchError.value = "";
  launching.value = false;
  void panel.value?.reset();
  // Preserve the existing opt-in setting and the existing show/mount read points.
  if (!settings.clipboardDetect) return;
  try {
    const text = (await Clipboard.Text()) ?? "";
    if (current !== revision || !settings.clipboardDetect) return;
    const detection = detect(text);
    if (detection) clip.value = { text, detection };
  } catch {
    /* Native clipboard is unavailable in browser preview. */
  }
}
async function close() {
  launchRevision++;
  revision++;
  await hideFloat("palette");
}
async function openMain(path: string, input?: { toolId: string; text: string }) {
  if (launching.value) return;
  const current = ++launchRevision;
  launching.value = true;
  launchError.value = "";
  try {
    await showMain(path, input);
    if (current !== launchRevision) return;
    await hideFloat("palette");
    revision++;
  } catch {
    if (current === launchRevision)
      launchError.value = lang("无法打开主窗口，请重试。", "Could not open the main window. Try again.");
  } finally {
    if (current === launchRevision) launching.value = false;
  }
}
function navigate(path: string) {
  void openMain(path);
}
function pick(tool: ToolManifest) {
  void openMain(`/tool/${tool.id}`);
}
function useClipboard() {
  if (!clip.value) return;
  const { text, detection } = clip.value;
  void openMain(`/tool/${detection.toolId}`, { toolId: detection.toolId, text });
}
function onKey(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || panel.value?.isComposing() || event.repeat || event.defaultPrevented)
    return;
  if (event.key === "Enter" && (event.metaKey || event.ctrlKey) && clip.value) {
    event.preventDefault();
    event.stopPropagation();
    useClipboard();
  }
}
let off = () => {};
onMounted(() => {
  off = onFloatShow("palette", refresh);
  window.addEventListener("keydown", onKey, true);
  void refresh();
});
onUnmounted(() => {
  launchRevision++;
  revision++;
  off();
  window.removeEventListener("keydown", onKey, true);
});
</script>
<template>
  <main class="float-palette">
    <PalettePanel ref="panel" :modal="false" @pick="pick" @navigate="navigate" @close="close"
      ><template #top
        ><button v-if="clip && clipTool" class="clip-suggestion" :disabled="launching" @click="useClipboard">
          <ToolGlyph :id="clipTool.id" :size="27" /><span class="clip-content"
            ><span class="clip-label"
              >{{ t(`clipboard.${clip.detection.kind}` as MessageKey) }}<span>· {{ clipTool.name[locale] }}</span></span
            ><code>{{ preview }}</code></span
          ><kbd>{{ isMac ? "⌘ ↵" : "Ctrl ↵" }}</kbd>
        </button>
        <div v-if="launchError" class="launch-error" role="alert">{{ launchError }}</div></template
      ></PalettePanel
    >
  </main>
</template>
<style scoped>
.float-palette {
  height: 100dvh;
  width: 100vw;
  display: flex;
  overflow: hidden;
  background: var(--panel);
}
.float-palette :deep(.palette) {
  width: 100%;
  height: 100%;
  min-height: 0;
  max-height: none;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  flex: 1;
}
.float-palette :deep(.search-box) {
  height: 59px;
  padding-inline: 18px;
}
.float-palette :deep(.command-results) {
  max-height: none;
  flex: 1;
  min-height: 0;
}
.float-palette :deep(.command-footer) {
  min-height: 43px;
}
.float-palette :deep(.tab-cue) {
  display: none;
}
.clip-suggestion {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 8px 8px 1px;
  padding: 8px 10px;
  border: 1px solid color-mix(in srgb, var(--accent) 13%, var(--line));
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--text);
  text-align: left;
  flex-shrink: 0;
}
.clip-suggestion:hover {
  border-color: var(--accent);
}
.clip-suggestion:disabled {
  opacity: 0.6;
  cursor: default;
}
.clip-content {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.clip-label {
  font-size: 11px;
  font-weight: 550;
  color: var(--accent);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.clip-label > span {
  font-weight: 400;
  color: var(--muted);
}
.clip-content code {
  font: 10px/1.5 var(--mono);
  color: var(--muted);
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.clip-suggestion kbd {
  font: 10px var(--mono);
  border: 1px solid var(--line);
  border-radius: 4px;
  padding: 2px 5px;
  background: var(--panel);
  color: var(--muted);
  flex-shrink: 0;
}
.launch-error {
  padding: 8px 16px;
  color: var(--danger);
  font-size: 11px;
}
</style>
