<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { formatText } from "./spacing";

const ID = "text.cjk-spacing";
const { t } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const keepCode = usePersisted(ID, "keepCode", true);
const keepLinks = usePersisted(ID, "keepLinks", true);
const normalizePunct = usePersisted(ID, "normalizePunct", false);
const removeCjkSpaces = usePersisted(ID, "removeCjkSpaces", false);

// Debounce big inputs so typing in a 1 MB document stays smooth.
const effective = ref(input.value);
let timer: ReturnType<typeof setTimeout> | undefined;
watch(input, (v) => {
  clearTimeout(timer);
  if (v.length < 50000) effective.value = v;
  else timer = setTimeout(() => (effective.value = input.value), 250);
});
onBeforeUnmount(() => clearTimeout(timer));

const output = computed(() =>
  formatText(effective.value, {
    keepCode: keepCode.value,
    keepLinks: keepLinks.value,
    normalizePunct: normalizePunct.value,
    removeCjkSpaces: removeCjkSpaces.value,
  }),
);
const status = computed(() => {
  if (!effective.value) return "";
  if (output.value === effective.value) return t("unchanged");
  const added = (output.value.match(/ /g) ?? []).length - (effective.value.match(/ /g) ?? []).length;
  return added > 0 ? t("changed", { n: added.toLocaleString() }) : t("changedOther");
});
</script>

<template>
  <TextPanes v-model="input" :output="output" :status="status" :sample="t('sample')" :placeholder="t('placeholder')" :mono="false" wrap-output>
    <template #options>
      <label class="check" :title="t('keepCodeTip')"><input v-model="keepCode" type="checkbox" /> {{ t("keepCode") }}</label>
      <label class="check" :title="t('keepLinksTip')"><input v-model="keepLinks" type="checkbox" /> {{ t("keepLinks") }}</label>
      <label class="check" :title="t('normalizePunctTip')"><input v-model="normalizePunct" type="checkbox" /> {{ t("normalizePunct") }}</label>
      <label class="check" :title="t('removeCjkSpacesTip')"><input v-model="removeCjkSpaces" type="checkbox" /> {{ t("removeCjkSpaces") }}</label>
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>
