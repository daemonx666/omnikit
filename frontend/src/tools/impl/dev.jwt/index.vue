<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { decodeJwt, isSymmetric, timeClaims, timeState, verifyJwt, type VerifyResult } from "./jwt";

const ID = "dev.jwt";
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const key = ref(""); // secrets are never persisted
const secretIsBase64 = ref(false);
const now = ref(Date.now());
const timer = setInterval(() => (now.value = Date.now()), 15000);
onBeforeUnmount(() => clearInterval(timer));

const decoded = computed(() => (input.value.trim() ? decodeJwt(input.value) : null));
const token = computed(() => (decoded.value?.ok ? decoded.value.value : null));

const verify = ref<VerifyResult | null>(null);
let seq = 0;
watch(
  [token, key, secretIsBase64],
  async () => {
    const my = ++seq;
    const tk = token.value;
    if (!tk) {
      verify.value = null;
      return;
    }
    const r = await verifyJwt(tk, key.value, { secretIsBase64: secretIsBase64.value });
    if (my === seq) verify.value = r;
  },
  { immediate: true },
);

const status = computed(() => {
  const d = decoded.value;
  if (!d) return "";
  if (d.ok) return t("decoded", { alg: d.value.alg || "—" });
  const e = d.error;
  const detail = e.message ? t("errDetail", { message: e.message }) : "";
  switch (e.key) {
    case "parts":
      return t("errParts");
    case "base64":
      return t("errBase64", { part: t(e.part === "header" ? "partHeader" : "partPayload") });
    case "header":
      return t("errHeader") + detail;
    default:
      return t("errPayload") + detail;
  }
});

const claims = computed(() => timeClaims(token.value?.payload));
const state = computed(() => timeState(token.value?.payload, now.value));
const fmtDate = (d: Date) => d.toLocaleString(locale.value, { dateStyle: "medium", timeStyle: "medium" });
function relative(d: Date) {
  const diff = (d.getTime() - now.value) / 1000;
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ["year", 31536000],
    ["month", 2592000],
    ["day", 86400],
    ["hour", 3600],
    ["minute", 60],
    ["second", 1],
  ];
  const rtf = new Intl.RelativeTimeFormat(locale.value, { numeric: "auto" });
  for (const [u, s] of units) if (Math.abs(diff) >= s || u === "second") return rtf.format(Math.round(diff / s), u);
  return "";
}

const symmetric = computed(() => isSymmetric(token.value?.alg ?? ""));
const verifyText = computed(() => {
  const v = verify.value;
  if (!v) return "";
  switch (v.state) {
    case "valid":
      return t("sigValid");
    case "invalid":
      return t("sigInvalid");
    case "none":
      return t("sigNone");
    default:
      switch (v.key) {
        case "noKey":
          return t("sigNoKey");
        case "badPem":
          return t("sigBadPem");
        case "unsupported":
          return t("sigUnsupported", { message: v.message ?? "" });
        case "badSignature":
          return t("sigBadSignature");
        default:
          return v.message ? t("sigBadKey", { message: v.message }) : t("sigBadKeyPlain");
      }
  }
});
const verifyClass = computed(() => {
  const v = verify.value;
  if (!v) return "";
  if (v.state === "valid") return "ok";
  if (v.state === "invalid" || (v.state === "error" && v.key !== "noKey")) return "danger";
  return "muted";
});
</script>

<template>
  <TextPanes
    v-model="input"
    :output="token?.payloadText ?? ''"
    :status="status"
    :error="decoded ? !decoded.ok : false"
    :swap="false"
    :input-label="t('input')"
    :output-label="t('payload')"
    :placeholder="t('empty')"
  >
    <template #output-actions>
      <CopyButton v-if="token" :text="token.headerText" :label="t('copyHeader')" />
    </template>
    <template #output>
      <div class="decoded">
        <template v-if="token">
          <div class="badges">
            <span class="badge">{{ token.alg || "—" }}</span>
            <span v-if="claims.some((c) => c.name === 'exp' || c.name === 'nbf')" class="badge" :class="state === 'valid' ? 'ok' : 'danger'">
              {{ t(state) }}
            </span>
          </div>
          <div class="section-title">{{ t("header") }}</div>
          <pre class="json mono selectable">{{ token.headerText }}</pre>
          <div class="section-title">{{ t("payload") }}</div>
          <pre class="json mono selectable">{{ token.payloadText }}</pre>
          <div class="section-title">{{ t("times") }}</div>
          <table v-if="claims.length" class="data">
            <thead>
              <tr>
                <th>{{ t("claim") }}</th>
                <th>{{ t("time") }}</th>
                <th>{{ t("relative") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in claims" :key="c.name">
                <td class="mono">{{ t(c.name) }}</td>
                <td>{{ fmtDate(c.date) }}</td>
                <td class="muted">{{ relative(c.date) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="muted">{{ t("noTime") }}</p>
        </template>
      </div>
    </template>
    <template #footer>
      <div v-if="token && token.alg !== 'none'" class="verify pane">
        <div class="vhead">
          <b>{{ t("verify") }}</b>
          <span class="muted">{{ symmetric ? t("secret") : t("publicKey") }}</span>
          <label v-if="symmetric" class="check"><input v-model="secretIsBase64" type="checkbox" /> {{ t("secretBase64") }}</label>
          <span class="spacer" />
          <span :class="verifyClass" class="vstatus">{{ verifyText }}</span>
        </div>
        <textarea
          v-model="key"
          class="input mono key"
          spellcheck="false"
          autocomplete="off"
          :placeholder="symmetric ? t('secretPlaceholder') : t('pemPlaceholder')"
        />
      </div>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>

<style scoped>
.decoded {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px 12px 12px;
}
.badges {
  display: flex;
  gap: 6px;
}
.badge {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 10px;
  font-size: 12px;
  background: var(--soft);
  border: 1px solid var(--line);
}
.badge.ok {
  color: var(--ok);
}
.badge.danger {
  color: var(--danger);
}
.section-title {
  margin: 12px 0 6px;
}
.json {
  margin: 0;
  padding: 8px 10px;
  background: var(--soft);
  border-radius: 6px;
  white-space: pre-wrap;
  word-break: break-all;
  font: 12.5px/1.55 var(--mono);
}
.verify {
  padding: 8px 10px;
  gap: 6px;
  flex: none;
}
.vhead {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 12px;
}
.vstatus {
  max-width: 60%;
}
.key {
  width: 100%;
  height: 64px;
  resize: none;
  font: 12px/1.45 var(--mono);
}
</style>
