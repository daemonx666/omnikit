<script setup lang="ts">
import { computed, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import messages from "./messages";

const { t } = useToolI18n(messages);
const ALGOS = ["md5", "sha1", "sha256", "sha512", "crc32"] as const;
const LABEL: Record<string, string> = { md5: "MD5", sha1: "SHA-1", sha256: "SHA-256", sha512: "SHA-512", crc32: "CRC32" };
const algos = usePersisted<string[]>("file.checksum", "algos", ["md5", "sha256"]);
const expected = ref("");
const items = ref<BatchItem[]>([]);

const options = computed(() => ({ algos: ALGOS.filter((a) => algos.value.includes(a)) }));
const want = computed(() => expected.value.trim().toLowerCase().replace(/\s+/g, ""));

function toggle(a: string, on: boolean) {
  algos.value = on ? [...new Set([...algos.value, a])] : algos.value.filter((x) => x !== a);
}
function sums(x: BatchItem): Record<string, string> {
  return (x.result?.data as Record<string, string>) ?? {};
}
function compare(x: BatchItem): { ok: boolean; algo: string } | null {
  if (!want.value || x.status !== "done") return null;
  const hit = Object.entries(sums(x)).find(([, v]) => v === want.value);
  return hit ? { ok: true, algo: LABEL[hit[0]] } : { ok: false, algo: "" };
}
const done = computed(() => items.value.filter((x) => x.status === "done"));
function exportCsv() {
  const cols = options.value.algos;
  const esc = (s: string) => (/[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s);
  const rows = [["file", "size", ...cols.map((c) => LABEL[c])].join(",")];
  for (const x of done.value) rows.push([esc(x.path), String(x.size), ...cols.map((c) => sums(x)[c] ?? "")].join(","));
  void saveFile("checksums.csv", rows.join("\n") + "\n");
}
</script>

<template>
  <FileBatch
    tool-id="file.checksum"
    :options="options"
    :can-start="options.algos.length > 0"
    :start-label="t('start')"
    no-output
    @files="items = $event"
    @finished="items = [...$event]"
  >
    <template #row="{ item }">
      <div v-if="item.status === 'done'" class="fb-detail sums">
        <div v-for="a in options.algos" :key="a" class="sum">
          <span class="algo muted">{{ LABEL[a] }}</span>
          <code class="mono" :class="{ hit: want && sums(item)[a] === want }">{{ sums(item)[a] }}</code>
          <CopyButton :text="sums(item)[a] ?? ''" />
        </div>
        <div v-if="compare(item)" :class="compare(item)!.ok ? 'ok' : 'danger'">
          {{ compare(item)!.ok ? t("match", { algo: compare(item)!.algo }) : t("noMatch") }}
        </div>
      </div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("algos") }}</span>
        <label v-for="a in ALGOS" :key="a" class="check">
          <input type="checkbox" :checked="algos.includes(a)" @change="toggle(a, ($event.target as HTMLInputElement).checked)" />
          {{ LABEL[a] }}
        </label>
        <p v-if="!options.algos.length" class="hint danger">{{ t("pickOne") }}</p>
      </div>
      <div class="field">
        <label for="ck-exp">{{ t("expected") }}</label>
        <textarea id="ck-exp" v-model="expected" class="input mono" rows="3" :placeholder="t('expectedPh')" />
      </div>
      <button class="btn" :disabled="!done.length" @click="exportCsv">{{ t("exportCsv") }}</button>
      <p class="hint" style="margin-top: 12px">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
.sums {
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.sum {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.algo {
  width: 62px;
  flex: none;
  font-size: 12px;
}
.sum code {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  user-select: text;
}
.sum code.hit {
  color: var(--ok);
  font-weight: 600;
}
.sum :deep(.btn) {
  padding: 0 8px;
  font-size: 12px;
}
textarea {
  resize: vertical;
  word-break: break-all;
}
</style>
