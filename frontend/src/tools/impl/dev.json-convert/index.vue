<script setup lang="ts">
import { computed, ref, watch } from "vue";
import TextPanes from "../../toolkit/TextPanes.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { takePendingInput } from "../../../stores/handoff";
import messages from "./messages";
import { convert, FORMATS, type Converted, type Format, type Options } from "./convert";

const ID = "dev.json-convert";
const { t } = useToolI18n(messages);

const SAMPLES: Record<Format, string> = {
  json: '{"name":"OmniKit","version":"0.1.0","tags":["dev","local"],"author":{"name":"小明","active":true}}',
  yaml: "name: OmniKit\nversion: 0.1.0\ntags:\n  - dev\n  - local\nauthor:\n  name: 小明\n  active: true",
  toml: 'name = "OmniKit"\nversion = "0.1.0"\ntags = ["dev", "local"]\n\n[author]\nname = "小明"\nactive = true',
  xml: '<project version="0.1.0"><name>OmniKit</name><tags><tag>dev</tag><tag>local</tag></tags></project>',
  csv: "id,name,active\n1,小明,true\n2,\"Li, Wei\",false",
};

const from = usePersisted<Format>(ID, "from", "json");
const to = usePersisted<Format>(ID, "to", "yaml");
const indent = usePersisted<Options["indent"]>(ID, "indent", 2);
const inferTypes = usePersisted(ID, "inferTypes", true);
const expandKeys = usePersisted(ID, "expandKeys", false);
const input = ref(takePendingInput(ID) ?? "");

const result = ref<Converted>({ ok: true, output: "" });
let seq = 0;
watch(
  [input, from, to, indent, inferTypes, expandKeys],
  async () => {
    const my = ++seq;
    const r = await convert(from.value, to.value, input.value, {
      indent: indent.value,
      inferTypes: inferTypes.value,
      expandKeys: expandKeys.value,
    });
    if (my === seq) result.value = r;
  },
  { immediate: true },
);

const label = (f: Format) => f.toUpperCase();
const output = computed(() => result.value.output);
const status = computed(() => {
  const r = result.value;
  if (r.ok) return output.value ? t("ok", { from: label(from.value), to: label(to.value), n: output.value.length.toLocaleString() }) : "";
  const e = r.error!;
  if (r.stage === "stringify") return t("writeFailed", { format: label(to.value), message: e.message });
  const format = label(from.value);
  if (e.line && e.column) return t("parseFailedAt", { format, line: e.line, column: e.column, message: e.message });
  if (e.line) return t("parseFailedLine", { format, line: e.line, message: e.message });
  return t("parseFailed", { format, message: e.message });
});

function swapFormats() {
  const out = output.value;
  [from.value, to.value] = [to.value, from.value];
  if (out) input.value = out;
}
const INDENTS: { v: Options["indent"]; label: string }[] = [
  { v: 2, label: "2" },
  { v: 4, label: "4" },
  { v: "tab", label: "Tab" },
];
</script>

<template>
  <TextPanes
    v-model="input"
    :output="output"
    :status="status"
    :error="!result.ok"
    :sample="SAMPLES[from]"
    :placeholder="t('empty', { format: label(from) })"
    :swap="false"
    :output-label="label(to)"
    :input-label="label(from)"
  >
    <template #options>
      <span class="muted">{{ t("from") }}</span>
      <div class="seg">
        <button v-for="f in FORMATS" :key="f" :class="{ on: from === f }" @click="from = f">{{ label(f) }}</button>
      </div>
      <button class="btn" :title="t('swapFormats')" @click="swapFormats">⇄</button>
      <span class="muted">{{ t("to") }}</span>
      <div class="seg">
        <button v-for="f in FORMATS" :key="f" :class="{ on: to === f }" @click="to = f">{{ label(f) }}</button>
      </div>
      <span class="muted">{{ t("indent") }}</span>
      <div class="seg">
        <button v-for="o in INDENTS" :key="String(o.v)" :class="{ on: indent === o.v }" @click="indent = o.v">{{ o.label }}</button>
      </div>
      <label v-if="from === 'csv'" class="check"><input v-model="inferTypes" type="checkbox" /> {{ t("inferTypes") }}</label>
      <label v-if="from === 'csv'" class="check"><input v-model="expandKeys" type="checkbox" /> {{ t("expandKeys") }}</label>
    </template>
    <template #footer>
      <p v-if="to === 'csv'" class="hint">{{ t("csvNote") }}</p>
      <p v-else-if="from === 'xml' || to === 'xml'" class="hint">{{ t("xmlNote") }}</p>
    </template>
  </TextPanes>
</template>
