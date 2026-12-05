<script setup lang="ts">
import { computed } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.watermark-text";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const GRID = ["tl", "tc", "tr", "ml", "mc", "mr", "bl", "bc", "br"] as const;
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  text: "",
  sizePct: 4,
  color: "#ffffff",
  opacity: 50,
  position: "br" as string,
  angle: -30,
  shadow: true,
});
const text = computed(() => o.value.text.trim());
const options = computed(() => ({
  text: o.value.text,
  sizePct: o.value.sizePct,
  color: o.value.color,
  opacity: o.value.opacity,
  position: o.value.position,
  angle: o.value.angle,
  shadow: o.value.shadow,
}));
const latin = (x: BatchItem) => (x.result?.data as { latinOnly?: boolean } | undefined)?.latinOnly === true;
</script>

<template>
  <FileBatch :tool-id="ID" :exts="EXTS" :options="options" thumbs :can-start="text.length > 0" :start-label="t('start')">
    <template #row="{ item }">
      <div v-if="item.status === 'done' && latin(item)" class="fb-detail danger">{{ t("latinOnly") }}</div>
    </template>
    <template #options>
      <div class="field">
        <label for="wm-t">{{ t("text") }}</label>
        <textarea id="wm-t" v-model="o.text" class="input" rows="2" :placeholder="t('textPh')" />
        <p v-if="!text" class="hint danger">{{ t("empty") }}</p>
      </div>
      <div class="field">
        <label for="wm-s">{{ t("size", { n: o.sizePct }) }}</label>
        <input id="wm-s" v-model.number="o.sizePct" type="range" min="1" max="20" step="0.5" />
      </div>
      <div class="two">
        <div class="field">
          <label for="wm-c">{{ t("color") }}</label>
          <input id="wm-c" v-model="o.color" type="color" class="color" />
        </div>
        <div class="field grow">
          <label for="wm-o">{{ t("opacity", { n: o.opacity }) }}</label>
          <input id="wm-o" v-model.number="o.opacity" type="range" min="5" max="100" step="5" />
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("position") }}</span>
        <div class="grid" role="group" :aria-label="t('position')">
          <button
            v-for="g in GRID"
            :key="g"
            type="button"
            class="cell"
            :class="{ on: o.position === g }"
            :title="t(`pos_${g}`)"
            :aria-label="t(`pos_${g}`)"
            @click="o.position = g"
          />
        </div>
        <button type="button" class="btn" :class="{ primary: o.position === 'tile' }" @click="o.position = o.position === 'tile' ? 'br' : 'tile'">
          {{ t("tile") }}
        </button>
      </div>
      <div v-if="o.position === 'tile'" class="field">
        <label for="wm-a">{{ t("angle", { n: o.angle }) }}</label>
        <input id="wm-a" v-model.number="o.angle" type="range" min="-60" max="60" step="5" />
      </div>
      <div class="field">
        <label class="check"><input v-model="o.shadow" type="checkbox" /> {{ t("shadow") }}</label>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
input[type="range"] {
  width: 100%;
  accent-color: var(--accent);
}
textarea {
  resize: vertical;
  width: 100%;
}
.two {
  display: flex;
  gap: 12px;
}
.grow {
  flex: 1;
  min-width: 0;
}
input.color {
  width: 56px;
  height: 28px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
.grid {
  display: grid;
  grid-template-columns: repeat(3, 28px);
  gap: 4px;
  margin-bottom: 6px;
}
.cell {
  width: 28px;
  height: 20px;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--panel);
  padding: 0;
}
.cell:hover {
  border-color: var(--accent);
}
.cell.on {
  background: var(--accent);
  border-color: var(--accent);
}
</style>
