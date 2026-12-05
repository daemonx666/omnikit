<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const EXTS = ["pdf", "jpg", "jpeg", "png", "webp", "bmp", "tif", "tiff"];
const name = usePersisted("office.invoice-layout", "name", "invoices-print.pdf");
const perPage = usePersisted<2 | 4>("office.invoice-layout", "perPage", 2);
const orientation = usePersisted<"portrait" | "landscape">("office.invoice-layout", "orientation", "portrait");
const cutLines = usePersisted("office.invoice-layout", "cutLines", true);
const rotate = usePersisted("office.invoice-layout", "rotate", true);
const allPages = usePersisted("office.invoice-layout", "allPages", false);
const margin = usePersisted("office.invoice-layout", "margin", 4);
const password = ref("");

const marginOk = computed(() => Number.isFinite(margin.value) && margin.value >= 0 && margin.value <= 40);
const options = computed(() => ({
  name: name.value.trim() || "invoices-print.pdf",
  perPage: perPage.value,
  orientation: orientation.value,
  cutLines: cutLines.value,
  rotate: rotate.value,
  allPages: allPages.value,
  margin: Number(margin.value) || 0,
  password: password.value,
}));

/** Grid for the small preview: columns × rows, as the Go side lays it out. */
const grid = computed(() => {
  const land = orientation.value === "landscape";
  if (perPage.value === 4) return { cols: 2, rows: 2 };
  return land ? { cols: 2, rows: 1 } : { cols: 1, rows: 2 };
});
const cells = computed(() => Array.from({ length: grid.value.cols * grid.value.rows }, (_, i) => i + 1));
const isPw = (e?: string) => !!e && /PASSWORD_(REQUIRED|WRONG)/.test(e);
</script>

<template>
  <FileBatch
    tool-id="office.invoice-layout"
    mode="combine"
    :exts="EXTS"
    reorder
    :options="options"
    :can-start="marginOk"
    :start-label="t('start')"
    :drop-hint="t('dropHint')"
  >
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && isPw(item.error)" class="fb-detail danger">{{ t("pwNeeded") }}</div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("perPage") }}</span>
        <div class="seg" role="group">
          <button :class="{ on: perPage === 2 }" @click="perPage = 2">2</button>
          <button :class="{ on: perPage === 4 }" @click="perPage = 4">4</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("sheet") }}</span>
        <div class="seg" role="group">
          <button :class="{ on: orientation === 'portrait' }" @click="orientation = 'portrait'">{{ t("portrait") }}</button>
          <button :class="{ on: orientation === 'landscape' }" @click="orientation = 'landscape'">{{ t("landscape") }}</button>
        </div>
      </div>
      <div class="field preview-field">
        <span class="label">{{ t("preview") }}</span>
        <div
          class="sheet"
          :class="orientation"
          :style="{ gridTemplateColumns: `repeat(${grid.cols}, 1fr)`, gridTemplateRows: `repeat(${grid.rows}, 1fr)` }"
          aria-hidden="true"
        >
          <span v-for="n in cells" :key="n" class="cell" :class="{ cut: cutLines }">{{ n }}</span>
        </div>
      </div>
      <div class="field">
        <label class="check"><input v-model="cutLines" type="checkbox" /> {{ t("cutLines") }}</label>
        <label class="check"><input v-model="rotate" type="checkbox" /> {{ t("rotate") }}</label>
        <label class="check"><input v-model="allPages" type="checkbox" /> {{ t("allPages") }}</label>
      </div>
      <div class="field">
        <label for="iv-margin">{{ t("margin") }}</label>
        <input id="iv-margin" v-model.number="margin" type="number" min="0" max="40" step="1" />
      </div>
      <div class="field">
        <label for="iv-name">{{ t("name") }}</label>
        <input id="iv-name" v-model="name" type="text" :placeholder="t('namePh')" />
      </div>
      <div class="field">
        <label for="iv-pw">{{ t("password") }}</label>
        <input id="iv-pw" v-model="password" type="password" autocomplete="off" />
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.preview-field .sheet {
  display: grid;
  gap: 0;
  background: var(--panel);
  border: 1px solid var(--line);
  box-shadow: 0 1px 3px color-mix(in srgb, var(--text) 12%, transparent);
  margin: 2px 0;
}
.sheet.portrait {
  width: 60px;
  height: 85px;
}
.sheet.landscape {
  width: 85px;
  height: 60px;
}
.cell {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  color: var(--muted);
  background: var(--soft);
  margin: 3px;
}
.cell.cut {
  margin: 0;
  border: 1px dashed var(--muted);
  background: transparent;
}
.check {
  align-items: flex-start;
  margin-bottom: 4px;
}
.check input {
  margin-top: 3px;
}
</style>
