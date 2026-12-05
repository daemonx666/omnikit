<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch from "../../toolkit/FileBatch.vue";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const name = usePersisted("pdf.merge", "name", "merged.pdf");
const bookmarks = usePersisted("pdf.merge", "bookmarks", true);
const password = ref("");

const options = computed(() => ({ name: name.value.trim() || "merged.pdf", bookmarks: bookmarks.value, password: password.value }));
const isPw = (e?: string) => !!e && /PASSWORD_(REQUIRED|WRONG)/.test(e);
</script>

<template>
  <FileBatch tool-id="pdf.merge" mode="combine" :exts="['pdf']" reorder :min-files="2" :options="options" :start-label="t('start')" :drop-hint="t('dropHint')">
    <template #row="{ item }">
      <div v-if="item.status === 'failed' && isPw(item.error)" class="fb-detail danger">{{ t("pwNeeded") }}</div>
    </template>
    <template #options>
      <div class="field">
        <label for="mg-name">{{ t("name") }}</label>
        <input id="mg-name" v-model="name" type="text" :placeholder="t('namePh')" />
      </div>
      <div class="field">
        <label class="check"><input v-model="bookmarks" type="checkbox" /> {{ t("bookmarks") }}</label>
        <p class="hint">{{ t("bookmarksHint") }}</p>
      </div>
      <div class="field">
        <label for="mg-pw">{{ t("password") }}</label>
        <input id="mg-pw" v-model="password" type="password" autocomplete="off" />
        <p class="hint">{{ t("passwordHint") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>
