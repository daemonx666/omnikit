<script setup lang="ts">
// Settings → Shortcuts & background: keep-running and launch-at-login switches, global shortcut recorders.
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n, type MessageKey } from "../i18n/i18n";
import { isInApp, settings } from "../stores/settings";
import {
  SHORTCUT_ACTIONS,
  acceleratorFromEvent,
  formatAccelerator,
  onShortcutStatus,
  shortcutStatus,
  type ShortcutAction,
  type ShortcutStatus,
} from "../tools/toolkit/desktop";

const { t } = useI18n();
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
const status = ref<Record<string, ShortcutStatus>>({});
const recording = ref<ShortcutAction | null>(null);
const hint = ref<{ action: ShortcutAction; key: MessageKey; other?: string } | null>(null);
const label = (a: string) => t(`settings.sc.${a}` as MessageKey);
const value = (a: ShortcutAction) => settings.shortcuts?.[a] ?? "";

const set = (list: ShortcutStatus[]) => (status.value = Object.fromEntries(list.map((s) => [s.action, s])));
let off = () => {};
onMounted(async () => {
  off = onShortcutStatus(set);
  set(await shortcutStatus());
});
onUnmounted(() => off());

function assign(a: ShortcutAction, acc: string) {
  settings.shortcuts = { ...(settings.shortcuts ?? {}), [a]: acc };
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
  const other = SHORTCUT_ACTIONS.find((x) => x !== a && value(x) === acc);
  if (other) {
    hint.value = { action: a, key: "settings.scConflict", other: label(other) };
    return;
  }
  assign(a, acc);
  (e.target as HTMLElement).blur();
}

const rows = computed(() =>
  SHORTCUT_ACTIONS.map((a) => {
    const st = status.value[a];
    const acc = value(a);
    let note = "";
    let tone = "muted";
    if (hint.value?.action === a) {
      note = t(hint.value.key, { other: hint.value.other ?? "" });
      tone = "danger";
    } else if (st && !st.available) note = t("settings.scUnavailable");
    else if (acc && st?.error) {
      note = t("settings.scFailed", { error: st.error });
      tone = "danger";
    } else if (acc && st?.registered) {
      note = t("settings.scActive");
      tone = "ok";
    }
    return { a, acc, note, tone, available: !st || st.available };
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
        :class="{ rec: recording === r.a }"
        :value="recording === r.a ? t('settings.scRecord') : r.acc ? formatAccelerator(r.acc) : ''"
        :placeholder="t('settings.scNone')"
        :aria-label="label(r.a)"
        @focus="recording = r.a"
        @blur="recording = recording === r.a ? null : recording"
        @keydown="onKey(r.a, $event)"
      />
      <button v-if="r.acc" class="icon-btn" @click="assign(r.a, '')">{{ t("settings.scClear") }}</button>
      <button v-else class="icon-btn" :disabled="!r.available" @click="assign(r.a, SUGGESTED[r.a])">
        {{ t("settings.scSuggest", { key: formatAccelerator(SUGGESTED[r.a]) }) }}
      </button>
      <small v-if="r.note" class="sc-note" :class="r.tone">{{ r.note }}</small>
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
.ok {
  color: var(--ok, #2f9e44);
}
</style>
