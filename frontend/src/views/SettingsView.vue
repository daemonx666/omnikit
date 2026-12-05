<script setup lang="ts">
import { computed } from "vue";
import PageHeader from "../components/PageHeader.vue";
import { settings, settingsError, resetSettings } from "../stores/settings";
import { getTool } from "../tools/registry";
import { TOOLS } from "../tools/manifests";
import { useI18n, type MessageKey } from "../i18n/i18n";
import SettingsComponents from "../components/SettingsComponents.vue";
import SettingsShortcuts from "../components/SettingsShortcuts.vue";
import SettingsAI from "../components/SettingsAI.vue";
import { pickFolder } from "../tools/toolkit/files";
import { isInApp } from "../stores/settings";

const props = defineProps<{ tab?: string }>();
const { t, locale } = useI18n();
const TABS = ["general", "shortcuts", "ai", "privacy", "components", "about"] as const;
const tab = computed(() => (TABS as readonly string[]).includes(props.tab ?? "") ? props.tab! : "general");
const networkTools = TOOLS.filter((x) => x.network);
const version = __APP_VERSION__;

async function chooseOutputFolder() {
  const p = await pickFolder();
  if (p) {
    settings.outputFolder = p;
    settings.outputMode = "folder";
  }
}

function toggleNetwork(id: string, on: boolean) {
  const cur = settings.networkTools ?? [];
  settings.networkTools = on ? [...new Set([...cur, id])] : cur.filter((x) => x !== id);
}
</script>

<template>
  <PageHeader :title="t('nav.settings')" />
  <section class="body">
    <nav class="tabs">
      <RouterLink v-for="k in TABS" :key="k" :to="`/settings/${k}`" :class="{ on: tab === k }">
        {{ t(`settings.${k}` as MessageKey) }}
      </RouterLink>
    </nav>
    <div class="panel">
      <p v-if="settingsError" class="danger">{{ t("settings.saveFailed", { error: settingsError }) }}</p>

      <template v-if="tab === 'general'">
        <label class="field">
          <span>{{ t("settings.language") }}</span>
          <select v-model="settings.language">
            <option value="system">{{ t("settings.followSystem") }}</option>
            <option value="zh-CN">简体中文</option>
            <option value="en">English</option>
          </select>
        </label>
        <div class="field">
          <span>{{ t("settings.theme") }}</span>
          <div class="seg">
            <button
              v-for="v in ['system', 'light', 'dark']"
              :key="v"
              :class="{ on: settings.theme === v }"
              @click="settings.theme = v"
            >
              {{ t(v === "system" ? "settings.followSystem" : (`settings.${v}` as MessageKey)) }}
            </button>
          </div>
        </div>
        <div class="field">
          <span>{{ t("settings.output") }}</span>
          <div class="seg">
            <button :class="{ on: settings.outputMode === 'beside' }" @click="settings.outputMode = 'beside'">
              {{ t("settings.outputBeside") }}
            </button>
            <button :disabled="!isInApp()" :class="{ on: settings.outputMode === 'folder' }" @click="chooseOutputFolder">
              {{ t("settings.outputFolder") }}
            </button>
          </div>
          <small v-if="settings.outputMode === 'folder' && settings.outputFolder" class="muted mono">{{ settings.outputFolder }}</small>
        </div>
        <button class="btn" @click="resetSettings">{{ t("settings.reset") }}</button>
      </template>

      <template v-else-if="tab === 'privacy'">
        <label class="check">
          <input v-model="settings.clipboardDetect" type="checkbox" />
          <span>
            <b>{{ t("settings.clipboardDetect") }}</b>
            <small class="muted">{{ t("settings.clipboardDetectHint") }}</small>
          </span>
        </label>
        <div class="field">
          <span>{{ t("settings.network") }}</span>
          <small class="muted">{{ t("settings.networkHint") }}</small>
          <label v-for="x in networkTools" :key="x.id" class="check">
            <input
              type="checkbox"
              :checked="(settings.networkTools ?? []).includes(x.id)"
              @change="toggleNetwork(x.id, ($event.target as HTMLInputElement).checked)"
            />
            <span>{{ getTool(x.id)?.name[locale] }}</span>
          </label>
        </div>
      </template>

      <SettingsShortcuts v-else-if="tab === 'shortcuts'" />
      <SettingsAI v-else-if="tab === 'ai'" />
      <SettingsComponents v-else-if="tab === 'components'" />

      <template v-else>
        <p><b>OmniKit</b> · {{ t("settings.version") }} {{ version }}</p>
        <p class="muted">{{ t("settings.license") }}</p>
        <p><a href="https://github.com/daemonx666/omnikit" target="_blank" rel="noreferrer">github.com/daemonx666/omnikit</a></p>
      </template>
    </div>
  </section>
</template>

<style scoped>
.body {
  flex: 1;
  overflow: auto;
  display: grid;
  grid-template-columns: 160px minmax(0, 560px);
  gap: 20px;
  padding: 16px;
  align-content: start;
}
.tabs {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.tabs a {
  padding: 5px 10px;
  border-radius: 6px;
  color: inherit;
  text-decoration: none;
}
.tabs a.on {
  background: var(--panel);
  box-shadow: 0 0 0 1px var(--line);
  font-weight: 600;
}
.field {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
  margin-bottom: 16px;
}
.field > span {
  font-weight: 600;
}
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
a {
  color: var(--accent);
}
</style>
