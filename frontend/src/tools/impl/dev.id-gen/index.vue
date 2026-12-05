<script setup lang="ts">
import { computed, ref, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { saveFile } from "../../toolkit/file";
import messages from "./messages";
import { alphabetChars, generate, inspectId, NANOID_DEFAULT_ALPHABET, type IdType } from "./ids";

const ID = "dev.id-gen";
const { t, locale } = useToolI18n(messages);

const type = usePersisted<IdType>(ID, "type", "uuid4");
const count = usePersisted(ID, "count", 10);
const uppercase = usePersisted(ID, "uppercase", false);
const hyphens = usePersisted(ID, "hyphens", true);
const nanoLength = usePersisted(ID, "nanoLength", 21);
const nanoAlphabet = usePersisted(ID, "nanoAlphabet", NANOID_DEFAULT_ALPHABET);

const ids = ref<string[]>([]);
const alphabetOk = computed(() => alphabetChars(nanoAlphabet.value).length >= 2);
const countClamped = computed(() => Math.max(1, Math.min(1000, Math.floor(Number(count.value)) || 1)));
const lengthClamped = computed(() => Math.max(1, Math.min(4096, Math.floor(Number(nanoLength.value)) || 1)));

function run() {
  if (type.value === "nanoid" && !alphabetOk.value) {
    ids.value = [];
    return;
  }
  ids.value = generate({
    type: type.value,
    count: countClamped.value,
    uppercase: uppercase.value,
    hyphens: hyphens.value,
    nanoLength: lengthClamped.value,
    nanoAlphabet: nanoAlphabet.value,
  });
}
watch([type, count, uppercase, hyphens, nanoLength, nanoAlphabet], run, { immediate: true });

const text = computed(() => ids.value.join("\n"));
const savedPath = ref("");
async function save() {
  const p = await saveFile("ids.txt", text.value + "\n");
  if (p) savedPath.value = p;
}

const probe = ref("");
const info = computed(() => (probe.value.trim() ? inspectId(probe.value) : null));
const fmtTime = (ms: number) => {
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "—";
  return `${d.toISOString()}  ·  ${d.toLocaleString(locale.value)}`;
};
const VARIANT = { ncs: "variantNcs", rfc: "variantRfc", microsoft: "variantMicrosoft", future: "variantFuture" } as const;

const TYPES: IdType[] = ["uuid4", "uuid7", "ulid", "nanoid"];
const isUuid = computed(() => type.value === "uuid4" || type.value === "uuid7");
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="field">
        <label>{{ t("type") }}</label>
        <select v-model="type">
          <option v-for="x in TYPES" :key="x" :value="x">{{ t(x) }}</option>
        </select>
      </div>
      <div class="field">
        <label>{{ t("count") }}</label>
        <input v-model.number="count" type="number" min="1" max="1000" />
      </div>
      <template v-if="isUuid">
        <div class="field">
          <label class="check"><input v-model="uppercase" type="checkbox" /> {{ t("uppercase") }}</label>
          <label class="check"><input v-model="hyphens" type="checkbox" /> {{ t("hyphens") }}</label>
        </div>
      </template>
      <template v-if="type === 'nanoid'">
        <div class="field">
          <label>{{ t("nanoLength") }}</label>
          <input v-model.number="nanoLength" type="number" min="1" max="4096" />
        </div>
        <div class="field">
          <label>{{ t("nanoAlphabet") }}</label>
          <input v-model="nanoAlphabet" type="text" class="mono" spellcheck="false" />
          <div class="row">
            <span v-if="!alphabetOk" class="danger small">{{ t("alphabetError") }}</span>
            <span class="spacer" />
            <button class="icon-btn" @click="nanoAlphabet = NANOID_DEFAULT_ALPHABET">{{ t("resetAlphabet") }}</button>
          </div>
        </div>
      </template>
      <button class="btn primary" @click="run">{{ t("generate") }}</button>
      <p class="hint note">{{ t("note") }}</p>
      <p v-if="type === 'ulid'" class="hint">{{ t("uuidOnlyNote") }}</p>
    </div>

    <div class="right">
      <div class="pane results">
        <div class="pane-head">
          {{ t("results") }} <span class="muted">· {{ t("n", { n: ids.length.toLocaleString(locale) }) }}</span><span class="spacer" />
          <span v-if="savedPath" class="ok small">{{ t("saved", { path: savedPath }) }}</span>
          <button class="icon-btn" :disabled="!ids.length" @click="save">{{ t("saveTxt") }}</button>
          <CopyButton :text="text" :label="t('copyAll')" />
        </div>
        <pre class="list mono selectable">{{ text }}</pre>
      </div>
      <div class="pane inspect">
        <div class="pane-head">
          {{ t("inspect") }}<span class="spacer" />
          <button class="icon-btn" :disabled="!ids.length || type === 'nanoid'" @click="probe = ids[0]">{{ t("useFirst") }}</button>
        </div>
        <div class="ibody">
          <input v-model="probe" type="text" class="mono" spellcheck="false" autocomplete="off" :placeholder="t('inspectPlaceholder')" />
          <p v-if="info?.kind === 'unknown'" class="danger small">{{ t("unknown") }}</p>
          <table v-else-if="info" class="data">
            <tbody>
              <tr>
                <th class="lab">{{ t("kind") }}</th>
                <td>{{ info.kind === "uuid" ? t("kindUuid") : t("kindUlid") }}</td>
              </tr>
              <template v-if="info.kind === 'uuid'">
                <tr v-if="info.special">
                  <th class="lab">{{ t("version") }}</th>
                  <td>{{ t(info.special) }}</td>
                </tr>
                <tr v-else>
                  <th class="lab">{{ t("version") }}</th>
                  <td>{{ info.version }}</td>
                </tr>
                <tr>
                  <th class="lab">{{ t("variant") }}</th>
                  <td>{{ t(VARIANT[info.variant]) }}</td>
                </tr>
              </template>
              <tr>
                <th class="lab">{{ t("canonical") }}</th>
                <td class="mono">{{ info.canonical }}</td>
              </tr>
              <tr>
                <th class="lab">{{ t("timestamp") }}</th>
                <td>
                  <span v-if="info.kind === 'ulid' || info.timestamp !== undefined">{{ fmtTime(info.timestamp!) }}</span>
                  <span v-else class="muted">{{ t("noTimestamp") }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.right {
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  gap: 12px;
}
.list {
  flex: 1;
  min-height: 0;
  margin: 0;
  overflow: auto;
  padding: 10px 12px;
  font: 12.5px/1.6 var(--mono);
}
.row {
  display: flex;
  align-items: center;
}
.small {
  font-size: 11px;
}
.note {
  margin-top: 14px;
}
.ibody {
  padding: 10px 12px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 260px;
  overflow: auto;
}
.ibody input {
  width: 100%;
}
.lab {
  width: 90px;
  position: static;
  background: none;
  white-space: nowrap;
}
</style>
