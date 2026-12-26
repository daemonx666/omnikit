<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted } from "vue";
import { Browser, Call } from "@wailsio/runtime";
import { locale } from "../../i18n/i18n";
import { capture } from "../store";
import { call, load, save, type Article } from "./api";
const zh = () => locale.value === "zh-CN";
const cacheEnabled = ref<boolean>(load("newsCacheEnabled", false));
const auto = ref<boolean>(load("newsAuto", false));
const interval = ref<number>(load("newsInterval", 30));
let timer: ReturnType<typeof setInterval> | undefined;
const feeds = ref<string[]>(load("feeds", []));
const articles = ref<Article[]>(cacheEnabled.value ? load("articles", []) : []);
const keywords = ref<string>(load("keywords", ""));
const address = ref("");
const error = ref("");
const busy = ref(false);
const summary = ref("");
const summarizing = ref(false);
const last = ref<string>(load("newsUpdated", ""));
const shown = computed(() => {
  const words = keywords.value
    .toLowerCase()
    .split(/[,，\n]/)
    .map((x) => x.trim())
    .filter(Boolean);
  return words.length
    ? articles.value.filter((a) => words.some((w) => (a.title + " " + a.description).toLowerCase().includes(w)))
    : articles.value;
});
function add() {
  const u = address.value.trim();
  try {
    const p = new URL(u);
    if (!["http:", "https:"].includes(p.protocol) || p.username || p.password) throw Error();
    if (!feeds.value.includes(u)) feeds.value.push(u);
    save("feeds", feeds.value);
    address.value = "";
  } catch {
    error.value = zh() ? "请输入有效的 HTTP(S) 地址" : "Enter a valid HTTP(S) URL";
  }
}
function remove(feed: string) {
  feeds.value = feeds.value.filter((x) => x !== feed);
  save("feeds", feeds.value);
}
async function refresh() {
  busy.value = true;
  error.value = "";
  const results = await Promise.allSettled(feeds.value.map((f) => call<Article[]>("Feed", f)));
  const items: Article[] = [];
  const failures: string[] = [];
  results.forEach((r, i) => {
    if (r.status === "fulfilled") items.push(...r.value);
    else failures.push(`${feeds.value[i]}: ${String(r.reason)}`);
  });
  if (items.length || !failures.length) {
    articles.value = items;
    if (cacheEnabled.value) save("articles", items);
    last.value = new Date().toISOString();
    if (cacheEnabled.value) save("newsUpdated", last.value);
  }
  error.value = failures.join("\n");
  busy.value = false;
}
function open(link: string) {
  try {
    const u = new URL(link);
    if (["http:", "https:"].includes(u.protocol) && !u.username && !u.password) void Browser.OpenURL(u.href);
  } catch {
    /* ignore invalid links */
  }
}
async function bookmark(a: Article, kind: "inbox" | "note") {
  if (!a.link) return;
  error.value = "";
  try {
    const text = await call<string>("ArticleText", a.link);
    await capture(kind, a.title, `${a.link}\n\n${text}`);
  } catch (e) {
    error.value = String(e);
  }
}
async function summarize(items: Article[]) {
  if (!items.length) return;
  summarizing.value = true;
  error.value = "";
  summary.value = "";
  try {
    const content = items
      .slice(0, 40)
      .map((a) => `${a.title}\n${a.description.slice(0, 1500)}\n${a.link}`)
      .join("\n\n")
      .slice(0, 30000);
    const result = await Call.ByName("github.com/daemonx666/omnikit/internal/ai.Service.AIComplete", {
      toolId: "",
      model: { provider: "", model: "" },
      system: zh() ? "请客观概括以下资讯，并指出不确定之处。" : "Summarize these articles objectively and note uncertainty.",
      messages: [{ role: "user", content: [{ type: "text", text: content }] }],
      maxTokens: 1200,
    });
    summary.value = result.text;
  } catch (e) {
    error.value = String(e);
  } finally {
    summarizing.value = false;
  }
}
function updateKeywords() {
  save("keywords", keywords.value);
}
function schedule() {
  if (timer) clearInterval(timer);
  timer = undefined;
  save("newsAuto", auto.value);
  save("newsInterval", interval.value);
  if (auto.value) {
    const minutes = Math.min(1440, Math.max(5, Number(interval.value) || 30));
    interval.value = minutes;
    timer = setInterval(() => {
      if (!busy.value && feeds.value.length) void refresh();
    }, minutes * 60000);
  }
}
function cacheSetting() {
  save("newsCacheEnabled", cacheEnabled.value);
  if (cacheEnabled.value) {
    save("articles", articles.value);
    save("newsUpdated", last.value);
  }
}
onMounted(schedule);
onUnmounted(() => {
  if (timer) clearInterval(timer);
});
watch([auto, interval], schedule);
function summarizeDay() {
  const now = Date.now();
  const recent = shown.value.filter((a) => {
    const t = Date.parse(a.published);
    return Number.isFinite(t) && t <= now && now - t <= 86400000;
  });
  if (!recent.length) {
    error.value = zh() ? "最近 24 小时没有带有效发布时间的资讯" : "No articles with a valid publication time in the last 24 hours";
    return;
  }
  void summarize(recent);
}
</script>
<template>
  <section class="news">
    <div class="settings">
      <form @submit.prevent="add">
        <input v-model="address" :placeholder="zh() ? 'RSS / Atom 订阅地址' : 'RSS / Atom feed URL'" /><button>
          {{ zh() ? "添加" : "Add" }}
        </button>
      </form>
      <div class="feeds">
        <span v-for="feed in feeds" :key="feed"
          >{{ feed }} <button :aria-label="zh() ? '移除订阅' : 'Remove feed'" @click="remove(feed)">×</button></span
        >
      </div>
      <div class="actions">
        <input
          v-model="keywords"
          :placeholder="zh() ? '关注关键词，用逗号分隔' : 'Keywords, separated by commas'"
          @change="updateKeywords"
        /><button :disabled="busy || !feeds.length" @click="refresh">
          {{ busy ? (zh() ? "刷新中…" : "Refreshing…") : zh() ? "刷新订阅" : "Refresh feeds" }}</button
        ><button :disabled="summarizing || !shown.length" @click="summarize(shown)">
          {{ zh() ? "摘要当前列表" : "Summarize list" }}</button
        ><button :disabled="summarizing || !shown.length" @click="summarizeDay">
          {{ zh() ? "近 24 小时摘要" : "Last 24 hours summary" }}
        </button>
      </div>
      <div class="actions options">
        <label><input v-model="auto" type="checkbox" /> {{ zh() ? "自动刷新" : "Auto refresh" }}</label
        ><label
          >{{ zh() ? "间隔（分钟）" : "Interval (minutes)" }}
          <input v-model.number="interval" type="number" min="5" max="1440" :disabled="!auto" /></label
        ><label
          ><input v-model="cacheEnabled" type="checkbox" @change="cacheSetting" />
          {{ zh() ? "本地缓存新闻" : "Cache articles locally" }}</label
        >
      </div>
      <small>{{
        zh()
          ? "自动刷新仅在本页面打开时运行；摘要会将所选内容发送给已配置的 AI 服务。"
          : "Auto refresh runs only while this page is open. Summaries send selected content to your configured AI provider."
      }}</small
      ><small v-if="last">{{ zh() ? "缓存更新" : "Cache updated" }}: {{ new Date(last).toLocaleString() }}</small>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div v-if="summary" class="summary">
      <strong>{{ zh() ? "AI 摘要" : "AI summary" }}</strong>
      <p>{{ summary }}</p>
    </div>
    <p v-if="!shown.length" class="muted">{{ zh() ? "暂无资讯，添加订阅后点击刷新。" : "No articles. Add a feed and refresh." }}</p>
    <article v-for="(a, i) in shown" :key="a.link + '-' + i">
      <div class="meta">{{ a.source }} · {{ a.published }}</div>
      <button class="title" :disabled="!a.link" @click="open(a.link)">{{ a.title || (zh() ? "无标题" : "Untitled") }}</button>
      <p>{{ a.description }}</p>
      <div class="actions">
        <button @click="bookmark(a, 'inbox')">{{ zh() ? "抓取正文并稍后阅读" : "Fetch and read later" }}</button
        ><button :disabled="!a.link" @click="bookmark(a, 'note')">
          {{ zh() ? "抓取正文存入知识库" : "Fetch to knowledge base" }}</button
        ><button :disabled="summarizing" @click="summarize([a])">{{ zh() ? "摘要" : "Summarize" }}</button>
      </div>
    </article>
  </section>
</template>
<style scoped>
.news {
  min-width: 0;
  max-width: 1000px;
}
.settings,
.summary,
article {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 14px;
  margin-bottom: 12px;
}
form,
.actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
input {
  min-width: 160px;
  flex: 1;
}
button {
  cursor: pointer;
}
.options {
  margin-top: 10px;
  align-items: center;
  font-size: 12px;
}
.options input[type="checkbox"] {
  min-width: 0;
}
.options input[type="number"] {
  min-width: 0;
  width: 65px;
}
.feeds {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 8px 0;
}
.feeds span {
  font-size: 12px;
  background: var(--soft);
  padding: 3px 6px;
  border-radius: 5px;
  overflow-wrap: anywhere;
}
.feeds button {
  border: 0;
  background: none;
  color: var(--muted);
}
small {
  display: block;
  color: var(--muted);
  margin-top: 8px;
}
.meta,
.muted {
  color: var(--muted);
  font-size: 12px;
}
.title {
  border: 0;
  padding: 5px 0;
  background: none;
  color: var(--text);
  font-size: 16px;
  font-weight: 600;
  text-align: left;
}
.title:hover {
  color: var(--accent);
}
article p {
  color: var(--muted);
  font-size: 13px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 5em;
  overflow: hidden;
}
.summary p,
.error {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.error {
  color: var(--danger);
}
</style>
