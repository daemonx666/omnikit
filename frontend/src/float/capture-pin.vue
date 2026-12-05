<script setup lang="ts">
// A pinned screenshot: a small always-on-top window showing one image.
// Drag to move, Esc or double-click to close.
import { onMounted, onUnmounted, ref } from "vue";
import { floatData, hideFloat, onFloatShow } from "../tools/toolkit/desktop";
import { readFileBytes } from "../tools/toolkit/files";
import { useToolI18n } from "../tools/toolkit/i18n";
import messages from "../tools/impl/utilities.screenshot/messages";

const NAME = "capture-pin";
const { t } = useToolI18n(messages);
const url = ref("");

async function load(d: { path: string } | null) {
  if (url.value) URL.revokeObjectURL(url.value);
  url.value = "";
  if (!d?.path) return;
  try {
    url.value = URL.createObjectURL(new Blob([(await readFileBytes(d.path)) as BlobPart], { type: "image/png" }));
  } catch {
    /* the file is gone */
  }
}
function close() {
  void hideFloat(NAME);
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") close();
}
let off = () => {};
onMounted(async () => {
  window.addEventListener("keydown", onKey);
  off = onFloatShow<{ path: string }>(NAME, (d) => void load(d));
  await load(await floatData<{ path: string }>(NAME));
});
onUnmounted(() => {
  off();
  window.removeEventListener("keydown", onKey);
  if (url.value) URL.revokeObjectURL(url.value);
});
</script>

<template>
  <div class="pin" @dblclick="close">
    <img v-if="url" :src="url" draggable="false" alt="" />
    <button class="x" :title="t('pinClose')" :aria-label="t('pinClose')" @click.stop="close" @dblclick.stop>×</button>
  </div>
</template>

<style scoped>
.pin {
  position: fixed;
  inset: 0;
  overflow: hidden;
  background: transparent;
  --wails-draggable: drag;
  box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.35);
}
img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  pointer-events: none;
}
.x {
  --wails-draggable: no-drag;
  position: absolute;
  right: 4px;
  top: 4px;
  width: 22px;
  height: 22px;
  border: 0;
  border-radius: 50%;
  background: rgb(0 0 0 / 0.55);
  color: #fff;
  font-size: 15px;
  line-height: 1;
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.12s;
}
.pin:hover .x {
  opacity: 1;
}
</style>
