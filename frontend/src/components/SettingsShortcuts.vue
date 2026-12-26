<script setup lang="ts">
// Settings → Shortcuts & background: keep-running and launch-at-login switches, global shortcut recorders.
import { computed, ref, watch } from "vue";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { isInApp, settings } from "../stores/settings";
import {
  SHORTCUT_ACTIONS,
  acceleratorFromEvent,
  formatAccelerator,
  shortcutFeedbackText,
  useShortcutBindings,
  type ShortcutAction,
} from "../tools/toolkit/desktop";

const { t, locale } = useI18n();
const shortcuts = useShortcutBindings();
// Launch at login starts menu-bar only, so it goes off with keep running (settings.Normalize does the same).
watch(
  () => settings.keepRunning,
  (on) => {
    if (!on) settings.launchAtLogin = false;
  },
);
const SUGGESTED: Record<ShortcutAction, string> = {
  palette: "Alt+Space",
  screenshot: "Alt+Shift+S",
  "color-picker": "Alt+Shift+C",
  "clipboard-history": "Alt+Shift+V",
  "selection-translate": "Alt+Shift+T",
  "ask-screen": "Alt+Shift+Q",
  "capture-inbox": "Alt+Shift+N",
  monitor: "Alt+Shift+M",
  workflows: "Alt+Shift+W",
  today: "Alt+Shift+H",
};
const recording = ref<ShortcutAction | null>(null);
const hint = ref<{ action: ShortcutAction; key: MessageKey; other?: string } | null>(null);
const label = (a: string) => (SHORTCUT_ACTIONS as readonly string[]).includes(a)
  ? t(`settings.sc.${a}` as MessageKey)
  : a.startsWith("tool:") ? (locale.value === "en" ? "Tool: " : "工具：") + a.slice(5)
  : a.startsWith("flow:") ? (locale.value === "en" ? "Workflow: " : "工作流：") + a.slice(5)
  : a;
const value = (a: ShortcutAction) => settings.shortcuts?.[a] ?? "";

function assign(a: ShortcutAction, acc: string) {
  hint.value = null;
  const conflict = shortcuts.setShortcut(a, acc);
  if (conflict) {
    hint.value = { action: a, key: "settings.scConflict", other: label(conflict) };
    return false;
  }
  return true;
}
function retry(a: ShortcutAction) {
  const value = shortcuts.statusFor(a)?.retry;
  if (value !== undefined) assign(a, value);
}

function onKey(a: ShortcutAction, e: KeyboardEvent) {
  if (e.key === "Tab") return;
  e.preventDefault();
  e.stopPropagation();
  hint.value = null;
  if (e.key === "Escape") {
    (e.target as HTMLElement).blur();
    return;
  }
  if ((e.key === "Backspace" || e.key === "Delete") && !e.metaKey && !e.ctrlKey && !e.altKey) {
    assign(a, "");
    (e.target as HTMLElement).blur();
    return;
  }
  const acc = acceleratorFromEvent(e);
  if (acc === "") return; // modifier only: keep waiting
  if (acc === null) {
    hint.value = { action: a, key: "settings.scNeedModifier" };
    return;
  }
  if (assign(a, acc)) (e.target as HTMLElement).blur();
}

const rows = computed(() =>
  SHORTCUT_ACTIONS.map((a) => {
    const state = shortcuts.statusFor(a);
    const acc = value(a);
    const busy = state?.kind === "pending" || state?.kind === "restoring";
    const note = hint.value?.action === a
      ? t(hint.value.key, { other: hint.value.other ?? "" })
      : shortcutFeedbackText(state, locale.value !== "en", !!acc);
    const tone = hint.value?.action === a || state?.kind === "failed" || state?.kind === "unknown"
      ? "danger" : state?.kind === "active" ? "ok" : "muted";
    return { a, acc, note, tone, busy, retry: state?.retry, available: state?.reason !== "unavailable" };
  }),
);
</script>

<template>
  <p v-if="!isInApp()" class="muted">{{ t("settings.notInApp") }}</p>
  <label class="check">
    <input v-model="settings.keepRunning" type="checkbox" />
    <span>
      <b>{{ t("settings.keepRunning") }}</b>
      <small class="muted">{{ t("settings.keepRunningHint") }}</small>
    </span>
  </label>
  <label class="check sub" :class="{ off: !settings.keepRunning }">
    <input v-model="settings.launchAtLogin" type="checkbox" :disabled="!settings.keepRunning || !isInApp()" />
    <span>
      <b>{{ t("settings.launchAtLogin") }}</b>
      <small class="muted">{{ t(settings.keepRunning ? "settings.launchAtLoginHint" : "settings.launchAtLoginNeedsKeep") }}</small>
    </span>
  </label>
  <div class="field">
    <span>{{ t("settings.globalShortcuts") }}</span>
    <small class="muted">{{ t("settings.globalShortcutsHint") }}</small>
    <div v-for="r in rows" :key="r.a" class="sc">
      <span class="sc-name">{{ label(r.a) }}</span>
      <input
        class="sc-key mono"
        readonly
        :disabled="r.busy"
        :class="{ rec: recording === r.a }"
        :value="recording === r.a ? t('settings.scRecord') : r.acc ? formatAccelerator(r.acc) : ''"
        :placeholder="t('settings.scNone')"
        :aria-label="label(r.a)"
        @focus="recording = r.a"
        @blur="recording = recording === r.a ? null : recording"
        @keydown="onKey(r.a, $event)"
      />
      <button v-if="r.acc" class="icon-btn" :disabled="r.busy" @click="assign(r.a, '')">{{ t("settings.scClear") }}</button>
      <button v-else class="icon-btn" :disabled="!r.available || r.busy" @click="assign(r.a, SUGGESTED[r.a])">
        {{ t("settings.scSuggest", { key: formatAccelerator(SUGGESTED[r.a]) }) }}
      </button>
      <small v-if="r.note" class="sc-note" :class="r.tone" role="status">{{ r.note }}</small>
      <button v-if="r.retry !== undefined && !r.busy" class="icon-btn sc-retry" @click="retry(r.a)">
        {{ locale === "en" ? "Retry" : "重试" }}
      </button>
    </div>
  </div>
</template>

<style scoped>
/* Same switch layout as the other settings tabs: title above its description. */
.check {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  margin-bottom: 12px;
}
.check span {
  display: flex;
  flex-direction: column;
}
.check.sub {
  margin-left: 24px;
}
.check.off {
  opacity: 0.55;
}
.sc {
  display: grid;
  grid-template-columns: 140px 170px auto;
  align-items: center;
  gap: 4px 10px;
}
.sc-name {
  font-weight: 500;
}
.sc-key {
  text-align: center;
  cursor: pointer;
  caret-color: transparent;
}
.sc-key.rec {
  border-color: var(--accent);
  color: var(--muted);
}
.sc .icon-btn {
  justify-self: start;
}
.sc-note {
  grid-column: 2 / -1;
}
.sc-retry {
  grid-column: 2 / -1;
}
.ok {
  color: var(--ok, #2f9e44);
}
</style>
