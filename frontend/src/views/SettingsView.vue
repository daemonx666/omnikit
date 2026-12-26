<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Browser } from "@wailsio/runtime";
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
import { update, checkForUpdates, skipVersion, openRelease } from "../stores/update";
import { loadMarkdown } from "../tools/impl/text.markdown/render";
import { pickSavePath, reveal } from "../tools/toolkit/files";
import * as DiagService from "../../bindings/github.com/daemonx666/omnikit/internal/diag/service";

const props = defineProps<{ tab?: string }>();
const { t, locale } = useI18n();
const TABS = ["general", "shortcuts", "ai", "privacy", "components", "about"] as const;
const tab = computed(() => (TABS as readonly string[]).includes(props.tab ?? "") ? props.tab! : "general");
const networkTools = TOOLS.filter((x) => x.network);
const version = __APP_VERSION__;
const isPreview = /^0\.|-/.test(version);

// About → update
const notesHtml = ref("");
watch(
  () => update.latest?.notes ?? "",
  async (src) => {
    notesHtml.value = src ? (await loadMarkdown()).render(src, { remoteImages: false }) : "";
  },
  { immediate: true },
);
const fmtTime = (ms: number) =>
  new Date(ms).toLocaleString(locale.value, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
const fmtDate = (iso: string) => (iso ? new Date(iso).toLocaleDateString(locale.value) : "");
function openUrl(url: string) {
  void Browser.OpenURL(url).catch(() => window.open(url, "_blank", "noopener,noreferrer"));
}
/** Links in the release notes open in the browser, and only https ones. */
function onNotesClick(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^https:\/\//i.test(href)) openUrl(href);
}

// About → feedback
const diagNote = ref("");
const diagError = ref(false);
const logsAvailable = ref(true);
if (isInApp()) void DiagService.DiagLogDir().then((d) => (logsAvailable.value = !!d)).catch(() => {});
async function exportDiagnostics() {
  diagNote.value = "";
  const dest = await pickSavePath(await DiagService.DiagDefaultName());
  if (!dest) return;
  try {
    await DiagService.DiagExport(dest);
    diagError.value = false;
    diagNote.value = t("about.exported");
    reveal(dest);
  } catch (e) {
    diagError.value = true;
    diagNote.value = t("about.exportFailed", { error: String(e) });
  }
}
async function reportProblem() {
  openUrl(await DiagService.DiagReportIssueURL());
}
const REPO = "https://github.com/daemonx666/omnikit";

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
        <span v-if="k === 'about' && update.latest" class="dot" aria-hidden="true" />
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
        <label class="check">
          <input v-model="settings.updateCheck" type="checkbox" />
          <span>
            <b>{{ t("settings.updateCheck") }}</b>
            <small class="muted">{{ t("settings.updateCheckHint") }}</small>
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
        <div class="card">
          <div class="row">
            <div>
              <h3>
                OmniKit {{ version }}
                <span v-if="isPreview" class="muted light">· {{ t("about.preview") }}</span>
              </h3>
              <div class="status">
                <span v-if="update.checking" class="row tight"><span class="spin" aria-hidden="true" />{{ t("about.checking") }}</span>
                <template v-else-if="update.error">
                  <span class="danger">{{ t("about.failed", { error: update.error }) }}</span> ·
                  <a href="#" @click.prevent="checkForUpdates">{{ t("about.retry") }}</a>
                </template>
                <template v-else-if="update.latest">
                  <span v-if="update.checkedAt">{{ t("about.checkedAt", { time: fmtTime(update.checkedAt) }) }} · </span>
                  <span class="accent">{{ t("about.newAvailable", { version: update.latest.version }) }}</span>
                </template>
                <template v-else-if="update.skipped">
                  {{ t("about.skipped", { version: update.skipped }) }} ·
                  <a href="#" @click.prevent="skipVersion('')">{{ t("about.undo") }}</a>
                </template>
                <template v-else-if="update.checkedAt">
                  <span class="ok">{{ t("about.upToDate") }}</span> · {{ t("about.checkedAt", { time: fmtTime(update.checkedAt) }) }}
                </template>
                <span v-else>{{ t("about.notChecked") }}</span>
              </div>
            </div>
            <span class="spacer" />
            <button class="btn" :disabled="update.checking || !isInApp()" @click="checkForUpdates">{{ t("about.check") }}</button>
          </div>
          <div v-if="update.latest" class="newver">
            <div class="row tight">
              <b>OmniKit {{ update.latest.version }}</b>
              <span class="badge">{{ t("about.newBadge") }}</span>
              <span class="muted small">{{ t("about.published", { date: fmtDate(update.latest.publishedAt) }) }}</span>
            </div>
            <!-- eslint-disable-next-line vue/no-v-html -- sanitized by DOMPurify in loadMarkdown -->
            <div v-if="notesHtml" class="notes selectable" @click="onNotesClick" v-html="notesHtml" />
            <div class="btns">
              <button class="btn primary" @click="openRelease">{{ t("about.download") }} ↗</button>
              <button class="btn" @click="skipVersion(update.latest.version)">{{ t("about.skip") }}</button>
            </div>
            <p class="hint">{{ t("about.downloadHint") }}</p>
          </div>
        </div>

        <div class="field">
          <span>{{ t("about.feedback") }}</span>
          <small class="muted">{{ t("about.feedbackHint") }}</small>
          <div class="btns">
            <button class="btn" :disabled="!isInApp()" @click="exportDiagnostics">{{ t("about.exportDiag") }}</button>
            <button class="btn" :disabled="!isInApp() || !logsAvailable" @click="DiagService.DiagOpenLogDir()">{{ t("about.openLogs") }}</button>
            <button class="btn" :disabled="!isInApp()" @click="reportProblem">{{ t("about.report") }} ↗</button>
          </div>
          <small v-if="!logsAvailable" class="muted">{{ t("about.logsUnavailable") }}</small>
          <small v-if="diagNote" :class="diagError ? 'danger' : 'ok'">{{ diagNote }}</small>
        </div>

        <p class="muted">{{ t("settings.license") }}</p>
        <p>
          <a href="#" @click.prevent="openUrl(REPO)">github.com/daemonx666/omnikit</a> ·
          <a href="#" @click.prevent="openUrl(`${REPO}/blob/main/CHANGELOG.md`)">{{ t("about.changelog") }}</a> ·
          <a href="#" @click.prevent="openUrl(`${REPO}/blob/main/docs/licensing.md`)">{{ t("about.thirdParty") }}</a>
        </p>
      </template>
    </div>
  </section>
</template>

<style scoped>
.body {
  flex: 1;
  overflow: auto;
  display: grid;
  grid-template-columns: max-content minmax(0, 560px);
  gap: 24px;
  padding: 16px;
  align-content: start;
}
.tabs {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.tabs a {
  display: flex;
  align-items: center;
  white-space: nowrap;
  padding: 5px 12px 5px 10px;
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
.tabs .dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  margin-left: 6px;
}
.card {
  border: 1px solid var(--line);
  background: var(--panel);
  border-radius: var(--radius);
  padding: 12px 14px;
  margin-bottom: 16px;
}
.card h3 {
  margin: 0 0 2px;
  font-size: 13px;
}
.light {
  font-weight: 400;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.row.tight {
  gap: 6px;
}
.spacer {
  flex: 1;
}
.status {
  font-size: 12px;
  color: var(--muted);
}
.accent {
  color: var(--accent);
}
.small {
  font-size: 12px;
}
.spin {
  width: 12px;
  height: 12px;
  border: 2px solid var(--line);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.newver {
  margin-top: 10px;
  border-top: 1px solid var(--line);
  padding-top: 10px;
}
.badge {
  font-size: 11px;
  padding: 0 6px;
  border-radius: 4px;
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}
.notes {
  max-height: 400px;
  overflow: auto;
  background: var(--soft);
  border-radius: 8px;
  padding: 8px 12px;
  margin: 8px 0 10px;
  font-size: 12.5px;
}
.notes :deep(h1),
.notes :deep(h2),
.notes :deep(h3) {
  font-size: 13px;
  margin: 8px 0 4px;
}
.notes :deep(ul) {
  margin: 0 0 6px;
  padding-left: 18px;
}
.notes :deep(table) {
  border-collapse: collapse;
}
.notes :deep(td),
.notes :deep(th) {
  border: 1px solid var(--line);
  padding: 2px 6px;
}
.btns {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
</style>
