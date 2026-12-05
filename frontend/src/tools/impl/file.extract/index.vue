<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const EXTS = ["zip", "7z", "rar", "tar", "gz", "tgz", "bz2", "tbz2", "xz", "txz"];
// The password lives in memory only (never usePersisted).
const password = ref("");
const options = computed(() => ({ password: password.value }));
</script>

<template>
  <FileBatch tool-id="file.extract" :exts="EXTS" :options="options" :start-label="t('start')" :drop-hint="t('drop')">
    <template #options>
      <div class="field">
        <label for="ex-pw">{{ t("password") }}</label>
        <input id="ex-pw" v-model="password" type="password" autocomplete="off" :placeholder="t('passwordPh')" />
        <p class="hint">{{ t("passwordNote") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
      <p class="hint" style="margin-top: 8px">{{ t("safety") }}</p>
    </template>
  </FileBatch>
</template>
