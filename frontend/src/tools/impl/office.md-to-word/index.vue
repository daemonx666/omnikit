<script setup lang="ts">
import FileBatch from "../../toolkit/FileBatch.vue";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
interface Stats {
  images?: number;
  missingImages?: number;
}
</script>

<template>
  <FileBatch tool-id="office.md-to-word" :exts="['md', 'markdown', 'mdown', 'txt']" :start-label="t('start')" :drop-hint="t('dropHint')">
    <template #row="{ item }">
      <div v-if="item.status === 'done' && (item.result?.data as Stats)?.missingImages" class="fb-detail danger small">
        {{ t("missing", { n: (item.result?.data as Stats).missingImages ?? 0 }) }}
      </div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("support") }}</span>
        <p class="hint">{{ t("list") }}</p>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.small {
  font-size: 12px;
}
</style>
