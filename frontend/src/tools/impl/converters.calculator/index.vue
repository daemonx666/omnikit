<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import messages from "./messages";
import { formatResult, formatResultLocale, tryEvaluate, type CalcError } from "./calc";

const ID = "converters.calculator";
const { t, locale } = useToolI18n(messages);

interface Entry {
  expr: string;
  result: string;
}
const HISTORY_MAX = 50;
const history = usePersisted<Entry[]>(ID, "history", []);
const deg = usePersisted(ID, "deg", true);
const expr = ref("");
const input = ref<HTMLInputElement | null>(null);
let fresh = false; // the field shows a just-computed result

const ans = computed(() => {
  const h = history.value[0];
  return h ? Number(h.result) : undefined;
});
const outcome = computed(() => (expr.value.trim() ? tryEvaluate(expr.value, { deg: deg.value, ans: ans.value }) : null));
const preview = computed(() => (outcome.value?.ok ? formatResultLocale(outcome.value.value, locale.value) : ""));

function errorText(e: CalcError): string {
  switch (e.code) {
    case "syntax":
      return e.detail ? t("err_syntax", { detail: e.detail }) : t("err_syntaxEnd");
    case "divZero":
      return t("err_divZero");
    case "domain":
      return t("err_domain", { detail: e.detail || "—" });
    case "factorial":
      return t("err_factorial");
    case "overflow":
      return t("err_overflow");
    case "unknown":
      return t("err_unknown", { detail: e.detail });
    case "paren":
      return t("err_paren");
    default:
      return "";
  }
}

async function setExpr(next: string, caret?: number) {
  expr.value = next;
  await nextTick();
  const el = input.value;
  if (el) {
    el.focus();
    const c = caret ?? next.length;
    el.setSelectionRange(c, c);
  }
}

function insert(text: string, kind: "operand" | "operator" = "operand") {
  const el = input.value;
  if (fresh) {
    fresh = false;
    if (kind === "operand") {
      void setExpr(text);
      return;
    }
    void setExpr(expr.value + text);
    return;
  }
  const s = el?.selectionStart ?? expr.value.length;
  const e = el?.selectionEnd ?? s;
  void setExpr(expr.value.slice(0, s) + text + expr.value.slice(e), s + text.length);
}
function backspace() {
  fresh = false;
  const el = input.value;
  const s = el?.selectionStart ?? expr.value.length;
  const e = el?.selectionEnd ?? s;
  if (e > s) void setExpr(expr.value.slice(0, s) + expr.value.slice(e), s);
  else if (s > 0) void setExpr(expr.value.slice(0, s - 1) + expr.value.slice(s), s - 1);
}
function loadExpr(e: string) {
  fresh = false;
  void setExpr(e);
}
function clearAll() {
  fresh = false;
  void setExpr("");
}
function commit() {
  const o = outcome.value;
  if (!o || !o.ok) return;
  const result = formatResult(o.value);
  history.value = [{ expr: expr.value.trim(), result }, ...history.value].slice(0, HISTORY_MAX);
  fresh = true;
  void setExpr(result);
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Enter") {
    e.preventDefault();
    commit();
  } else if (e.key === "Escape") {
    clearAll();
  } else if (fresh && e.key.length === 1 && !e.ctrlKey && !e.metaKey) {
    // Typing after a result: operators continue it, anything else starts afresh.
    if (!/[+\-*/^%!×÷−]/.test(e.key)) expr.value = "";
    fresh = false;
  } else if (fresh && (e.key === "Backspace" || e.key === "Delete")) {
    fresh = false;
  }
}

const FN = (name: string, label = name) => ({ label, text: `${name}(`, kind: "operand" as const, cls: "fn" });
const OP = (label: string, text = label) => ({ label, text, kind: "operator" as const, cls: "op" });
const NUM = (label: string, text = label) => ({ label, text, kind: "operand" as const, cls: "" });
type Key = { label: string; text?: string; kind?: "operand" | "operator"; cls: string; action?: "bs" | "clear" | "eq" };
const KEYS: Key[] = [
  FN("sin"), FN("cos"), FN("tan"), FN("asin"), FN("acos"),
  FN("atan"), FN("sinh"), FN("cosh"), FN("tanh"), FN("exp"),
  FN("ln"), FN("log"), FN("log2"), FN("sqrt", "√"), FN("cbrt", "∛"),
  FN("abs"), FN("floor"), FN("ceil"), FN("round"), { label: "ans", text: "ans", kind: "operand", cls: "fn" },
  NUM("π"), NUM("e"), NUM("(", "("), OP(")"), OP("^"),
  NUM("7"), NUM("8"), NUM("9"), OP("÷"), { label: "⌫", cls: "op", action: "bs" },
  NUM("4"), NUM("5"), NUM("6"), OP("×"), { label: "C", cls: "op", action: "clear" },
  NUM("1"), NUM("2"), NUM("3"), OP("−"), OP("!"),
  NUM("0"), NUM("."), OP("%"), OP("+"), { label: "=", cls: "eq", action: "eq" },
];
function press(k: Key) {
  if (k.action === "bs") backspace();
  else if (k.action === "clear") clearAll();
  else if (k.action === "eq") commit();
  else insert(k.text ?? k.label, k.kind);
}
</script>

<template>
  <div class="calc">
    <div class="pane">
      <div class="top">
        <div class="seg" :aria-label="t('angle')">
          <button :class="{ on: deg }" @click="deg = true">DEG</button>
          <button :class="{ on: !deg }" @click="deg = false">RAD</button>
        </div>
        <span class="muted small">{{ deg ? t("deg") : t("rad") }}</span>
      </div>
      <input
        ref="input"
        v-model="expr"
        type="text"
        class="display mono"
        :placeholder="t('placeholder')"
        spellcheck="false"
        autocomplete="off"
        @keydown="onKey"
      />
      <div class="preview">
        <template v-if="outcome">
          <span v-if="outcome.ok" class="mono value selectable">= {{ preview }}</span>
          <span v-else class="danger small">{{ errorText(outcome.error) }}</span>
        </template>
      </div>
      <div class="keys">
        <button v-for="(k, i) in KEYS" :key="i" class="btn key" :class="k.cls" @click="press(k)">{{ k.label }}</button>
      </div>
    </div>

    <div class="pane">
      <div class="pane-head">
        <span>{{ t("history") }}</span>
        <span class="spacer"></span>
        <button class="btn" :disabled="!history.length" @click="history = []">{{ t("clearHistory") }}</button>
      </div>
      <div class="hist">
        <p v-if="!history.length" class="muted pad">{{ t("emptyHistory") }}</p>
        <ul v-else>
          <li v-for="(h, i) in history" :key="i">
            <button class="expr mono" :title="t('useExpr')" @click="loadExpr(h.expr)">{{ h.expr }}</button>
            <div class="res">
              <button class="mono r" :title="t('useResult')" @click="insert(h.result)">= {{ h.result }}</button>
              <CopyButton :text="h.result" />
            </div>
          </li>
        </ul>
      </div>
      <div class="notes">
        <p class="hint">{{ t("hint") }}</p>
        <p class="hint">{{ t("funcs") }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.top {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.small {
  font-size: 12px;
}
.display {
  width: 100%;
  font-size: 16px;
  padding: 8px 10px;
}
.preview {
  min-height: 34px;
  display: flex;
  align-items: center;
  padding: 2px 2px 4px;
}
.value {
  font-size: 20px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.keys {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 5px;
}
.key {
  padding: 0;
  height: 32px;
  font-size: 13px;
}
.key.fn {
  color: var(--muted);
  font-size: 12px;
}
.key.op {
  background: var(--soft);
}
.key.eq {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}
.calc > .pane:last-child {
  padding: 0;
}
.hist {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.hist ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
.hist li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 6px 12px;
  border-bottom: 1px solid var(--line);
}
.expr,
.r {
  border: 0;
  background: none;
  padding: 0;
  text-align: left;
  overflow-wrap: anywhere;
}
.expr {
  color: var(--muted);
  min-width: 0;
}
.res {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}
.r {
  font-weight: 600;
}
.expr:hover,
.r:hover {
  color: var(--accent);
}
.pad {
  padding: 12px;
}
.notes {
  border-top: 1px solid var(--line);
  padding: 8px 12px;
  display: grid;
  gap: 4px;
}
</style>
