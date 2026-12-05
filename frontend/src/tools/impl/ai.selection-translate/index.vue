<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import AiOutput from "../../toolkit/AiOutput.vue";
import AiSetup from "../../toolkit/AiSetup.vue";
import { aiConfigured, effectiveModel, useAiRun } from "../../toolkit/ai";
import { formatAccelerator } from "../../toolkit/accelerator";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { settings } from "../../../stores/settings";
import * as api from "./api";
import { LANGS, MAX_CHARS, TOOL_ID, buildTranslateRequest, clampText, defaultTarget } from "./logic";
import messages from "./messages";

const { t } = useToolI18n(messages);
const opts = usePersisted(TOOL_ID, "opts", { target: "auto" as string });
const run = useAiRun();

const info = ref<api.SelectionInfo>(api.NO_INFO);
const isMac = computed(() => info.value.platform === "darwin");
const accel = computed(() => settings.shortcuts?.["selection-translate"] ?? "");
const model = computed(() => effectiveModel(TOOL_ID)?.label ?? "");

const input = ref("");
const target = computed(() => defaultTarget(input.value, opts.value.target));
const cut = computed(() => clampText(input.value).truncated);

async function refresh() {
  info.value = await api.info().catch(() => api.NO_INFO);
}
async function translate() {
  if (!input.value.trim()) return;
  await run.run(buildTranslateRequest(input.value, target.value));
}
function clear() {
  run.stop();
  input.value = "";
  run.text.value = "";
  run.error.value = null;
}

// The permission is granted in System Settings: check again whenever the window gets focus back.
onMounted(() => {
  void refresh();
  window.addEventListener("focus", refresh);
});
onUnmounted(() => window.removeEventListener("focus", refresh));
</script>

<template>
  <div class="tool-page scroll st">
    <p class="muted intro">{{ t("intro") }}</p>

    <div class="st-grid">
      <section class="pane st-card">
        <h3>{{ t("shortcut") }}</h3>
        <p>
          <kbd v-if="accel" class="st-kbd">{{ formatAccelerator(accel) }}</kbd>
          <span v-else class="muted">{{ t("shortcutNone") }}</span>
        </p>
        <RouterLink to="/settings/shortcuts" class="btn">{{ accel ? t("shortcutChange") : t("shortcutSetAction") }}</RouterLink>
      </section>

      <section class="pane st-card">
        <h3>{{ t("permission") }}</h3>
        <template v-if="isMac">
          <p v-if="info.trusted" class="ok">{{ t("permGranted") }}</p>
          <p v-else class="danger">{{ t("permMissing") }}</p>
          <p class="muted st-small">{{ t("permWhy") }}</p>
          <div class="opts-row">
            <button v-if="!info.trusted" class="btn primary" @click="api.openAccessibilitySettings()">{{ t("grant") }}</button>
            <button class="btn" @click="refresh">{{ t("permCheck") }}</button>
          </div>
        </template>
        <p v-else class="muted">{{ t("permNone") }}</p>
      </section>

      <section class="pane st-card">
        <h3>{{ t("modelTitle") }}</h3>
        <label class="field">
          <span>{{ t("target") }}</span>
          <select v-model="opts.target">
            <option value="auto">{{ t("targetAuto") }}</option>
            <option v-for="l in LANGS" :key="l.code" :value="l.code">{{ l.label }}</option>
          </select>
        </label>
        <AiModelPicker :tool-id="TOOL_ID" />
      </section>
    </div>

    <section class="pane st-how">
      <h3>{{ t("howTitle") }}</h3>
      <p class="muted">{{ isMac ? t("howMac") : t("howWin") }}</p>
      <p class="muted">{{ t("howClipboardHistory") }}</p>
    </section>

    <AiSetup v-if="!aiConfigured" />
    <section v-else class="pane st-test">
      <h3>{{ t("testTitle") }}</h3>
      <p class="muted st-small">{{ t("testHint") }}</p>
      <textarea v-model="input" class="st-input" :placeholder="t('testPlaceholder')" spellcheck="false" />
      <div class="opts-row">
        <button class="btn primary" :disabled="!input.trim() || run.running.value" @click="translate">{{ t("translate") }}</button>
        <button class="btn" :disabled="!input && !run.text.value" @click="clear">{{ t("clear") }}</button>
        <small class="muted">{{ t("willSend", { model }) }}</small>
        <small v-if="cut" class="muted">{{ t("sourceCut", { n: MAX_CHARS }) }}</small>
      </div>
      <AiOutput
        class="st-out"
        :text="run.text.value"
        :running="run.running.value"
        :error="run.error.value"
        :usage="run.usage.value"
        :markdown="false"
        :placeholder="t('outputPlaceholder')"
        @stop="run.stop()"
        @regenerate="translate"
      />
    </section>
  </div>
</template>

<style scoped>
.st {
  gap: 12px;
  padding: 14px;
}
.intro {
  margin: 0;
  max-width: 820px;
}
.st-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.st-card,
.st-how,
.st-test {
  padding: 12px 14px;
  gap: 8px;
}
h3 {
  margin: 0;
  font-size: 13px;
}
p {
  margin: 0;
}
.st-small {
  font-size: 12px;
  line-height: 1.5;
}
.st-kbd {
  font: 15px var(--mono);
  padding: 2px 8px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--soft);
}
.st-input {
  min-height: 90px;
  resize: vertical;
}
.st-out {
  min-height: 130px;
}
</style>
