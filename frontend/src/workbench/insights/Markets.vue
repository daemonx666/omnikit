<script setup lang="ts">
import { ref } from "vue";
import { locale } from "../../i18n/i18n";
import { call, load, save } from "./api";
interface Quote {
  symbol: string;
  date: string;
  close: string;
}
const symbols = ref<string[]>(load("symbols", []));
const quotes = ref<Quote[]>(load("quotes", []));
const enabled = ref<boolean>(load("marketsEnabled", false));
const input = ref("");
const error = ref("");
const busy = ref(false);
const last = ref<string>(load("marketsUpdated", ""));
const zh = () => locale.value === "zh-CN";
function add() {
  const s = input.value.trim().toLowerCase();
  if (!/^[a-z0-9._-]{1,24}$/.test(s)) {
    error.value = zh() ? "代码格式无效" : "Invalid symbol";
    return;
  }
  if (!symbols.value.includes(s)) symbols.value.push(s);
  save("symbols", symbols.value);
  input.value = "";
  error.value = "";
}
function remove(s: string) {
  symbols.value = symbols.value.filter((x) => x !== s);
  quotes.value = quotes.value.filter((q) => q.symbol.toLowerCase() !== s);
  save("symbols", symbols.value);
  save("quotes", quotes.value);
}
function changeEnabled() {
  save("marketsEnabled", enabled.value);
}
async function refresh() {
  if (!enabled.value) return;
  busy.value = true;
  error.value = "";
  const r = await Promise.allSettled(symbols.value.map((s) => call<Quote>("Quote", s)));
  const q: Quote[] = [];
  const errors: string[] = [];
  r.forEach((x, i) => {
    if (x.status === "fulfilled") q.push(x.value);
    else errors.push(`${symbols.value[i]}: ${String(x.reason)}`);
  });
  if (q.length || !errors.length) {
    quotes.value = q;
    save("quotes", q);
    last.value = new Date().toISOString();
    save("marketsUpdated", last.value);
  }
  error.value = errors.join("\n");
  busy.value = false;
}
</script>
<template>
  <section class="markets">
    <label
      ><input v-model="enabled" type="checkbox" @change="changeEnabled" /> {{ zh() ? "启用行情" : "Enable market data" }}</label
    >
    <form @submit.prevent="add">
      <input v-model="input" :placeholder="zh() ? 'Stooq 代码，例如 aapl.us' : 'Stooq symbol, e.g. aapl.us'" /><button>
        {{ zh() ? "添加自选" : "Add symbol" }}</button
      ><button type="button" :disabled="!enabled || busy || !symbols.length" @click="refresh">
        {{ busy ? (zh() ? "刷新中…" : "Refreshing…") : zh() ? "刷新" : "Refresh" }}
      </button>
    </form>
    <p class="muted">
      {{ zh() ? "数据来源：Stooq。点击刷新时请求，行情可能延迟。" : "Source: Stooq. Fetched on refresh; quotes may be delayed." }}
      <span v-if="last">{{ new Date(last).toLocaleString() }}</span>
    </p>
    <p v-if="error" class="error">{{ error }}</p>
    <div v-for="s in symbols" :key="s" class="row">
      <strong>{{ s.toUpperCase() }}</strong
      ><span>{{ quotes.find((q) => q.symbol.toLowerCase() === s)?.close ?? "—" }}</span
      ><small>{{ quotes.find((q) => q.symbol.toLowerCase() === s)?.date ?? "" }}</small
      ><button @click="remove(s)">{{ zh() ? "移除" : "Remove" }}</button>
    </div>
    <p v-if="!symbols.length" class="muted">{{ zh() ? "添加代码建立自选列表。" : "Add symbols to your watchlist." }}</p>
  </section>
</template>
<style scoped>
.markets {
  min-width: 0;
  max-width: 900px;
}
form {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
input:not([type="checkbox"]) {
  min-width: 180px;
  flex: 1;
}
form {
  margin-top: 12px;
}
.muted,
small {
  color: var(--muted);
  font-size: 12px;
}
.row {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr auto;
  align-items: center;
  gap: 12px;
  padding: 14px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 8px;
  margin: 8px 0;
}
.error {
  color: var(--danger);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
