<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import { buildSvg, resolveColor, searchIcons, svgDataUrl, type IconNodes, type IconTags } from "./icons";

const ID = "design.icon-library";
const { t } = useToolI18n(messages);

const size = usePersisted(ID, "size", 48);
const strokeWidth = usePersisted(ID, "stroke", 2);
const useColor = usePersisted(ID, "useColor", false);
const color = usePersisted(ID, "color", "#2f6bff");
const scale = usePersisted<1 | 2 | 4>(ID, "scale", 2);

const query = ref("");
const names = ref<string[]>([]);
const nodes = ref<IconNodes>({});
const tags = ref<IconTags>({});
const loading = ref(true);
const failed = ref(false);
const selected = ref("");
const note = ref("");

onMounted(async () => {
  try {
    const [n, g] = await Promise.all([import("lucide-static/icon-nodes.json"), import("lucide-static/tags.json")]);
    nodes.value = (n.default ?? n) as unknown as IconNodes;
    tags.value = (g.default ?? g) as unknown as IconTags;
    names.value = Object.keys(nodes.value).sort();
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
  if (scroller.value) {
    ro = new ResizeObserver(measure);
    ro.observe(scroller.value);
    measure();
  }
});

const results = computed(() => searchIcons(names.value, tags.value, query.value));

// ---- virtual grid ----
const CELL_W = 88;
const CELL_H = 84;
const scroller = ref<HTMLElement | null>(null);
const width = ref(700);
const height = ref(420);
const top = ref(0);
let ro: ResizeObserver | undefined;
function measure() {
  if (!scroller.value) return;
  width.value = scroller.value.clientWidth;
  height.value = scroller.value.clientHeight;
}
const cols = computed(() => Math.max(1, Math.floor(width.value / CELL_W)));
const totalRows = computed(() => Math.ceil(results.value.length / cols.value));
const firstRow = computed(() => Math.max(0, Math.floor(top.value / CELL_H) - 2));
const visibleRows = computed(() => Math.ceil(height.value / CELL_H) + 5);
const slice = computed(() => results.value.slice(firstRow.value * cols.value, (firstRow.value + visibleRows.value) * cols.value));
function onScroll() {
  top.value = scroller.value?.scrollTop ?? 0;
}
watch(query, () => {
  if (scroller.value) scroller.value.scrollTop = 0;
  top.value = 0;
});
onBeforeUnmount(() => ro?.disconnect());

// ---- svg ----
const cssColor = computed(() => (useColor.value ? color.value : "currentColor"));
const gridSvg = (name: string) =>
  nodes.value[name] ? buildSvg(nodes.value[name], { size: 28, strokeWidth: strokeWidth.value, color: cssColor.value }) : "";
const sel = computed(() => (selected.value ? nodes.value[selected.value] : undefined));
const bigSvg = computed(() => (sel.value ? buildSvg(sel.value, { size: 96, strokeWidth: strokeWidth.value, color: cssColor.value }) : ""));
const fileSvg = computed(() =>
  sel.value ? buildSvg(sel.value, { size: size.value, strokeWidth: strokeWidth.value, color: cssColor.value, standalone: true }) : "",
);
const portableSvg = (px: number) =>
  buildSvg(sel.value!, { size: px, strokeWidth: strokeWidth.value, color: resolveColor(cssColor.value), standalone: true });
const dataUrl = computed(() => (sel.value ? svgDataUrl(portableSvg(size.value)) : ""));
const pngPx = computed(() => Math.round(size.value * scale.value));

async function saveSvgFile() {
  const p = await saveFile(`${selected.value}.svg`, fileSvg.value);
  if (p) note.value = t("saved", { path: p });
}
async function savePngFile() {
  try {
    const px = Math.min(4096, pngPx.value);
    const img = new Image();
    img.src = svgDataUrl(portableSvg(px));
    await img.decode();
    const canvas = document.createElement("canvas");
    canvas.width = px;
    canvas.height = px;
    canvas.getContext("2d")!.drawImage(img, 0, 0, px, px);
    const blob = await new Promise<Blob>((res, rej) => canvas.toBlob((b) => (b ? res(b) : rej(new Error("toBlob"))), "image/png"));
    const p = await saveFile(`${selected.value}-${px}.png`, blob);
    if (p) note.value = t("saved", { path: p });
  } catch (e) {
    note.value = t("saveFailed", { message: e instanceof Error ? e.message : String(e) });
  }
}
watch(selected, () => (note.value = ""));
const clampSize = () => {
  if (!Number.isFinite(size.value)) size.value = 48;
  size.value = Math.min(512, Math.max(8, Math.round(size.value)));
};
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <input v-model="query" type="text" class="q" spellcheck="false" :placeholder="t('search')" />
      <span class="muted">{{ t("size") }}</span>
      <input v-model.number="size" type="number" min="8" max="512" class="num" @change="clampSize" />
      <span class="muted">{{ t("stroke") }} {{ strokeWidth }}</span>
      <input v-model.number="strokeWidth" type="range" min="0.5" max="3" step="0.25" />
      <label class="check"><input v-model="useColor" type="checkbox" /> {{ t("customColor") }}</label>
      <input v-if="useColor" v-model="color" type="color" class="native" :aria-label="t('color')" />
      <span v-else class="muted">{{ t("followText") }}</span>
    </div>
    <div class="body">
      <div class="pane grid-pane">
        <div class="pane-head">
          <span v-if="loading">{{ t("loading") }}</span>
          <span v-else-if="failed" class="danger">{{ t("loadFailed") }}</span>
          <span v-else>{{ query.trim() ? t("countOf", { n: results.length, total: names.length }) : t("count", { n: names.length }) }}</span>
        </div>
        <div ref="scroller" class="scroller" @scroll.passive="onScroll">
          <div v-if="!loading && !results.length && !failed" class="empty muted">{{ t("none") }}</div>
          <div :style="{ height: totalRows * CELL_H + 'px', position: 'relative' }">
            <div
              class="cells"
              :style="{ transform: `translateY(${firstRow * CELL_H}px)`, gridTemplateColumns: `repeat(${cols}, 1fr)` }"
            >
              <button
                v-for="n in slice"
                :key="n"
                class="cell"
                :class="{ on: n === selected }"
                :title="n"
                @click="selected = n"
              >
                <span class="ico" v-html="gridSvg(n)"></span>
                <span class="nm">{{ n }}</span>
              </button>
            </div>
          </div>
        </div>
      </div>
      <div class="pane detail">
        <div v-if="!sel" class="empty muted">{{ t("pick") }}</div>
        <template v-else>
          <div class="big" v-html="bigSvg"></div>
          <div class="name mono selectable">{{ selected }}</div>
          <div class="tags muted">
            <span v-if="(tags[selected] ?? []).length">{{ t("tags") }}: {{ (tags[selected] ?? []).slice(0, 12).join(", ") }}</span>
          </div>
          <div class="btns">
            <CopyButton :text="fileSvg" :label="t('copySvg')" />
            <CopyButton :text="dataUrl" :label="t('copyDataUrl')" />
            <button class="btn" @click="saveSvgFile">{{ t("saveSvg") }}</button>
          </div>
          <div class="opts-row">
            <span class="muted">{{ t("scale") }}</span>
            <div class="seg">
              <button v-for="s in [1, 2, 4] as const" :key="s" :class="{ on: scale === s }" @click="scale = s">{{ s }}x</button>
            </div>
            <button class="btn primary" @click="savePngFile">{{ t("savePng") }}</button>
          </div>
          <span class="hint">{{ t("pixels", { n: pngPx }) }}</span>
          <span v-if="!useColor" class="hint">{{ t("dataUrlNote") }}</span>
          <span v-if="note" class="hint ok">{{ note }}</span>
        </template>
        <p class="hint license">{{ t("license") }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.q {
  width: 300px;
}
.num {
  width: 64px;
}
.native {
  width: 34px;
  height: 26px;
  padding: 1px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
.body {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 270px;
  gap: 12px;
}
.grid-pane {
  overflow: hidden;
}
.scroller {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 4px 6px;
}
.cells {
  display: grid;
  position: absolute;
  left: 0;
  right: 0;
  top: 0;
}
.cell {
  height: 84px;
  border: 1px solid transparent;
  background: none;
  border-radius: 8px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 4px;
  min-width: 0;
  color: var(--text);
}
.cell:hover {
  background: var(--soft);
}
.cell.on {
  background: var(--accent-soft);
  border-color: var(--accent);
}
.ico {
  display: flex;
  height: 28px;
}
.nm {
  font-size: 11px;
  color: var(--muted);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.empty {
  padding: 24px;
  text-align: center;
}
.detail {
  padding: 12px;
  gap: 8px;
  overflow: auto;
}
.big {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 140px;
  border-radius: 8px;
  background-color: var(--soft);
  color: var(--text);
}
.name {
  font-weight: 600;
  overflow-wrap: anywhere;
}
.tags {
  font-size: 12px;
  overflow-wrap: anywhere;
}
.btns {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.license {
  margin-top: auto;
  padding-top: 8px;
}
</style>
