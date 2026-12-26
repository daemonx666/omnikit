<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount } from "vue";
import { useRouter } from "vue-router";
import { dialog, lang, say } from "../store";
import { paletteOpen } from "../../stores/ui";
import { pickFiles, onFilesDropped, statFile } from "../../tools/toolkit/files";
import { isInApp } from "../../stores/settings";
import { destination, stageFiles, extensions, type WorkspaceFile } from "./openFiles";
import Icon from "../Icon.vue";
const router = useRouter(),
  picker = ref<HTMLInputElement>(),
  dragging = ref(false);
let stop = () => {},
  disposed = false;
let ticket = 0;
async function open(files: WorkspaceFile[], drop = false) {
  if (!files.length || disposed || blocked()) return;
  const version = ++ticket;
  let id = destination(files);
  if (drop && isInApp() && files.length <= 2 && files.every((f) => typeof f === "string")) {
    try {
      const info = await Promise.all(files.map((f) => statFile(f as string)));
      if (info.some((f) => f.isDir)) id = info.every((f) => f.isDir) ? "file.folder-diff" : null;
    } catch {
      say(lang("无法读取所选项目", "Cannot read this selection"));
      return;
    }
  }
  if (disposed || version !== ticket || blocked()) return;
  if (!id) {
    say(
      lang("请选择一至两个同类文件或文件夹，或一份日志。", "Choose one or two files of the same type, folders, or a log."),
    );
    return;
  }
  const clear = stageFiles(id, files);
  try {
    if (await router.push("/tool/" + id)) {
      clear();
      return;
    }
    // Bound lifetime if a lazy-loaded tool fails or the user immediately navigates away.
    setTimeout(clear, 15000);
  } catch {
    clear();
    say(lang("打开失败，请重试", "Could not open the tool"));
  }
}
async function choose() {
  if (!isInApp()) {
    if (picker.value) {
      picker.value.value = "";
      picker.value.click();
    }
    return;
  }
  try {
    await open(await pickFiles({ multiple: true, title: lang("打开文件", "Open files") }));
  } catch {
    say(lang("无法打开文件选择器", "Could not open the file picker"));
  }
}
function blocked() {
  return !!dialog.value || paletteOpen.value || !!document.querySelector("dialog[open]");
}
function shortcut(e: KeyboardEvent) {
  if (e.defaultPrevented || e.isComposing || e.repeat || blocked()) return;
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "o") {
    e.preventDefault();
    void choose();
  }
}
function drag(e: DragEvent) {
  if (blocked()) return;
  if (!e.dataTransfer?.types.includes("Files")) return;
  e.preventDefault();
  dragging.value = true;
}
function leave(e: DragEvent) {
  if (!e.relatedTarget) dragging.value = false;
}
function drop(e: DragEvent) {
  dragging.value = false;
  if (!e.dataTransfer?.files.length) return;
  e.preventDefault();
  if (!isInApp()) void open(Array.from(e.dataTransfer.files));
}
onMounted(() => {
  window.addEventListener("keydown", shortcut);
  window.addEventListener("dragover", drag);
  window.addEventListener("dragleave", leave);
  window.addEventListener("drop", drop);
  stop = onFilesDropped(({ paths }) => {
    dragging.value = false;
    void open(paths, true);
  });
});
onBeforeUnmount(() => {
  disposed = true;
  stop();
  window.removeEventListener("keydown", shortcut);
  window.removeEventListener("dragover", drag);
  window.removeEventListener("dragleave", leave);
  window.removeEventListener("drop", drop);
});
</script>
<template>
  <button
    class="pick no-drag"
    @click="choose"
    :aria-label="lang('打开文件', 'Open files')"
    :title="lang('打开文件，或拖入两份文件对比', 'Open files or drop a pair to compare')"
  >
    <Icon name="folder-open" :size="16" /><span>{{ lang("打开文件", "Open files") }}</span>
  </button>
  <input
    hidden
    type="file"
    ref="picker"
    multiple
    :accept="extensions.map((e) => '.' + e).join(',')"
    @change="open(Array.from(picker?.files ?? []))"
  />
  <div v-if="dragging" id="workspace-drop" class="drop" data-file-drop-target>
    <Icon name="file-input" :size="37" /><b>{{ lang("松开以打开文件", "Drop to open") }}</b>
    {{ lang("文件夹、配置、表格、图片、JSON 与日志", "Folders, configs, tables, images, JSON and logs") }}
  </div>
</template>
<style scoped>
.pick {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--wb-ink);
  padding: 7px 9px;
  font-size: 13px;
  white-space: nowrap;
}
.pick:hover {
  background: var(--soft);
  color: var(--accent);
}
.drop {
  position: fixed;
  z-index: 130;
  inset: 14px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--accent);
  background: color-mix(in srgb, var(--panel) 90%, transparent);
  backdrop-filter: blur(10px);
  border: 2px dashed var(--accent);
  border-radius: 20px;
}
.drop > * {
  pointer-events: none;
}
.drop b {
  font-size: 20px;
}
@media (max-width: 1050px) {
  .pick span {
    display: none;
  }
}
</style>
