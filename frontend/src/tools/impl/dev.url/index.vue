<script setup lang="ts">
import { computed, ref } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { decode, encode, parseUrl, type Mode } from "./url";

const ID = "dev.url";
const { t, locale } = useToolI18n(messages);

const input = ref(takePendingInput(ID) ?? "");
const action = usePersisted<"encode" | "decode" | "parse">(ID, "action", "encode");
const mode = usePersisted<Mode>(ID, "mode", "component");

const codec = computed(() => {
  if (action.value === "parse" || !input.value) return null;
  return action.value === "encode" ? encode(input.value, mode.value) : decode(input.value, mode.value);
});
const parsed = computed(() => (action.value === "parse" && input.value.trim() ? parseUrl(input.value) : null));

const output = computed(() => (parsed.value?.ok ? parsed.value.value.href : (codec.value?.output ?? "")));
const failed = computed(() => (action.value === "parse" ? parsed.value?.ok === false : codec.value?.ok === false));
const status = computed(() => {
  if (parsed.value) return parsed.value.ok ? t("parsed", { n: parsed.value.value.params.length }) : t("invalid");
  const c = codec.value;
  if (!c) return "";
  if (!c.ok) return t("errSurrogate");
  if (action.value === "encode") return t("encoded", { n: c.output.length.toLocaleString(locale.value) });
  return c.malformed ? "⚠ " + t("decodedMalformed", { n: c.malformed }) : t("decoded");
});

const rows = computed(() => {
  const p = parsed.value;
  if (!p?.ok) return [];
  const v = p.value;
  const list: { label: string; value: string; extra?: string }[] = [
    { label: t("protocol"), value: v.protocol },
    { label: t("host"), value: v.hostname },
    { label: t("port"), value: v.port || t("defaultPort") },
    { label: t("path"), value: v.path, extra: v.pathDecoded !== v.path ? v.pathDecoded : undefined },
    { label: t("search"), value: v.search },
    { label: t("hash"), value: v.hash, extra: v.hashDecoded !== v.hash ? v.hashDecoded : undefined },
  ];
  if (v.username) list.push({ label: t("user"), value: v.username });
  if (v.password) list.push({ label: t("password"), value: v.password });
  if (v.origin) list.push({ label: t("origin"), value: v.origin });
  return list.filter((r) => r.value !== "" || r.label === t("path"));
});

const ACTIONS = [
  { v: "encode", key: "encode" },
  { v: "decode", key: "decode" },
  { v: "parse", key: "parse" },
] as const;
const MODES = [
  { v: "component", key: "component", hint: "componentHint" },
  { v: "uri", key: "uri", hint: "uriHint" },
  { v: "form", key: "form", hint: "formHint" },
] as const;
</script>

<template>
  <TextPanes
    v-model="input"
    :output="output"
    :status="status"
    :error="failed"
    :swap="action !== 'parse'"
    :placeholder="action === 'parse' ? t('emptyParse') : t('empty')"
    :mono="true"
    :wrap-output="true"
  >
    <template #options>
      <div class="seg">
        <button v-for="a in ACTIONS" :key="a.v" :class="{ on: action === a.v }" @click="action = a.v">{{ t(a.key) }}</button>
      </div>
      <div v-if="action !== 'parse'" class="seg">
        <button v-for="m in MODES" :key="m.v" :class="{ on: mode === m.v }" :title="t(m.hint)" @click="mode = m.v">{{ t(m.key) }}</button>
      </div>
    </template>
    <template v-if="action === 'parse'" #output>
      <div class="parsed">
        <template v-if="parsed?.ok">
          <table class="data">
            <tbody>
              <tr v-for="r in rows" :key="r.label">
                <th class="lab">{{ r.label }}</th>
                <td class="mono val">
                  {{ r.value }}
                  <div v-if="r.extra" class="muted">{{ t("decodedPath") }}: {{ r.extra }}</div>
                </td>
              </tr>
            </tbody>
          </table>
          <div class="section-title">{{ t("params") }}</div>
          <table v-if="parsed.value.params.length" class="data">
            <thead>
              <tr>
                <th class="num">#</th>
                <th>{{ t("key") }}</th>
                <th>{{ t("value") }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(p, i) in parsed.value.params" :key="i">
                <td class="num muted">{{ i + 1 }}</td>
                <td class="mono val">{{ p.key }}</td>
                <td class="mono val">{{ p.value }}</td>
                <td class="num"><CopyButton :text="p.value" /></td>
              </tr>
            </tbody>
          </table>
          <p v-else class="muted">{{ t("noParams") }}</p>
        </template>
      </div>
    </template>
    <template #footer>
      <p class="hint">{{ t("note") }}</p>
    </template>
  </TextPanes>
</template>

<style scoped>
.parsed {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 6px 10px 10px;
}
.lab {
  width: 90px;
  font-weight: 500;
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
  position: static;
  background: none;
}
.val {
  overflow-wrap: anywhere;
  word-break: break-all;
}
</style>
