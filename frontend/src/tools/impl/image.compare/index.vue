<script setup lang="ts">
import { receiveFiles } from "../../../workbench/tools/openFiles";
import { ref, shallowRef, computed, onMounted, onBeforeUnmount, nextTick, watch } from "vue";
import { readLocalImage, type LocalImageSource } from "../../toolkit/localImage";
import { isInApp } from "../../../stores/settings";
import { onFilesDropped } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import Icon from "../../../workbench/Icon.vue";
import { highlight, fits } from "./pixels";
import { specimen } from "./sample";
import messages from "./messages";
const { t } = useToolI18n(messages);
type Shot = { name: string; pixels: ImageData };
type Pair = [Shot | null, Shot | null];
const images = shallowRef<Pair>([null, null]);
const ready = computed(() => !!images.value[0] && !!images.value[1]);
const modes = ["wipe", "fade", "diff"] as const;
const mode = ref<(typeof modes)[number]>("wipe"),
  pos = ref(50),
  threshold = ref(0),
  target = ref(0);
const before = ref<HTMLCanvasElement>(),
  after = ref<HTMLCanvasElement>(),
  delta = ref<HTMLCanvasElement>();
const picker = ref<HTMLInputElement>(),
  error = ref(""),
  busy = ref(false),
  saved = ref(false),
  loading = ref(false);
const stats = ref<{ changed: number; total: number; width: number; height: number }>();
const differentSize = computed(
  () =>
    images.value[0]?.pixels.width !== images.value[1]?.pixels.width ||
    images.value[0]?.pixels.height !== images.value[1]?.pixels.height,
);
let off = () => {},
  rev = 0;
async function decodeImage(source: LocalImageSource): Promise<Shot> {
  const { blob, name } = await readLocalImage(source, 16 << 20);
  const bytes = new Uint8Array(await blob.slice(0, 12).arrayBuffer());
  const header = String.fromCharCode(...bytes);
  if (
    !header.startsWith("\x89PNG\r\n\x1a\n") &&
    !header.startsWith("\xff\xd8\xff") &&
    !(header.startsWith("RIFF") && header.endsWith("WEBP"))
  )
    throw Error("bad");
  const url = URL.createObjectURL(blob);
  try {
    const img = new Image();
    img.src = url;
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve();
      img.onerror = () => reject(Error("bad"));
      if (img.complete && img.naturalWidth) resolve();
    });
    if (!fits(img.naturalWidth, img.naturalHeight)) throw Error("size");
    await img.decode();
    const c = document.createElement("canvas");
    c.width = img.naturalWidth;
    c.height = img.naturalHeight;
    const ctx = c.getContext("2d")!;
    ctx.drawImage(img, 0, 0);
    const pixels = ctx.getImageData(0, 0, c.width, c.height);
    c.width = c.height = 0;
    return { name, pixels };
  } finally {
    URL.revokeObjectURL(url);
  }
}
function choose(index: number) {
  target.value = index;
  if (picker.value) {
    picker.value.value = "";
    picker.value.click();
  }
}
async function load(files: LocalImageSource[], index: number) {
  if (!files.length || loading.value) return;
  if (files.length > 2) {
    error.value = t("max");
    return;
  }
  const seq = ++rev;
  error.value = "";
  loading.value = true;
  try {
    const next = images.value.slice() as Pair;
    for (let i = 0; i < files.length; i++) {
      next[files.length === 2 ? i : index] = await decodeImage(files[i]);
      if (seq !== rev) return;
    }
    const [a, b] = next;
    if (a && b && !fits(Math.max(a.pixels.width, b.pixels.width), Math.max(a.pixels.height, b.pixels.height)))
      throw Error("size");
    images.value = next;
  } catch (e) {
    if (seq === rev) error.value = t(/size|too large/.test(String(e)) ? "size" : "bad");
  } finally {
    if (seq === rev) loading.value = false;
  }
}
function sample() {
  if (loading.value) return;
  images.value = [
    { name: t("sampleName") + " A", pixels: specimen(false) },
    { name: t("sampleName") + " B", pixels: specimen(true) },
  ];
  mode.value = "wipe";
  pos.value = 50;
  threshold.value = 0;
  error.value = "";
}
function reset() {
  rev++;
  images.value = [null, null];
  mode.value = "wipe";
  threshold.value = 0;
  pos.value = 50;
  error.value = "";
  loading.value = false;
}
watch([images, threshold], ([pair, limit], [previous], cleanup) => {
  saved.value = false;
  busy.value = false;
  const [a, b] = pair;
  if (!a || !b) {
    stats.value = undefined;
    return;
  }
  busy.value = true;
  const timer = setTimeout(
    async () => {
      try {
        const { changed, total, width, height, data } = highlight(a.pixels, b.pixels, limit);
        stats.value = { changed, total, width, height };
        await nextTick();
        if (images.value !== pair || limit !== threshold.value || !delta.value) return;
        function paint(canvas: HTMLCanvasElement, pixels: ImageData) {
          canvas.width = width;
          canvas.height = height;
          canvas.getContext("2d")!.putImageData(pixels, 0, 0);
        }
        if (previous !== pair || before.value?.width !== width) {
          paint(before.value!, a.pixels);
          paint(after.value!, b.pixels);
        }
        paint(delta.value, new ImageData(data, width, height));
      } catch {
        error.value = t("size");
        stats.value = undefined;
      } finally {
        busy.value = false;
      }
    },
    pair === previous ? 130 : 0,
  );
  cleanup(() => clearTimeout(timer));
});
async function download() {
  if (!delta.value || busy.value || !ready.value) return;
  const pair = images.value,
    tolerance = threshold.value;
  try {
    const blob = await new Promise<Blob | null>((resolve) => delta.value!.toBlob(resolve, "image/png"));
    if (!blob) throw Error();
    const path = await saveFile("OmniKit-difference.png", blob);
    if (pair === images.value && tolerance === threshold.value) saved.value = !!path;
  } catch {
    error.value = t("saveFail");
  }
}
function paste(e: ClipboardEvent) {
  const files = e.clipboardData?.files;
  if (!files?.length || (e.target as HTMLElement)?.closest?.('[role="dialog"]')) return;
  e.preventDefault();
  void load(Array.from(files), images.value[0] ? 1 : 0);
}
onMounted(() => {
  const incomingFiles = receiveFiles("image.compare");
  if (incomingFiles.length) void load(incomingFiles, 0);
  window.addEventListener("paste", paste);
  off = onFilesDropped((p) => {
    if (/^compare-[01]$/.test(p.target)) void load(p.paths, Number(p.target.slice(-1)));
  });
});
onBeforeUnmount(() => {
  rev++;
  off();
  window.removeEventListener("paste", paste);
});
</script>
<template>
  <div class="tool-page scroll image-compare">
    <input
      ref="picker"
      type="file"
      hidden
      accept="image/png,image/jpeg,image/webp"
      multiple
      @change="load(Array.from(picker?.files ?? []), target)"
    />
    <div class="opts-row">
      <div class="seg">
        <button v-for="m in modes" :key="m" :class="{ on: m === mode }" :aria-pressed="mode === m" @click="mode = m">
          {{ t(m) }}
        </button>
      </div>
      <button v-if="!images[0] && !images[1]" class="btn" :disabled="loading" @click="sample">{{ t("sample") }}</button>
      <span class="spacer" />
      <button class="btn" :disabled="!ready || loading" @click="images = [images[1], images[0]]">
        <Icon name="arrow-left-right" :size="15" />{{ t("swap") }}
      </button>
      <button class="btn" :disabled="!images[0] && !images[1] && !loading" @click="reset">{{ t("clear") }}</button>
      <button class="btn primary" :disabled="busy || loading || !stats" @click="download">
        <Icon name="file-down" :size="15" />{{ t("export") }}
      </button>
    </div>
    <div class="sources" :class="{ ready }">
      <button
        v-for="(s, i) in images"
        :id="'compare-' + i"
        :key="i"
        class="pane source"
        data-file-drop-target
        @click="choose(i)"
        @dragover.prevent
        @drop.prevent="!isInApp() && load(Array.from($event.dataTransfer?.files ?? []), i)"
      >
        <Icon :name="s ? 'image' : 'image-plus'" :size="ready ? 18 : 38" />
        <b>{{ i ? t("right") : t("left") }}</b>
        <span class="wb-clip">{{ s?.name || t("drop") }}</span>
        <small v-if="s">{{ s.pixels.width }} × {{ s.pixels.height }}</small>
        <span class="replace" v-if="s">{{ t("replace") }}</span>
      </button>
    </div>
    <p class="muted" v-if="!ready">{{ t("type") }}</p>
    <p v-if="error" class="danger" role="alert">{{ error }}</p>
    <template v-if="ready && stats">
      <div class="stage">
        <div
          class="view"
          :style="{
            aspectRatio: stats.width + '/' + stats.height,
            width: 'min(100%, ' + (stats.width / stats.height) * 100 + 'cqh)',
          }"
        >
          <canvas
            ref="before"
            v-show="mode !== 'diff'"
            :style="{ clipPath: mode === 'wipe' ? 'inset(0 ' + (100 - pos) + '% 0 0)' : 'none' }"
          />
          <canvas
            ref="after"
            v-show="mode !== 'diff'"
            :style="{
              clipPath: mode === 'wipe' ? 'inset(0 0 0 ' + pos + '%)' : 'none',
              opacity: mode === 'fade' ? pos / 100 : 1,
            }"
          />
          <canvas ref="delta" v-show="mode === 'diff'" />
          <template v-if="mode === 'wipe'">
            <i :style="{ left: pos + '%' }"
              ><span><Icon name="chevrons-left-right" /></span
            ></i>
            <input type="range" min="0" max="100" v-model.number="pos" :aria-label="t('position')" class="scrub" />
          </template>
        </div>
      </div>
      <div class="opts-row details">
        <span v-if="busy || loading" role="status">{{ t("loading") }}</span>
        <span v-else-if="!stats.changed" class="ok">{{ t(threshold ? "similar" : "same") }}</span>
        <span v-else
          ><b>{{ stats.changed.toLocaleString() }}</b> {{ t("changed") }} ·
          {{ ((100 * stats.changed) / stats.total).toFixed(2) }}%</span
        >
        <span class="spacer" />
        <label v-if="mode === 'fade'"
          >{{ t("opacity") }} <input type="range" min="0" max="100" v-model.number="pos" />{{ pos }}%</label
        >
        <label
          >{{ t("tolerance") }} <input type="range" min="0" max="255" v-model.number="threshold" />{{ threshold }}</label
        >
      </div>
      <p class="muted" v-if="differentSize">{{ t("mismatch") }}</p>
      <p v-if="saved" role="status" class="ok">{{ t("saved") }}</p>
    </template>
  </div>
</template>
<style scoped>
.sources {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  flex: 1;
  min-height: 230px;
}
.sources.ready {
  flex: none;
  min-height: 0;
}
.source {
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--muted);
  border-style: dashed;
  padding: 18px;
  overflow: hidden;
}
.source > * {
  pointer-events: none;
  max-width: 100%;
}
.source b {
  color: var(--text);
  font-size: 15px;
}
.source:hover {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}
.source .wb-icon,
.replace {
  color: var(--accent);
}
.ready .source {
  flex-direction: row;
  gap: 9px;
  padding: 10px 12px;
  border-style: solid;
  justify-content: flex-start;
  white-space: nowrap;
}
.ready b {
  font-size: 13px;
}
.ready small {
  margin-left: auto;
}
p {
  margin: 0;
  text-align: center;
}
.btn,
label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.stage {
  display: grid;
  place-items: center;
  min-height: 200px;
  flex: 1;
  container-type: size;
  border-radius: 12px;
  background: var(--soft);
  overflow: hidden;
}
.view {
  position: relative;
  max-height: 100%;
  max-width: 100%;
  background: repeating-conic-gradient(#d4d9e2 0 25%, #fff 0 50%) 0/18px 18px;
}
canvas,
.scrub {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.scrub {
  opacity: 0;
  margin: 0;
  cursor: ew-resize;
}
.view:focus-within {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
i {
  position: absolute;
  top: 0;
  bottom: 0;
  background: #fff;
  width: 2px;
  box-shadow: 0 0 5px #22386260;
}
i > span {
  display: grid;
  position: absolute;
  top: 50%;
  place-items: center;
  transform: translate(-50%, -50%);
  background: white;
  color: #3156b9;
  border-radius: 50%;
  height: 35px;
  width: 35px;
  box-shadow: 0 3px 14px #12345a40;
}
.details {
  font-variant-numeric: tabular-nums;
  font-size: 12px;
}
@media (max-width: 1030px) {
  .replace {
    display: none;
  }
}
</style>
