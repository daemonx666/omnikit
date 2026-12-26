<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Browser } from "@wailsio/runtime";
import Icon from "../Icon.vue";
import { useConfirmation } from "../../components/confirmation";
import { saveFile } from "../../tools/toolkit/file";
import { httpsURL, wikiTitles } from "./links";
import { records, entry, persist, editEntry, openReview, convert, call, lang, say, type Entry } from "../store";
import { pickFiles, openPath } from "../../tools/toolkit/files";
import { completeAI, userMessage } from "../../tools/toolkit/ai";
import { loadMarkdown, type MarkdownLib } from "../../tools/impl/text.markdown/render";
const route = useRoute(),
  router = useRouter();
const query = ref(""),
  section = ref("all"),
  tag = ref(""),
  currentId = ref(""),
  focus = ref(false),
  editing = ref(false),
  draft = ref(""),
  busy = ref(false),
  error = ref(""),
  markdown = ref<MarkdownLib>(),
  progress = ref(0),
  tagText = ref("");
const notes = computed(() => records.value.filter((e) => e.kind === "note" && !e.archived));
const archived = computed(() => records.value.filter((e) => e.kind === "note" && e.archived));
const current = computed(() => records.value.find((e) => e.id === currentId.value && e.kind === "note"));
const tags = computed(() =>
  Array.from(
    new Set<string>(
      notes.value.flatMap((e) =>
        Array.isArray(e.data.tags) ? e.data.tags.filter((x: unknown): x is string => typeof x === "string") : [],
      ),
    ),
  ).sort((a, b) => a.localeCompare(b)),
);
const filtered = computed(() => {
  const all = section.value === "archive" ? archived.value : notes.value,
    q = query.value.trim().toLocaleLowerCase();
  return all
    .filter((e) => {
      const f = String(e.data.format || "note");
      if (section.value === "shelf" && !["book", "article", "document"].includes(f)) return false;
      if (section.value === "later" && !e.data.readLater) return false;
      if (section.value === "favorites" && !e.data.favorite) return false;
      if (section.value === "review" && (!e.dueAt || e.dueAt > Date.now())) return false;
      if (tag.value && !(e.data.tags || []).includes(tag.value)) return false;
      return !q || [e.title, e.body, (e.data.tags || []).join(" ")].join("\n").toLocaleLowerCase().includes(q);
    })
    .sort((a, b) => (section.value === "review" ? a.dueAt - b.dueAt : b.updatedAt - a.updatedAt));
});
const reviewLogs = computed(() => records.value.filter((e) => e.kind === "log" && e.data.action === "review"));
const reviewDue = computed(() =>
  notes.value.filter((e) => e.dueAt && e.dueAt <= Date.now()).sort((a, b) => a.dueAt - b.dueAt),
);
const outgoing = computed(() => {
  const text = current.value?.body || "";
  const names = wikiTitles(text);
  return notes.value.filter((n) => names.includes(n.title));
});
const backlinks = computed(() =>
  current.value
    ? notes.value.filter((n) => n.id !== current.value!.id && wikiTitles(n.body).includes(current.value!.title))
    : [],
);
const html = computed(() => {
  if (!markdown.value || !current.value) return "";
  const text = current.value.body.replace(
    /\[\[([^\]\n]+)\]\]/g,
    (_, name: string) => `[${name.replace(/[\[\]]/g, "")}](#wb-note=${encodeURIComponent(name.trim())})`,
  );
  return markdown.value.render(text, { remoteImages: false }).replace(/<img\b[^>]*>/gi, "");
});
const ask = useConfirmation();
const savingBody = ref(false);
const unsaved = computed(() => editing.value && draft.value !== current.value?.body);
async function allowDiscard() {
  if (savingBody.value) return false;
  return (
    !unsaved.value ||
    (await ask(
      lang("这篇笔记的正文尚未保存。确定放弃修改？", "This note has unsaved text. Discard the changes?"),
      lang("放弃修改", "Discard changes"),
      true,
    ))
  );
}
async function cancelEditing() {
  if (await allowDiscard()) editing.value = false;
}
const unguard = router.beforeEach((to, from) => {
  if (from.path !== "/workspace/notes" || !editing.value) return;
  if (to.path === from.path && to.query.item === from.query.item && !to.query.edit && !to.query.new) return;
  return allowDiscard();
});
onBeforeUnmount(unguard);
function select(id: string) {
  if (currentId.value === id) return;
  void router.replace({ path: "/workspace/notes", query: { ...route.query, item: id } });
}
watch(
  () => route.query.item,
  (id) => {
    if (route.path !== "/workspace/notes") return;
    const next = typeof id === "string" ? id : "";
    if (next === currentId.value) return;
    editing.value = false;
    currentId.value = next;
  },
  { immediate: true },
);
watch(current, (e) => {
  progress.value = Number(e?.data.progress) || 0;
  tagText.value = Array.isArray(e?.data.tags) ? e.data.tags.join(", ") : "";
});
onMounted(async () => {
  try {
    markdown.value = await loadMarkdown();
  } catch (e) {
    error.value = String(e);
  }
});
async function patchData(data: Record<string, unknown>) {
  if (!current.value) return;
  try {
    await persist({ ...current.value, data: { ...current.value.data, ...data } });
  } catch (e) {
    error.value = String(e);
  }
}
function beginEdit() {
  if (!current.value) return;
  draft.value = current.value.body;
  editing.value = true;
}
async function saveBody() {
  if (!current.value || savingBody.value) return;
  const note = current.value,
    text = draft.value;
  savingBody.value = true;
  try {
    await persist({ ...note, body: text });
    if (currentId.value === note.id && draft.value === text) editing.value = false;
  } catch (e) {
    error.value = String(e);
  } finally {
    savingBody.value = false;
  }
}
async function importDocument() {
  try {
    const [path] = await pickFiles({
      exts: ["md", "markdown", "txt", "pdf", "docx", "html", "htm"],
      multiple: false,
      title: lang("导入文档", "Import document"),
    });
    if (!path) return;
    busy.value = true;
    const doc = await call<Entry>("Document", path);
    const saved = await persist(entry("note", doc.title, { body: doc.body, data: { ...doc.data, format: "document" } }));
    select(saved.id);
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function exportNote() {
  const e = current.value;
  if (!e || busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    const name = (e.title.replace(/[\\/:*?"<>|]/g, "_").slice(0, 96) || "note") + ".md";
    const path = await saveFile(name, `# ${e.title}\n\n${editing.value ? draft.value : e.body}`);
    if (path) say(lang("笔记已导出", "Note exported"));
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function openSource(source: string) {
  try {
    const u = httpsURL(source);
    if (!u) throw Error();
    await Browser.OpenURL(u);
  } catch {
    if (/^(\/|[A-Za-z]:[\\/])/.test(source)) {
      if (
        await ask(
          lang("使用默认应用打开本机文件？\n", "Open this local file with its default app?\n") + source,
          lang("打开文件", "Open file"),
        )
      )
        openPath(source);
      return;
    }
    error.value = lang(
      "仅可打开 HTTPS 链接或确认后的本机文件。",
      "Only HTTPS links or confirmed local files can be opened.",
    );
  }
}
function previewClick(event: MouseEvent) {
  const a = (event.target as HTMLElement).closest("a");
  if (!a) return;
  event.preventDefault();
  const href = a.getAttribute("href") || "";
  if (href.startsWith("#wb-note=")) {
    const title = decodeURIComponent(href.slice(9));
    const found = notes.value.find((n) => n.title === title);
    if (found) select(found.id);
    else error.value = lang("未找到链接的笔记", "Linked note not found");
    return;
  }
  try {
    const u = httpsURL(href);
    if (u) void Browser.OpenURL(u);
    else error.value = lang("只允许打开 HTTPS 链接", "Only HTTPS links can be opened");
  } catch {
    error.value = lang("无效链接", "Invalid link");
  }
}
async function summary() {
  const e = current.value;
  if (
    !e ||
    !(await ask(
      lang("将此笔记内容发送给已配置的 AI 模型生成摘要？", "Send this note to the configured AI model for a summary?"),
    ))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    const result = await completeAI({
      toolId: "ai.chat",
      system: "Summarize the supplied note accurately. Do not invent facts.",
      messages: [userMessage(e.body)],
    });
    if (!result.text.trim()) throw Error("Empty AI response");
    const saved = await persist(
      entry("note", `${lang("摘要", "Summary")} · ${e.title}`, {
        body: result.text,
        data: { format: "summary", sourceId: e.id },
      }),
    );
    select(saved.id);
  } catch (err) {
    error.value = String(err);
  } finally {
    busy.value = false;
  }
}
async function archive() {
  const e = current.value;
  if (!e) return;
  try {
    await persist({
      ...e,
      archived: !e.archived,
      nextAt: e.archived && e.data.remind && e.dueAt > Date.now() ? e.dueAt : 0,
    });
  } catch (err) {
    error.value = String(err);
  }
}
</script>
<template>
  <div class="knowledge" :class="{ focused: focus }">
    <aside class="side card">
      <div class="side-title">
        <div>
          <h2>{{ lang("知识库", "Knowledge") }}</h2>
          <small>{{ notes.length }} {{ lang("篇内容", "items") }}</small>
        </div>
        <button class="btn primary" @click="editEntry('note')">
          <Icon name="plus" :size="15" /> {{ lang("新建", "New") }}
        </button>
      </div>
      <div class="search">
        <Icon name="search" :size="16" /><input
          v-model="query"
          :placeholder="lang('搜索标题、正文、标签', 'Search titles, text, tags')"
        />
      </div>
      <nav class="filters">
        <button
          v-for="s in [
            { id: 'all', zh: '全部', en: 'All' },
            { id: 'shelf', zh: '书架', en: 'Bookshelf' },
            { id: 'later', zh: '稍后阅读', en: 'Read later' },
            { id: 'favorites', zh: '收藏', en: 'Favorites' },
            { id: 'review', zh: '待回顾', en: 'Review' },
            { id: 'archive', zh: '归档', en: 'Archive' },
          ]"
          :key="s.id"
          :class="{ active: section === s.id }"
          @click="section = s.id"
        >
          {{ lang(s.zh, s.en) }} <span v-if="s.id === 'review'">{{ reviewDue.length }}</span>
        </button>
      </nav>
      <select v-model="tag" :aria-label="lang('标签筛选', 'Filter by tag')">
        <option value="">{{ lang("所有标签", "All tags") }}</option>
        <option v-for="x in tags" :key="x">{{ x }}</option>
      </select>
      <div class="list">
        <button
          v-for="n in filtered"
          :key="n.id"
          class="note-row"
          :class="{ selected: n.id === currentId }"
          @click="select(n.id)"
        >
          <span class="row-title">{{ n.title }} <span v-if="n.data.favorite">★</span></span
          ><small>{{ n.data.format || "note" }} · {{ new Date(n.updatedAt).toLocaleDateString() }}</small
          ><span class="snippet">{{ n.body.slice(0, 100) }}</span>
        </button>
        <p v-if="!filtered.length" class="empty">{{ lang("没有匹配内容", "No matching items") }}</p>
      </div>
      <div class="side-footer">
        <button class="btn" :disabled="busy" @click="importDocument">
          <Icon name="import" :size="15" /> {{ lang("导入文档", "Import") }}</button
        ><small
          >{{ lang("已回顾", "Reviews") }} {{ reviewLogs.length }} · {{ lang("待回顾", "Due") }}
          {{ reviewDue.length }}</small
        >
      </div>
    </aside>
    <main class="reader card">
      <div v-if="!current" class="empty-state">
        <Icon name="book-open" :size="32" />
        <h2>{{ lang("选择一篇内容", "Select an item") }}</h2>
        <p>{{ lang("笔记、书摘和文档都在这里。", "Notes, excerpts and documents live here.") }}</p>
      </div>
      <template v-else>
        <header class="reader-head">
          <div class="title">
            <small
              >{{ current.data.format || "note" }}
              <span v-if="current.archived"> · {{ lang("已归档", "Archived") }}</span></small
            >
            <h1>{{ current.title }}</h1>
            <div class="tag-line">
              <span v-for="x in current.data.tags || []" :key="x">#{{ x }}</span
              ><small>{{ new Date(current.updatedAt).toLocaleString() }}</small>
            </div>
          </div>
          <div class="actions">
            <button class="btn" :title="lang('收藏', 'Favorite')" @click="patchData({ favorite: !current.data.favorite })">
              {{ current.data.favorite ? "★" : "☆" }}</button><button
              class="btn"
              @click="patchData({ readLater: !current.data.readLater })"
            >
              {{ current.data.readLater ? lang("移出稍后", "Remove later") : lang("稍后阅读", "Read later") }}</button
            ><button class="btn" @click="focus = !focus">
              <Icon :name="focus ? 'shrink' : 'focus'" :size="15" />
              {{ focus ? lang("退出专注", "Exit focus") : lang("专注", "Focus") }}
            </button>
          </div>
        </header>
        <div class="toolbar">
          <button class="btn" :disabled="savingBody" @click="editing ? saveBody() : beginEdit()">
            {{ editing ? lang("保存正文", "Save text") : lang("编辑正文", "Edit text") }}</button><button
            v-if="editing"
            class="btn"
            :disabled="savingBody"
            @click="cancelEditing"
          >
            {{ lang("取消", "Cancel") }}</button
          ><button class="btn" @click="editEntry('note', current)">{{ lang("属性", "Properties") }}</button
          ><button class="btn" @click="openReview(current)">{{ lang("回顾", "Review") }}</button
          ><button class="btn" @click="convert(current, 'task')">{{ lang("转待办", "Create task") }}</button
          ><button class="btn" @click="router.push({ path: '/workspace/ai', query: { from: current.id } })">
            {{ lang("在 AI 中打开", "Open in AI") }}</button
          ><button class="btn" :disabled="busy" @click="summary">{{ lang("AI 摘要", "AI summary") }}</button
          ><button class="btn" :disabled="busy" @click="exportNote">{{ lang("导出", "Export") }}</button
          ><button class="btn" @click="archive">
            {{ current.archived ? lang("恢复", "Restore") : lang("归档", "Archive") }}
          </button>
        </div>
        <p v-if="error" class="error" role="alert">{{ error }} <button class="btn" @click="error = ''">×</button></p>
        <div v-if="current.data.source" class="source">
          <span>{{ lang("原文", "Source") }} · {{ current.data.source }}</span
          ><button class="btn" @click="openSource(String(current.data.source))">{{ lang("打开", "Open") }}</button>
        </div>
        <div class="metadata">
          <label>{{ lang("标签（逗号分隔）", "Tags (comma separated)") }} <input v-model="tagText" /></label
          ><button
            class="btn"
            @click="
              patchData({
                tags: Array.from(
                  new Set(
                    tagText
                      .split(/[,，]/)
                      .map((x) => x.trim())
                      .filter(Boolean),
                  ),
                ),
              })
            "
          >
            {{ lang("保存标签", "Save tags") }}
          </button>
        </div>
        <div class="reading">
          <label
            >{{ lang("阅读进度", "Reading progress") }} <strong>{{ progress }}%</strong></label
          ><input v-model.number="progress" type="range" min="0" max="100" step="5" @change="patchData({ progress })" />
        </div>
        <div class="body-scroll">
          <textarea v-if="editing" v-model="draft" class="editor" :aria-label="lang('Markdown 正文', 'Markdown text')" />
          <article v-else-if="markdown" class="markdown" @click="previewClick" v-html="html" />
          <pre v-else>{{ current.body }}</pre>
          <div v-if="!editing && (outgoing.length || backlinks.length)" class="links">
            <div v-if="outgoing.length">
              <strong>{{ lang("关联笔记", "Linked notes") }}</strong>
              <div>
                <button v-for="n in outgoing" :key="n.id" class="link" @click="select(n.id)">{{ n.title }} ↗</button>
              </div>
            </div>
            <div v-if="backlinks.length">
              <strong>{{ lang("反向引用", "Backlinks") }}</strong>
              <div>
                <button v-for="n in backlinks" :key="n.id" class="link" @click="select(n.id)">{{ n.title }} ↗</button>
              </div>
            </div>
          </div>
        </div>
      </template>
    </main>
  </div>
</template>
<style scoped>
.knowledge {
  display: grid;
  grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);
  gap: 14px;
  padding: 18px;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
}
.side,
.reader {
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
}
.side-title,
.side-footer,
.reader-head,
.actions,
.toolbar,
.reading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.side-title h2,
.reader-head h1 {
  margin: 0;
}
.side-title h2 {
  font-size: 18px;
}
.side-title small,
.side-footer small,
.tag-line,
small {
  color: var(--muted, #64748b);
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--border, #dbe3ee);
  border-radius: 8px;
  padding: 7px;
}
.search input {
  width: 100%;
  border: 0;
  background: transparent;
  color: inherit;
  outline: 0;
}
.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.filters button {
  border: 0;
  border-radius: 6px;
  padding: 6px 8px;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.filters button.active {
  background: var(--accent-soft, #eaf2ff);
  color: var(--accent, #2563eb);
}
.list {
  overflow: auto;
  flex: 1;
  min-height: 120px;
}
.note-row {
  display: grid;
  gap: 4px;
  width: 100%;
  text-align: left;
  border: 0;
  border-radius: 7px;
  padding: 10px;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.note-row.selected {
  background: var(--accent-soft, #eaf2ff);
}
.row-title {
  font-weight: 600;
}
.snippet {
  font-size: 12px;
  color: var(--muted, #64748b);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.reader {
  display: flex;
  flex-direction: column;
}
.reader-head {
  align-items: flex-start;
  padding: 22px 24px 12px;
}
.reader-head h1 {
  font-size: 23px;
  margin: 5px 0 8px;
  overflow-wrap: anywhere;
}
.tag-line {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
}
.actions,
.toolbar {
  flex-wrap: wrap;
  justify-content: flex-start;
}
.toolbar {
  padding: 0 24px 12px;
}
.metadata {
  display: flex;
  gap: 8px;
  align-items: center;
  margin: 0 24px 10px;
  font-size: 12px;
}
.metadata label {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
}
.metadata input {
  flex: 1;
  min-width: 0;
}
.source,
.reading {
  margin: 0 24px 10px;
  padding: 9px 12px;
  border-radius: 7px;
  background: var(--surface-soft, #f4f7fb);
  font-size: 12px;
}
.source {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  overflow-wrap: anywhere;
}
.reading input {
  max-width: 180px;
}
.body-scroll {
  overflow: auto;
  padding: 12px 24px 32px;
  flex: 1;
  min-height: 0;
}
.markdown {
  line-height: 1.75;
  overflow-wrap: anywhere;
}
.markdown :deep(pre) {
  overflow: auto;
}
.markdown :deep(a) {
  color: var(--accent, #2563eb);
}
.markdown :deep(table) {
  border-collapse: collapse;
}
.markdown :deep(td),
.markdown :deep(th) {
  border: 1px solid var(--border, #dbe3ee);
  padding: 5px;
}
.editor {
  width: 100%;
  min-height: 380px;
  resize: vertical;
  box-sizing: border-box;
}
.links {
  display: grid;
  gap: 14px;
  margin-top: 30px;
  padding-top: 16px;
  border-top: 1px solid var(--border, #dbe3ee);
}
.link {
  border: 0;
  background: transparent;
  color: var(--accent, #2563eb);
  cursor: pointer;
  padding: 8px 10px 0 0;
}
.empty-state {
  margin: auto;
  text-align: center;
  color: var(--muted, #64748b);
}
.empty-state h2 {
  font-size: 18px;
}
.empty {
  color: var(--muted, #64748b);
}
.error {
  margin: 0 24px;
  color: #b45309;
  overflow-wrap: anywhere;
}
.focused {
  grid-template-columns: 1fr;
}
.focused .side {
  display: none;
}
@media (max-width: 760px) {
  .knowledge {
    grid-template-columns: 1fr;
    height: auto;
  }
  .side {
    max-height: 390px;
  }
  .reader {
    min-height: 500px;
  }
  .reader-head {
    flex-direction: column;
  }
  .focused .reader {
    min-height: 80vh;
  }
}
</style>
