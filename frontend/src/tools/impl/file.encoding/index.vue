<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import { isInApp } from "../../../stores/settings";
import { usePersisted } from "../../toolkit/persisted";
import { useToolI18n } from "../../toolkit/i18n";
import * as FileTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/filetools/service";
import messages from "./messages";
import { encodingLabel, prettyNote, SOURCE_IDS, TARGET_IDS, targetLabel } from "./encodings";

const { t } = useToolI18n(messages);
const from = usePersisted("file.encoding", "from", "auto");
const to = usePersisted("file.encoding", "to", "utf-8");
const eol = usePersisted<"keep" | "lf" | "crlf">("file.encoding", "eol", "keep");
const replace = ref(false); // never remembered: overwriting must be a fresh decision
const confirmed = ref(false);
const suffix = usePersisted("file.encoding", "suffix", "");
const detected = reactive<Record<string, string>>({});
const items = ref<BatchItem[]>([]);

const options = computed(() => ({ from: from.value, to: to.value, eol: eol.value, suffix: suffix.value.trim(), replace: replace.value }));
const canStart = computed(() => !replace.value || confirmed.value);

watch(replace, (v) => {
  if (!v) confirmed.value = false;
});

async function onFiles(list: BatchItem[]) {
  items.value = list;
  if (!isInApp()) return;
  const need = list.filter((x) => !x.isDir && detected[x.path] === undefined).map((x) => x.path);
  if (!need.length) return;
  for (const p of need) detected[p] = "";
  try {
    for (const info of (await FileTools.DetectEncodings(need)) ?? []) detected[info.path] = info.encoding;
  } catch {
    /* detection is only a hint */
  }
}

function onFinished(list: BatchItem[]) {
  items.value = [...list];
  confirmed.value = false; // each overwrite run needs its own confirmation
  for (const x of list) if (x.status === "done") delete detected[x.path];
}
</script>

<template>
  <FileBatch
    tool-id="file.encoding"
    :options="options"
    :can-start="canStart"
    :start-label="t('start')"
    :drop-hint="t('drop')"
    @files="onFiles"
    @finished="onFinished"
  >
    <template #row="{ item }">
      <div v-if="item.status === 'done' && item.result?.note" class="fb-detail muted">{{ prettyNote(item.result.note) }}</div>
      <div v-else-if="detected[item.path]" class="fb-detail muted">{{ t("detected", { enc: encodingLabel(detected[item.path]) }) }}</div>
    </template>
    <template #options>
      <div class="field">
        <label for="en-from">{{ t("from") }}</label>
        <select id="en-from" v-model="from">
          <option value="auto">{{ t("auto") }}</option>
          <option v-for="id in SOURCE_IDS" :key="id" :value="id">{{ encodingLabel(id) }}</option>
        </select>
      </div>
      <div class="field">
        <label for="en-to">{{ t("to") }}</label>
        <select id="en-to" v-model="to">
          <option v-for="id in TARGET_IDS" :key="id" :value="id">{{ targetLabel(id) }}</option>
        </select>
      </div>
      <div class="field">
        <span class="label">{{ t("eol") }}</span>
        <div class="seg">
          <button :class="{ on: eol === 'keep' }" @click="eol = 'keep'">{{ t("eolKeep") }}</button>
          <button :class="{ on: eol === 'lf' }" @click="eol = 'lf'">{{ t("eolLf") }}</button>
          <button :class="{ on: eol === 'crlf' }" @click="eol = 'crlf'">{{ t("eolCrlf") }}</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("output") }}</span>
        <div class="seg">
          <button :class="{ on: !replace }" @click="replace = false">{{ t("newFile") }}</button>
          <button :class="{ on: replace }" @click="replace = true">{{ t("replace") }}</button>
        </div>
      </div>
      <div v-if="!replace" class="field">
        <label for="en-suffix">{{ t("suffix") }}</label>
        <input id="en-suffix" v-model="suffix" type="text" placeholder="-utf8" />
      </div>
      <div v-else class="field warn">
        <p class="hint danger">{{ t("replaceWarn") }}</p>
        <label class="check"><input v-model="confirmed" type="checkbox" /> {{ t("replaceConfirm") }}</label>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>
