<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import CopyButton from "../../toolkit/CopyButton.vue";
import messages from "./messages";
import { FLAG_CHARS, lineColumn, segments, type MatchInfo } from "./matcher";
import { runInWorker, stopWorker, TIMEOUT_MS, type ClientResponse } from "./client";
import { LIBRARY } from "./patterns";

const ID = "dev.regex";
const { t, locale } = useToolI18n(messages);
const MAX_ROWS = 500;

const pattern = usePersisted(ID, "pattern", "");
const flags = usePersisted(ID, "flags", "g");
const text = ref("");
const replacement = ref("");
const libraryChoice = ref("");

const response = ref<ClientResponse | null>(null);
const running = ref(false);
let seq = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
watch(
  [pattern, flags, text, replacement],
  () => {
    clearTimeout(timer);
    const my = ++seq;
    if (!pattern.value) {
      response.value = null;
      running.value = false;
      return;
    }
    running.value = true;
    timer = setTimeout(async () => {
      const r = await runInWorker({ pattern: pattern.value, flags: flags.value, text: text.value, replacement: replacement.value });
      if (my === seq) {
        response.value = r;
        running.value = false;
      }
    }, 150);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(timer);
  stopWorker();
});

const result = computed(() => (response.value && response.value.ok ? response.value : null));
const matches = computed<MatchInfo[]>(() => result.value?.matches ?? []);
const segs = computed(() => segments(text.value, matches.value));
const status = computed(() => {
  const r = response.value;
  if (!pattern.value) return "";
  if (!r) return running.value ? t("running") : "";
  if (r.ok) {
    return r.truncated ? t("countTruncated", { n: r.matches.length.toLocaleString(locale.value) }) : t("count", { n: r.matches.length.toLocaleString(locale.value) });
  }
  if ("timeout" in r) return t("timeout", { ms: TIMEOUT_MS });
  return t("invalid", { message: r.error });
});
const failed = computed(() => !!response.value && !response.value.ok);

function toggleFlag(f: string) {
  flags.value = flags.value.includes(f) ? flags.value.replace(f, "") : FLAG_CHARS.filter((c) => c === f || flags.value.includes(c)).join("");
}
function pickLibrary() {
  const p = LIBRARY.find((x) => x.id === libraryChoice.value);
  libraryChoice.value = "";
  if (!p) return;
  pattern.value = p.pattern;
  flags.value = p.flags;
  if (!text.value.trim()) text.value = p.sample;
}
const pos = (m: MatchInfo) => {
  const lc = lineColumn(text.value, m.index);
  return t("lineCol", lc);
};
const FLAG_TIPS: Record<string, "flagG" | "flagI" | "flagM" | "flagS" | "flagU" | "flagY"> = {
  g: "flagG",
  i: "flagI",
  m: "flagM",
  s: "flagS",
  u: "flagU",
  y: "flagY",
};
</script>

<template>
  <div class="tool-page">
    <div class="opts-row">
      <div class="pattern-box">
        <span class="slash">/</span>
        <input v-model="pattern" type="text" class="mono pattern" spellcheck="false" autocomplete="off" :placeholder="t('patternPlaceholder')" />
        <span class="slash">/</span>
        <span class="mono flags-text">{{ flags }}</span>
      </div>
      <div class="seg" role="group" :aria-label="t('flags')">
        <button v-for="f in FLAG_CHARS" :key="f" class="mono" :class="{ on: flags.includes(f) }" :title="t(FLAG_TIPS[f])" @click="toggleFlag(f)">{{ f }}</button>
      </div>
      <select v-model="libraryChoice" @change="pickLibrary">
        <option value="">{{ t("library") }}</option>
        <option v-for="p in LIBRARY" :key="p.id" :value="p.id">{{ p.name[locale] }}</option>
      </select>
    </div>
    <div v-if="status" class="status-line" :class="failed ? 'danger' : 'ok'">{{ status }}</div>

    <div class="cols">
      <div class="pane">
        <div class="pane-head">
          {{ t("testText") }}<span class="spacer" />
          <button class="icon-btn" :disabled="!pattern" @click="text = (LIBRARY.find((p) => p.pattern === pattern)?.sample ?? text)">{{ t("sample") }}</button>
          <button class="icon-btn" :disabled="!text" @click="text = ''">{{ t("clear") }}</button>
        </div>
        <textarea v-model="text" class="mono grow" spellcheck="false" autocomplete="off" :placeholder="t('textPlaceholder')" />
        <div class="repl">
          <div class="muted small">{{ t("replacement") }}</div>
          <input v-model="replacement" type="text" class="mono" spellcheck="false" :placeholder="t('replacementPlaceholder')" />
          <div class="small muted rhead">
            {{ t("replaceResult") }}<span class="spacer" /><CopyButton v-if="result" :text="result.replaced" />
          </div>
          <pre class="replaced mono selectable">{{ result?.replaced ?? "" }}</pre>
        </div>
      </div>

      <div class="right">
        <div class="pane">
          <div class="pane-head">{{ t("highlight") }}</div>
          <pre class="hl mono selectable"><template v-for="(s, i) in segs" :key="i"><mark v-if="s.match >= 0" :class="'m' + (s.match % 2)">{{ s.text }}</mark><template v-else>{{ s.text }}</template></template></pre>
        </div>
        <div class="pane">
          <div class="pane-head">{{ t("matches") }}</div>
          <div class="list">
            <table v-if="matches.length" class="data">
              <thead>
                <tr>
                  <th class="num">{{ t("colIndex") }}</th>
                  <th>{{ t("colPosition") }}</th>
                  <th>{{ t("colValue") }}</th>
                  <th>{{ t("colGroups") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(m, i) in matches.slice(0, MAX_ROWS)" :key="i">
                  <td class="num muted">{{ i + 1 }}</td>
                  <td class="muted nowrap">{{ m.index }}–{{ m.end }}<div class="small">{{ pos(m) }}</div></td>
                  <td class="mono val"><span v-if="m.value === ''" class="muted">{{ t("emptyMatch") }}</span><template v-else>{{ m.value }}</template></td>
                  <td class="mono val">
                    <div v-for="g in m.groups" :key="g.n" class="grp">
                      <span class="muted">{{ g.name ? g.name : "$" + g.n }}</span>
                      <template v-if="g.value === undefined"> <i class="muted">{{ t("unmatched") }}</i></template>
                      <template v-else> = {{ g.value }}<span v-if="g.start !== undefined" class="muted"> [{{ g.start }}–{{ g.end }}]</span></template>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-else-if="result" class="muted pad">{{ t("noMatch") }}</p>
            <p v-if="matches.length > MAX_ROWS" class="hint pad">{{ t("moreRows", { n: MAX_ROWS }) }}</p>
          </div>
        </div>
      </div>
    </div>
    <p class="hint">{{ t("note") }}</p>
  </div>
</template>

<style scoped>
.pattern-box {
  flex: 1;
  min-width: 260px;
  display: flex;
  align-items: center;
  gap: 4px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 0 8px;
}
.pattern {
  flex: 1;
  min-width: 0;
  border: 0 !important;
  background: transparent !important;
  outline: none;
  padding: 5px 2px !important;
}
.slash,
.flags-text {
  color: var(--muted);
}
.status-line {
  font-size: 12px;
  margin-top: -6px;
}
.cols {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.right {
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-rows: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}
.grow {
  flex: 1;
  min-height: 0;
  resize: none;
  border: 0;
  outline: none;
  background: transparent;
  padding: 10px 12px;
  font: 12.5px/1.55 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
.repl {
  border-top: 1px solid var(--line);
  padding: 8px 12px 10px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.repl input {
  width: 100%;
}
.rhead {
  display: flex;
  align-items: center;
}
.small {
  font-size: 11px;
}
.replaced {
  margin: 0;
  height: 64px;
  overflow: auto;
  padding: 6px 8px;
  background: var(--soft);
  border-radius: 6px;
  font: 12.5px/1.5 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
.hl {
  flex: 1;
  min-height: 0;
  margin: 0;
  overflow: auto;
  padding: 10px 12px;
  font: 12.5px/1.55 var(--mono);
  white-space: pre-wrap;
  word-break: break-word;
}
mark {
  color: inherit;
  border-radius: 3px;
  padding: 0;
}
mark.m0 {
  background: color-mix(in srgb, var(--accent) 28%, transparent);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--accent) 55%, transparent);
}
mark.m1 {
  background: color-mix(in srgb, var(--ok) 28%, transparent);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--ok) 55%, transparent);
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.val {
  overflow-wrap: anywhere;
  word-break: break-all;
}
.nowrap {
  white-space: nowrap;
}
.grp {
  line-height: 1.4;
}
.pad {
  padding: 8px 12px;
  margin: 0;
}
</style>
