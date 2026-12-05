<script setup lang="ts">
import { computed, onUnmounted, reactive, ref } from "vue";
import FileBatch, { type BatchItem } from "../../toolkit/FileBatch.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { isInApp } from "../../../stores/settings";
import { usePersisted } from "../../toolkit/persisted";
import { pickTextFile, saveFile } from "../../toolkit/file";
import { useToolI18n } from "../../toolkit/i18n";
import * as FileTools from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/filetools/service";
import messages from "./messages";
import { identityFromFile, keyFileText, validIdentity, validRecipients } from "./keys";

const { t } = useToolI18n(messages);
const inApp = isInApp();
const mode = usePersisted<"auto" | "encrypt" | "decrypt">("security.file-encrypt", "mode", "auto");
const method = usePersisted<"pass" | "key">("security.file-encrypt", "method", "pass");
// Secrets live in memory only: never usePersisted, never localStorage.
const passphrase = ref("");
const repeat = ref("");
const recipients = ref("");
const identity = ref("");
const kinds = reactive<Record<string, string>>({});
const items = ref<BatchItem[]>([]);
const keyPair = ref<{ public: string; secret: string } | null>(null);

const plainCount = computed(() => items.value.filter((x) => !x.isDir && kinds[x.path] !== "age").length);
const needEncrypt = computed(() => mode.value === "encrypt" || (mode.value === "auto" && plainCount.value > 0));
const needDecrypt = computed(() => mode.value === "decrypt" || (mode.value === "auto" && items.value.some((x) => kinds[x.path] === "age")) || (mode.value === "auto" && !items.value.length));
const recips = computed(() => validRecipients(recipients.value));
const mismatch = computed(() => method.value === "pass" && needEncrypt.value && repeat.value !== "" && repeat.value !== passphrase.value);

const options = computed(() => {
  const o: Record<string, unknown> = { mode: mode.value };
  if (method.value === "pass") o.passphrase = passphrase.value;
  else {
    o.recipients = recips.value.keys;
    o.identity = identity.value;
  }
  return o;
});

const canStart = computed(() => {
  if (method.value === "pass") {
    if (!passphrase.value) return false;
    if (needEncrypt.value && repeat.value !== passphrase.value) return false;
    return true;
  }
  const encOk = !needEncrypt.value || (recips.value.keys.length > 0 && recips.value.bad.length === 0);
  const decOk = !needDecrypt.value || validIdentity(identity.value);
  if (mode.value === "auto" && items.value.length) {
    return (!needEncrypt.value || encOk) && (!items.value.some((x) => kinds[x.path] === "age") || validIdentity(identity.value));
  }
  return encOk && decOk;
});

async function onFiles(list: BatchItem[]) {
  items.value = list;
  if (!inApp) return;
  for (const x of list) {
    if (x.isDir || kinds[x.path] !== undefined) continue;
    kinds[x.path] = "";
    try {
      kinds[x.path] = await FileTools.AgeFileKind(x.path);
    } catch {
      kinds[x.path] = "plain";
    }
  }
}

async function generate() {
  keyPair.value = await FileTools.GenerateAgeKey();
}

function useAsRecipient() {
  if (!keyPair.value) return;
  const pub = keyPair.value.public;
  recipients.value = recipients.value.includes(pub) ? recipients.value : (recipients.value.trim() ? recipients.value.trim() + "\n" : "") + pub;
  method.value = "key";
}

async function saveKey() {
  if (keyPair.value) await saveFile("omnikit-age-key.txt", keyFileText(keyPair.value.public, keyPair.value.secret));
}

async function openKeyFile() {
  const f = await pickTextFile(".txt,.key");
  if (f) identity.value = identityFromFile(f.text);
}

onUnmounted(() => {
  passphrase.value = "";
  repeat.value = "";
  identity.value = "";
  keyPair.value = null;
});
</script>

<template>
  <FileBatch tool-id="security.file-encrypt" :options="options" :can-start="canStart" :start-label="t('start')" :drop-hint="t('drop')" no-output @files="onFiles">
    <template #row="{ item }">
      <div v-if="item.status === 'idle' && kinds[item.path]" class="fb-detail muted">{{ kinds[item.path] === "age" ? t("kindAge") : t("kindPlain") }}</div>
    </template>
    <template #options>
      <div class="field">
        <span class="label">{{ t("mode") }}</span>
        <div class="seg">
          <button :class="{ on: mode === 'auto' }" @click="mode = 'auto'">{{ t("modeAuto") }}</button>
          <button :class="{ on: mode === 'encrypt' }" @click="mode = 'encrypt'">{{ t("modeEncrypt") }}</button>
          <button :class="{ on: mode === 'decrypt' }" @click="mode = 'decrypt'">{{ t("modeDecrypt") }}</button>
        </div>
      </div>
      <div class="field">
        <span class="label">{{ t("method") }}</span>
        <div class="seg">
          <button :class="{ on: method === 'pass' }" @click="method = 'pass'">{{ t("methodPass") }}</button>
          <button :class="{ on: method === 'key' }" @click="method = 'key'">{{ t("methodKey") }}</button>
        </div>
      </div>

      <template v-if="method === 'pass'">
        <div class="field">
          <label for="fe-pw">{{ t("passphrase") }}</label>
          <input id="fe-pw" v-model="passphrase" type="password" autocomplete="off" />
        </div>
        <div v-if="needEncrypt" class="field">
          <label for="fe-pw2">{{ t("repeat") }}</label>
          <input id="fe-pw2" v-model="repeat" type="password" autocomplete="off" />
          <p v-if="mismatch" class="hint danger">{{ t("mismatch") }}</p>
        </div>
      </template>
      <template v-else>
        <div v-if="needEncrypt" class="field">
          <label for="fe-rec">{{ t("recipients") }}</label>
          <textarea id="fe-rec" v-model="recipients" class="input mono" rows="3" spellcheck="false" placeholder="age1…" />
          <p v-if="recips.bad.length" class="hint danger">{{ t("badKeys", { n: recips.bad.length }) }}</p>
        </div>
        <div v-if="needDecrypt" class="field">
          <label for="fe-id">{{ t("identity") }}</label>
          <textarea id="fe-id" v-model="identity" class="input mono" rows="2" spellcheck="false" autocomplete="off" placeholder="AGE-SECRET-KEY-1…" />
          <p v-if="identity && !validIdentity(identity)" class="hint danger">{{ t("badIdentity") }}</p>
          <button class="btn" @click="openKeyFile">{{ t("openKeyFile") }}</button>
        </div>
      </template>

      <div class="field">
        <button class="btn" :disabled="!inApp" @click="generate">{{ t("genKey") }}</button>
        <p v-if="!inApp" class="hint">{{ t("needApp") }}</p>
      </div>
      <div v-if="keyPair" class="field keybox">
        <span class="label">{{ t("publicKey") }}</span>
        <code class="mono">{{ keyPair.public }}</code>
        <span class="label">{{ t("secretKey") }}</span>
        <code class="mono secret">{{ keyPair.secret }}</code>
        <div class="row">
          <CopyButton :text="keyPair.public" />
          <CopyButton :text="keyPair.secret" />
          <button class="btn" @click="saveKey">{{ t("saveKey") }}</button>
        </div>
        <div class="row">
          <button class="btn" @click="useAsRecipient">{{ t("useAsRecipient") }}</button>
          <button class="btn" @click="keyPair = null">{{ t("closeKey") }}</button>
        </div>
      </div>
      <p class="hint">{{ t("hint") }}</p>
    </template>
  </FileBatch>
</template>

<style scoped>
textarea {
  resize: vertical;
  font-size: 11px;
  word-break: break-all;
}
.keybox {
  background: var(--soft);
  border-radius: 8px;
  padding: 8px;
  gap: 4px;
}
.keybox code {
  font-size: 11px;
  word-break: break-all;
  user-select: text;
}
.row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}
</style>
