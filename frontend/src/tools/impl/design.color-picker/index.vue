<script setup lang="ts">
import { Events } from "@wailsio/runtime";
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { isInApp } from "../../../stores/settings";
import * as Svc from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/capturetools/service";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";
import { cleanHistory, contrastRows, describe, readableOn, type ColorEntry } from "./picker";

const { t } = useToolI18n(messages);
const inApp = isInApp();

const history = ref<ColorEntry[]>([]);
const selected = ref<string>(""); // the shown color; "" = newest
const picking = ref(false);
const status = ref("");
const statusKind = ref<"ok" | "danger" | "">("");
const confirmClear = ref(false);

const current = computed(() => selected.value || history.value[0]?.hex || "");
const info = computed(() => describe(current.value));
const rows = computed(() => contrastRows(current.value));
const textOn = computed(() => readableOn(current.value));
const fields = computed(() => {
  const d = info.value;
  return d
    ? [
        { key: "hex", value: d.hex },
        { key: "rgb", value: d.rgb },
        { key: "hsl", value: d.hsl },
        { key: "oklch", value: d.oklch },
      ] as const
    : [];
});

async function reload() {
  if (!inApp) return;
  try {
    history.value = cleanHistory(await Svc.ColorPickerHistory());
  } catch {
    history.value = [];
  }
}
async function pick() {
  if (picking.value || !inApp) return;
  picking.value = true;
  status.value = t("picking");
  statusKind.value = "";
  try {
    const res = await Svc.ColorPickerPick();
    await reload();
    if (res.status === "ok") {
      selected.value = "";
      status.value = "";
    } else if (res.status === "cancelled") status.value = t("cancelled");
    else if (res.status === "busy") {
      status.value = t("busy");
      statusKind.value = "danger";
    } else {
      status.value = t("failed", { msg: res.error ?? "" });
      statusKind.value = "danger";
    }
  } catch (e) {
    status.value = t("failed", { msg: e instanceof Error ? e.message : String(e) });
    statusKind.value = "danger";
  } finally {
    picking.value = false;
  }
}
async function clear() {
  confirmClear.value = false;
  try {
    await Svc.ColorPickerClear();
  } catch {
    /* ignore */
  }
  selected.value = "";
  await reload();
}

let off = () => {};
onMounted(() => {
  void reload();
  // A pick by global shortcut: show it.
  if (inApp) {
    off = Events.On("colorpicker:changed", () => {
      selected.value = "";
      void reload();
    });
  }
});
onBeforeUnmount(() => off());

const hintParts = computed(() => t("shortcutHint", { link: "\u0000" }).split("\u0000"));
</script>

<template>
  <div class="tool-page cp">
    <div class="pane top">
      <button class="btn primary big" :disabled="!inApp || picking" @click="pick">{{ picking ? t("picking") : t("pick") }}</button>
      <span v-if="status" :class="statusKind">{{ status }}</span>
      <span v-else-if="!inApp" class="muted">{{ t("desktopOnly") }}</span>
      <span v-else class="muted">{{ t("pickHint") }}</span>
    </div>

    <div class="body">
      <div class="pane main">
        <template v-if="info">
          <div class="swatch" :style="{ background: current, color: textOn }">
            <span class="sw-hex">{{ info.hex }}</span>
            <span class="sw-label">{{ t("current") }}</span>
          </div>
          <div class="fields">
            <div v-for="f in fields" :key="f.key" class="row">
              <span class="k muted">{{ t(f.key) }}</span>
              <code class="v">{{ f.value }}</code>
              <CopyButton :text="f.value" />
            </div>
          </div>
          <div class="contrast">
            <div class="pane-head">{{ t("contrast") }}</div>
            <div v-for="r in rows" :key="r.against" class="crow">
              <span class="chip" :style="{ background: r.against, color: current }">Aa</span>
              <span>{{ r.against === "#FFFFFF" ? t("onWhite") : t("onBlack") }}</span>
              <span class="spacer" />
              <b class="mono">{{ r.ratio }}:1</b>
              <span class="lvl" :class="{ ok: r.level, bad: !r.level }">{{ r.level || t("fails") }}</span>
              <span v-if="r.large && !r.level" class="muted small">{{ t("large") }} AA</span>
            </div>
          </div>
        </template>
        <div v-else class="empty">
          <b>{{ t("none") }}</b>
          <p>{{ t("noneBody") }}</p>
        </div>
        <p class="muted small hint">
          {{ hintParts[0] }}<RouterLink to="/settings/shortcuts">{{ t("shortcutLink") }}</RouterLink>{{ hintParts[1] }}
        </p>
      </div>

      <div class="pane hist">
        <div class="pane-head">
          {{ t("history") }}
          <span class="spacer" />
          <template v-if="history.length">
            <button v-if="!confirmClear" class="btn" @click="confirmClear = true">{{ t("clear") }}</button>
            <template v-else>
              <span class="muted small">{{ t("clearConfirm") }}</span>
              <button class="btn" @click="clear">{{ t("clear") }}</button>
            </template>
          </template>
        </div>
        <div class="grid">
          <p v-if="!history.length" class="muted small">{{ t("historyEmpty") }}</p>
          <button
            v-for="h in history"
            :key="h.hex"
            class="cell"
            :class="{ on: h.hex === current }"
            :aria-label="t('swatchAria', { hex: h.hex })"
            :title="h.hex"
            @click="selected = h.hex"
          >
            <span class="dot" :style="{ background: h.hex }" />
            <code>{{ h.hex }}</code>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.tool-page {
  gap: 10px;
}
.top {
  flex: none;
  flex-direction: row;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 14px;
}
.big {
  font-size: 15px;
  padding: 9px 26px;
}
.body {
  flex: 1;
  min-height: 0;
  display: flex;
  gap: 10px;
}
.main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  overflow: auto;
}
.swatch {
  flex: none;
  height: 120px;
  border-radius: 10px;
  border: 1px solid var(--line);
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
}
.sw-hex {
  font: 600 26px var(--mono);
}
.sw-label {
  font-size: 12px;
  opacity: 0.8;
}
.fields {
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.k {
  width: 52px;
  font-size: 12px;
}
.v {
  flex: 1;
  min-width: 0;
  font: 13px var(--mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.contrast {
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.crow {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}
.chip {
  width: 34px;
  height: 24px;
  border-radius: 5px;
  border: 1px solid var(--line);
  display: grid;
  place-items: center;
  font-weight: 700;
  font-size: 13px;
}
.lvl {
  min-width: 44px;
  text-align: center;
  font-size: 11px;
  font-weight: 600;
  border-radius: 4px;
  padding: 1px 6px;
}
.lvl.ok {
  color: var(--ok);
  background: var(--soft);
}
.lvl.bad {
  color: var(--danger);
  background: var(--soft);
}
.small {
  font-size: 12px;
}
.hint {
  margin: auto 0 0;
}
.empty {
  margin: auto;
  text-align: center;
  color: var(--muted);
  max-width: 340px;
}
.empty b {
  color: var(--text);
}
.hist {
  width: 250px;
  flex: none;
  display: flex;
  flex-direction: column;
  padding: 0;
  min-height: 0;
}
.hist .pane-head {
  padding: 8px 10px;
  display: flex;
  align-items: center;
  gap: 8px;
}
.grid {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 8px 8px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
  align-content: start;
}
.grid .small {
  grid-column: 1 / -1;
}
.cell {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 6px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  color: inherit;
  cursor: pointer;
}
.cell.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.dot {
  width: 16px;
  height: 16px;
  border-radius: 4px;
  border: 1px solid var(--line);
  flex: none;
}
.cell code {
  font: 11px var(--mono);
}
</style>
