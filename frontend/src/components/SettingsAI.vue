<script setup lang="ts">
// Settings → AI: providers (protocol, base URL, API key, models, proxy), test
// connection and the default model. Keys go straight to Go (secure store) and
// are never read back.
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "../i18n/i18n";
import { isInApp, settings } from "../stores/settings";
import {
  aiErrorText,
  fetchProviderModels,
  modelChoices,
  providerStatus,
  setProviderKey,
  testProvider,
  type AIProvider,
  type ProviderStatus,
  type TestResult,
} from "../tools/toolkit/ai";
import { PRESETS, newProviderId, type Preset } from "./aiPresets";

const { t } = useI18n();
const status = ref<Record<string, ProviderStatus>>({});
const editing = ref<string | null>(null);
const keyInput = ref("");
const busy = ref("");
const message = ref<{ id: string; text: string; ok: boolean } | null>(null);
const fetched = ref<Record<string, string[]>>({});
const modelFilter = ref("");
const manualModel = ref("");
const testModel = ref("");
const test = ref<(TestResult & { id: string }) | null>(null);
const confirmDelete = ref<string | null>(null);
const adding = ref(false);

async function refreshStatus() {
  status.value = Object.fromEntries((await providerStatus()).map((s) => [s.id, s]));
}
onMounted(refreshStatus);

const ms = (p: AIProvider | null | undefined): string[] => p?.models ?? [];
const providers = computed(() => settings.aiProviders ?? []);
const current = computed(() => providers.value.find((p) => p.id === editing.value) ?? null);

function update(id: string, patch: Partial<AIProvider>) {
  settings.aiProviders = providers.value.map((p) => (p.id === id ? { ...p, ...patch } : p));
}

function add(preset: Preset) {
  const id = newProviderId(preset.id, providers.value.map((p) => p.id));
  const p: AIProvider = { id, name: preset.name, protocol: preset.protocol, baseUrl: preset.baseUrl, models: [...preset.models], enabled: true, proxy: "" };
  settings.aiProviders = [...providers.value, p];
  if (!settings.aiDefault?.model && preset.models.length) settings.aiDefault = { provider: id, model: preset.models[0] };
  adding.value = false;
  open(id);
}

function open(id: string) {
  editing.value = editing.value === id ? null : id;
  keyInput.value = "";
  message.value = null;
  test.value = null;
  modelFilter.value = "";
  manualModel.value = "";
  const p = providers.value.find((x) => x.id === id);
  testModel.value = ms(p)[0] ?? "";
}

async function saveKey(id: string, clear = false) {
  busy.value = "key";
  try {
    await setProviderKey(id, clear ? "" : keyInput.value);
    keyInput.value = "";
    message.value = { id, text: t(clear ? "ai.keyCleared" : "ai.keySaved"), ok: true };
    await refreshStatus();
  } catch (e) {
    message.value = { id, text: String(e), ok: false };
  } finally {
    busy.value = "";
  }
}

async function loadModels(id: string) {
  busy.value = "models";
  message.value = null;
  try {
    fetched.value = { ...fetched.value, [id]: await fetchProviderModels(id) };
  } catch (e) {
    message.value = { id, text: aiErrorText(e), ok: false };
  } finally {
    busy.value = "";
  }
}

function toggleModel(p: AIProvider, m: string, on: boolean) {
  const models = on ? [...new Set([...ms(p), m])] : ms(p).filter((x) => x !== m);
  update(p.id, { models });
  if (!testModel.value || !models.includes(testModel.value)) testModel.value = models[0] ?? "";
}
function addManual(p: AIProvider) {
  const m = manualModel.value.trim();
  if (m) toggleModel(p, m, true);
  manualModel.value = "";
}

async function runTest(id: string) {
  if (!testModel.value) return;
  busy.value = "test";
  test.value = null;
  try {
    test.value = { ...(await testProvider(id, testModel.value)), id };
  } finally {
    busy.value = "";
  }
}

async function remove(id: string) {
  await setProviderKey(id, "").catch(() => {});
  settings.aiProviders = providers.value.filter((p) => p.id !== id);
  if (settings.aiDefault?.provider === id) settings.aiDefault = { provider: "", model: "" };
  confirmDelete.value = null;
  editing.value = null;
  await refreshStatus();
}

const defaultValue = computed({
  get: () => (settings.aiDefault?.model ? `${settings.aiDefault.provider}\u0000${settings.aiDefault.model}` : ""),
  set: (v: string) => {
    const [provider = "", model = ""] = v ? v.split("\u0000") : [];
    settings.aiDefault = { provider, model };
  },
});

const listFor = (p: AIProvider) => {
  const all = [...new Set([...ms(p), ...(fetched.value[p.id] ?? [])])];
  const q = modelFilter.value.trim().toLowerCase();
  return q ? all.filter((m) => m.toLowerCase().includes(q)) : all;
};
const keyState = (p: AIProvider) => {
  const s = status.value[p.id];
  if (!s) return "";
  if (s.hasKey) return t("ai.keySet");
  return s.needsKey ? t("ai.keyMissing") : t("ai.keyOptional");
};
const protocolLabel = (p: string) => (p === "anthropic" ? "Anthropic" : p === "gemini" ? "Gemini" : t("ai.openaiCompat"));
const form = reactive({ showProxy: false });
</script>

<template>
  <p v-if="!isInApp()" class="muted">{{ t("settings.notInApp") }}</p>
  <p class="muted">{{ t("ai.intro") }}</p>

  <div class="field">
    <span>{{ t("ai.default") }}</span>
    <select v-model="defaultValue" :disabled="!modelChoices.length">
      <option value="">{{ modelChoices.length ? t("ai.firstAvailable") : t("ai.noModels") }}</option>
      <option v-for="c in modelChoices" :key="c.label" :value="`${c.ref.provider}\u0000${c.ref.model}`">{{ c.label }}</option>
    </select>
    <small class="muted">{{ t("ai.defaultHint") }}</small>
  </div>

  <div class="field">
    <span>{{ t("ai.providers") }}</span>
    <p v-if="!providers.length" class="muted">{{ t("ai.none") }}</p>
    <div v-for="p in providers" :key="p.id" class="prov" :class="{ open: editing === p.id }">
      <div class="prov-head" @click="open(p.id)">
        <input type="checkbox" :checked="p.enabled" :title="t('ai.enabled')" @click.stop @change="update(p.id, { enabled: ($event.target as HTMLInputElement).checked })" />
        <b>{{ p.name }}</b>
        <small class="muted">{{ protocolLabel(p.protocol) }} · {{ t("ai.modelCount", { n: ms(p).length }) }}</small>
        <span class="spacer" />
        <small :class="status[p.id]?.needsKey && !status[p.id]?.hasKey ? 'danger' : 'muted'">{{ keyState(p) }}</small>
        <span class="chev">{{ editing === p.id ? "▾" : "▸" }}</span>
      </div>

      <div v-if="editing === p.id && current" class="prov-body">
        <label class="row"><span>{{ t("ai.name") }}</span><input :value="p.name" @change="update(p.id, { name: ($event.target as HTMLInputElement).value })" /></label>
        <label class="row">
          <span>{{ t("ai.protocol") }}</span>
          <select :value="p.protocol" @change="update(p.id, { protocol: ($event.target as HTMLSelectElement).value })">
            <option value="openai">{{ t("ai.openaiCompat") }}</option>
            <option value="anthropic">Anthropic</option>
            <option value="gemini">Google Gemini</option>
          </select>
        </label>
        <label class="row">
          <span>Base URL</span>
          <input class="mono" :value="p.baseUrl" :placeholder="t('ai.baseUrlDefault')" spellcheck="false" @change="update(p.id, { baseUrl: ($event.target as HTMLInputElement).value.trim() })" />
        </label>
        <div class="row">
          <span>API Key</span>
          <div class="key">
            <input v-model="keyInput" type="password" autocomplete="off" spellcheck="false" :placeholder="status[p.id]?.hasKey ? t('ai.keyReplace') : t('ai.keyPlaceholder')" @keydown.enter="keyInput && saveKey(p.id)" />
            <button class="btn primary" :disabled="!keyInput || busy === 'key'" @click="saveKey(p.id)">{{ t("ai.save") }}</button>
            <button v-if="status[p.id]?.hasKey" class="icon-btn" @click="saveKey(p.id, true)">{{ t("ai.clearKey") }}</button>
          </div>
        </div>
        <small class="muted hint-row">{{ t("ai.keyHint") }}</small>

        <div class="row">
          <span>{{ t("ai.models") }}</span>
          <div class="models">
            <div class="models-bar">
              <button class="btn" :disabled="busy === 'models'" @click="loadModels(p.id)">{{ busy === "models" ? t("ai.loading") : t("ai.fetchModels") }}</button>
              <input v-model="modelFilter" :placeholder="t('ai.filter')" />
            </div>
            <div class="model-list">
              <label v-for="m in listFor(p)" :key="m" class="check">
                <input type="checkbox" :checked="ms(p).includes(m)" @change="toggleModel(p, m, ($event.target as HTMLInputElement).checked)" />
                <span class="mono">{{ m }}</span>
              </label>
              <small v-if="!listFor(p).length" class="muted">{{ t("ai.noModelsYet") }}</small>
            </div>
            <div class="models-bar">
              <input v-model="manualModel" class="mono" :placeholder="t('ai.addModel')" @keydown.enter="addManual(p)" />
              <button class="btn" :disabled="!manualModel.trim()" @click="addManual(p)">{{ t("ai.add") }}</button>
            </div>
          </div>
        </div>

        <div class="row">
          <span>{{ t("ai.test") }}</span>
          <div class="key">
            <select v-model="testModel" :disabled="!ms(p).length">
              <option v-for="m in ms(p)" :key="m" :value="m">{{ m }}</option>
            </select>
            <button class="btn" :disabled="!testModel || busy === 'test'" @click="runTest(p.id)">{{ busy === "test" ? t("ai.testing") : t("ai.testRun") }}</button>
          </div>
        </div>
        <small v-if="test && test.id === p.id" class="hint-row" :class="test.ok ? 'ok' : 'danger'">
          {{ test.ok ? t("ai.testOk", { ms: test.latencyMs, reply: test.reply.slice(0, 60) }) : aiErrorText(test.error) }}
        </small>

        <button class="icon-btn hint-row" @click="form.showProxy = !form.showProxy">{{ t("ai.advanced") }} {{ form.showProxy ? "▾" : "▸" }}</button>
        <label v-if="form.showProxy" class="row">
          <span>{{ t("ai.proxy") }}</span>
          <input class="mono" :value="p.proxy" placeholder="http://127.0.0.1:7890 / socks5://127.0.0.1:1080" spellcheck="false" @change="update(p.id, { proxy: ($event.target as HTMLInputElement).value.trim() })" />
        </label>

        <small v-if="message && message.id === p.id" class="hint-row" :class="message.ok ? 'ok' : 'danger'">{{ message.text }}</small>

        <div class="prov-foot">
          <template v-if="confirmDelete === p.id">
            <span class="danger">{{ t("ai.confirmDelete") }}</span>
            <button class="btn danger-btn" @click="remove(p.id)">{{ t("ai.delete") }}</button>
            <button class="btn" @click="confirmDelete = null">{{ t("ai.cancel") }}</button>
          </template>
          <button v-else class="icon-btn danger" @click="confirmDelete = p.id">{{ t("ai.deleteProvider") }}</button>
        </div>
      </div>
    </div>

    <div v-if="adding" class="presets">
      <button v-for="pr in PRESETS" :key="pr.id" class="preset" @click="add(pr)">
        <b>{{ pr.name }}</b>
        <small class="muted">{{ pr.local ? t("ai.local") : protocolLabel(pr.protocol) }}</small>
      </button>
    </div>
    <button class="btn" :class="{ primary: !providers.length && !adding }" @click="adding = !adding">{{ adding ? t("ai.cancel") : t("ai.addProvider") }}</button>
  </div>
</template>

<style scoped>
.prov {
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
}
.prov-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  cursor: pointer;
}
.prov-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 4px 12px 12px;
  border-top: 1px solid var(--line);
}
.row {
  display: grid;
  grid-template-columns: 90px minmax(0, 1fr);
  align-items: center;
  gap: 10px;
}
.row > span {
  color: var(--muted);
}
.hint-row {
  margin-left: 100px;
  align-self: flex-start;
}
.key,
.models-bar {
  display: flex;
  gap: 6px;
  min-width: 0;
}
.key input,
.models-bar input {
  flex: 1;
  min-width: 0;
}
.models {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.model-list {
  max-height: 180px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 4px 8px;
}
.model-list .check {
  padding: 2px 0;
}
.prov-foot {
  display: flex;
  gap: 8px;
  align-items: center;
  justify-content: flex-end;
}
.presets {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 6px;
}
.preset {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
  color: inherit;
  font: inherit;
  cursor: pointer;
  text-align: left;
}
.preset:hover {
  border-color: var(--accent);
}
.spacer {
  flex: 1;
}
.chev {
  color: var(--muted);
}
.ok {
  color: var(--ok);
}
.danger-btn {
  color: var(--danger);
}
</style>
