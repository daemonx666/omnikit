<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { PREFIX, decryptText, encryptText } from "./crypto";

const ID = "security.text-encrypt";
const { t } = useToolI18n(messages);
type Key = Parameters<typeof t>[0];

const mode = usePersisted<"encrypt" | "decrypt">(ID, "mode", "encrypt");
const pending = takePendingInput(ID);
const input = ref(pending ?? "");
if (pending?.trim().startsWith(PREFIX)) mode.value = "decrypt";
const output = ref("");
const password = ref("");
const confirm = ref("");
const visible = ref(false);
const busy = ref(false);
const message = ref<{ key: Key; ok: boolean } | null>(null);

watch(mode, () => {
  output.value = "";
  message.value = null;
});
onBeforeUnmount(() => {
  password.value = "";
  confirm.value = "";
  input.value = "";
  output.value = "";
});

const encrypting = computed(() => mode.value === "encrypt");

async function run() {
  output.value = "";
  if (!password.value) return void (message.value = { key: "needPassword", ok: false });
  if (!input.value.trim()) return void (message.value = { key: "needText", ok: false });
  if (encrypting.value && password.value !== confirm.value) return void (message.value = { key: "mismatch", ok: false });
  busy.value = true;
  message.value = null;
  try {
    if (encrypting.value) {
      output.value = await encryptText(input.value, password.value);
      message.value = { key: "doneEncrypt", ok: true };
    } else {
      const r = await decryptText(input.value, password.value);
      if (r.ok) {
        output.value = r.text;
        message.value = { key: "doneDecrypt", ok: true };
      } else message.value = { key: r.error, ok: false };
    }
  } finally {
    busy.value = false;
  }
}
function useOutput() {
  const o = output.value;
  mode.value = encrypting.value ? "decrypt" : "encrypt";
  input.value = o;
  output.value = "";
  message.value = null;
}
function clear() {
  input.value = "";
  output.value = "";
  message.value = null;
}
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <div class="seg">
        <button :class="{ on: encrypting }" @click="mode = 'encrypt'">{{ t("encrypt") }}</button>
        <button :class="{ on: !encrypting }" @click="mode = 'decrypt'">{{ t("decrypt") }}</button>
      </div>
      <input v-model="password" :type="visible ? 'text' : 'password'" :placeholder="t('password')" autocomplete="off" class="pw" />
      <input
        v-if="encrypting"
        v-model="confirm"
        :type="visible ? 'text' : 'password'"
        :placeholder="t('confirm')"
        autocomplete="off"
        class="pw"
        @keydown.enter="run"
      />
      <button class="btn" @click="visible = !visible">{{ visible ? t("hide") : t("show") }}</button>
      <button class="btn primary" :disabled="busy" @click="run">{{ busy ? t("working") : encrypting ? t("run") : t("runDecrypt") }}</button>
      <span v-if="message" :class="message.ok ? 'ok' : 'danger'">{{ t(message.key) }}</span>
    </div>
    <div class="panes">
      <div class="pane">
        <div class="pane-head">
          <span>{{ t("input") }}: {{ encrypting ? t("inputPlain") : t("inputToken") }}</span>
          <span class="spacer"></span>
          <button v-if="encrypting" class="btn" @click="input = t('sampleText')">{{ t("sample") }}</button>
          <button class="btn" :disabled="!input" @click="clear">{{ t("clear") }}</button>
        </div>
        <textarea v-model="input" class="area mono" spellcheck="false"></textarea>
      </div>
      <div class="pane">
        <div class="pane-head">
          <span>{{ t("output") }}</span>
          <span class="spacer"></span>
          <button class="btn" :disabled="!output" @click="useOutput">{{ t("useOutput") }}</button>
          <CopyButton :text="output" />
        </div>
        <textarea :value="output" class="area mono" readonly spellcheck="false"></textarea>
      </div>
    </div>
    <p class="hint">{{ t("warn") }}</p>
    <details class="fmt">
      <summary>{{ t("formatTitle") }}</summary>
      <ul>
        <li class="mono">{{ t("format1") }}</li>
        <li>{{ t("format2") }}</li>
        <li>{{ t("format3") }}</li>
        <li>{{ t("format4") }}</li>
      </ul>
    </details>
  </div>
</template>

<style scoped>
.pw {
  width: 200px;
}
.panes {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.area {
  flex: 1;
  min-height: 0;
  border: 0;
  background: transparent;
  resize: none;
  padding: 8px 12px;
  font-size: 12px;
  overflow-wrap: anywhere;
}
.area:focus {
  outline: none;
}
.fmt {
  font-size: 12px;
  color: var(--muted);
}
.fmt summary {
  cursor: pointer;
}
.fmt ul {
  margin: 4px 0 0;
  padding-left: 18px;
}
</style>
