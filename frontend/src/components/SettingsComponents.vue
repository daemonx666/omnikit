<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "../i18n/i18n";
import { isInApp } from "../stores/settings";
import NeedProgram from "../tools/toolkit/NeedProgram.vue";
import { formatBytes } from "../tools/toolkit/files";
import { deleteModel, listModels, type ModelStatus } from "../tools/toolkit/media";

const { t, locale } = useI18n();
const models = ref<ModelStatus[]>([]);
const installed = computed(() => models.value.filter((m) => m.installed));
const total = computed(() => installed.value.reduce((s, m) => s + m.size, 0));

async function refresh() {
  models.value = await listModels("");
}
async function remove(id: string) {
  await deleteModel(id);
  await refresh();
}
onMounted(refresh);
</script>

<template>
  <p v-if="!isInApp()" class="muted">{{ t("settings.notInApp") }}</p>
  <template v-else>
    <div class="field">
      <span>{{ t("settings.programs") }}</span>
      <small class="muted">{{ t("settings.programsHint") }}</small>
      <div class="prog"><b class="mono">FFmpeg</b><NeedProgram name="ffmpeg" show-found /></div>
      <div class="prog"><b class="mono">whisper-cli</b><NeedProgram name="whisper-cli" show-found /></div>
    </div>
    <div class="field">
      <span>{{ t("settings.models") }}</span>
      <small class="muted">{{ t("settings.modelsHint") }}</small>
      <p v-if="!installed.length" class="muted">{{ t("settings.noModels") }}</p>
      <template v-else>
        <small class="muted">{{ t("settings.modelTotal", { n: installed.length, size: formatBytes(total, locale) }) }}</small>
        <div v-for="m in installed" :key="m.id" class="model">
          <span class="name">{{ m.name?.[locale] ?? m.id }}</span>
          <small class="muted">{{ formatBytes(m.size, locale) }} · {{ t("settings.modelLicense", { license: m.license }) }}</small>
          <button class="icon-btn danger" @click="remove(m.id)">{{ t("settings.modelDelete") }}</button>
        </div>
      </template>
    </div>
  </template>
</template>

<style scoped>
.field {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  margin-bottom: 20px;
}
.field > span {
  font-weight: 600;
}
.prog {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.model {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 0;
  border-bottom: 1px solid var(--line);
}
.model .name {
  flex: 1;
}
</style>
