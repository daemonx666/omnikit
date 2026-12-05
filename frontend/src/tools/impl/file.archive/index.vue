<script setup lang="ts">
import { computed } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const format = usePersisted<"zip" | "targz">("file.archive", "format", "zip");
const level = usePersisted("file.archive", "level", 6);
const excludeText = usePersisted("file.archive", "exclude", ".DS_Store\nThumbs.db\ndesktop.ini\n__MACOSX");
const name = usePersisted("file.archive", "name", "");

const options = computed(() => ({
  format: format.value,
  level: level.value,
  exclude: excludeText.value.split("\n").map((s) => s.trim()).filter(Boolean),
  name: name.value.trim(),
}));
</script>

<template>
  <FileBatch tool-id="file.archive" mode="combine" folders :options="options" :start-label="t('start')" :drop-hint="t('drop')">
    <template #options>
      <div class="field">
        <span class="label">{{ t("format") }}</span>
        <div class="seg">
          <button :class="{ on: format === 'zip' }" @click="format = 'zip'">{{ t("zip") }}</button>
          <button :class="{ on: format === 'targz' }" @click="format = 'targz'">{{ t("targz") }}</button>
        </div>
      </div>
      <div class="field">
        <label for="ar-level">{{ t("level") }}</label>
        <select id="ar-level" v-model.number="level">
          <option :value="0">{{ t("levelStore") }}</option>
          <option :value="1">{{ t("levelFast") }}</option>
          <option :value="6">{{ t("levelNormal") }}</option>
          <option :value="9">{{ t("levelMax") }}</option>
        </select>
      </div>
      <div class="field">
        <label for="ar-name">{{ t("name") }}</label>
        <input id="ar-name" v-model="name" type="text" :placeholder="t('namePh')" />
      </div>
      <div class="field">
        <label for="ar-ex">{{ t("exclude") }}</label>
        <textarea id="ar-ex" v-model="excludeText" class="input mono" rows="4" spellcheck="false" />
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
textarea {
  resize: vertical;
  font-size: 12px;
}
</style>
