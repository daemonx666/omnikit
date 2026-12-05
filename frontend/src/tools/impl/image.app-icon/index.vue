<script setup lang="ts">
import { computed } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const ID = "image.app-icon";
const EXTS = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif"];
const TARGETS = ["icns", "ico", "apple", "android", "favicon"] as const;
const { t } = useToolI18n(messages);

const o = usePersisted(ID, "opts", {
  targets: [...TARGETS] as string[],
  padding: 0,
  fillBg: false,
  background: "#ffffff",
  rounded: false,
  radius: 22,
});
const options = computed(() => ({
  targets: TARGETS.filter((x) => o.value.targets.includes(x)),
  padding: o.value.padding,
  background: o.value.fillBg ? o.value.background : "",
  cornerRadius: o.value.rounded ? o.value.radius : 0,
}));
function toggle(k: string, on: boolean) {
  o.value.targets = on ? [...new Set([...o.value.targets, k])] : o.value.targets.filter((x) => x !== k);
}
const data = (x: BatchItem) => (x.result?.data ?? {}) as { small?: boolean; notSquare?: boolean };
</script>

<template>
  <FileBatch
    :tool-id="ID"
    :exts="EXTS"
    :options="options"
    :max-files="1"
    thumbs
    :can-start="options.targets.length > 0"
    :drop-hint="t('dropHint')"
    :start-label="t('start')"
  >
    <template #row="{ item }">
      <div v-if="item.status === 'done' && (data(item).small || data(item).notSquare)" class="fb-detail danger">
        <div v-if="data(item).small">{{ t("small") }}</div>
        <div v-if="data(item).notSquare">{{ t("notSquare") }}</div>
      </div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("targets") }}</span>
        <label v-for="k in TARGETS" :key="k" class="check">
          <input type="checkbox" :checked="o.targets.includes(k)" @change="toggle(k, ($event.target as HTMLInputElement).checked)" />
          {{ t(`t_${k}`) }}
        </label>
        <p v-if="!options.targets.length" class="hint danger">{{ t("needTarget") }}</p>
      </div>
      <div class="field">
        <label for="ai-p">{{ t("padding", { n: o.padding }) }}</label>
        <input id="ai-p" v-model.number="o.padding" type="range" min="0" max="30" />
      </div>
      <div class="field">
        <label class="check">
          <input v-model="o.fillBg" type="checkbox" /> {{ t("fillBg") }}
          <input v-if="o.fillBg" v-model="o.background" type="color" class="color" />
        </label>
      </div>
      <div class="field">
        <label class="check"><input v-model="o.rounded" type="checkbox" /> {{ t("rounded") }}</label>
        <template v-if="o.rounded">
          <label for="ai-r">{{ t("radius", { n: o.radius }) }}</label>
          <input id="ai-r" v-model.number="o.radius" type="range" min="5" max="50" />
        </template>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.field .check {
  margin-bottom: 2px;
}
input[type="range"] {
  width: 100%;
  accent-color: var(--accent);
}
input.color {
  width: 40px;
  height: 22px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
}
</style>
