<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { convertChunked, findVariant, getConverter, VARIANTS, type Kind } from "./convert";

const ID = "text.zh-convert";
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const kind = usePersisted<Kind>(ID, "kind", "s2t");
const variantId = usePersisted(ID, "variant", "t");
const variant = computed(() => findVariant(kind.value, variantId.value));
const KINDS: Kind[] = ["s2t", "t2s", "jp"];

const output = ref("");
const status = ref("");
const error = ref(false);
let run = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

function setKind(k: Kind) {
  kind.value = k;
  variantId.value = VARIANTS[k][0].id;
}

async function convert() {
  const id = ++run;
  const text = input.value;
  if (!text) {
    output.value = "";
    status.value = "";
    error.value = false;
    return;
  }
  try {
    error.value = false;
    status.value = t("loading");
    const fn = await getConverter(variant.value);
    if (id !== run) return;
    const out = await convertChunked(text, fn, {
      cancelled: () => id !== run,
      onProgress: (p) => {
        if (id === run) status.value = t("converting", { p: Math.floor(p * 100) });
      },
    });
    if (out === null || id !== run) return;
    output.value = out;
    status.value = t("done", { n: text.length.toLocaleString(locale.value) });
  } catch (e) {
    if (id !== run) return;
    error.value = true;
    status.value = t("error", { message: e instanceof Error ? e.message : String(e) });
  }
}
watch(
  [input, kind, variantId],
  () => {
    clearTimeout(timer);
    timer = setTimeout(convert, input.value.length > 50000 ? 300 : 80);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(timer);
  run++;
});
</script>

<template>
  <TextPanes
    v-model="input"
    :output="output"
    :status="status"
    :error="error"
    :sample="t('sample')"
    :placeholder="t('placeholder')"
    :mono="false"
    wrap-output
  >
    <template #options>
      <div class="seg">
        <button v-for="k in KINDS" :key="k" :class="{ on: kind === k }" @click="setKind(k)">{{ t(k) }}</button>
      </div>
      <span class="muted">{{ t("variant") }}</span>
      <select v-model="variantId">
        <option v-for="v in VARIANTS[kind]" :key="v.id" :value="v.id">{{ t(v.label as never) }}</option>
      </select>
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>
