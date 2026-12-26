<script setup lang="ts">
import { computed, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { isInApp } from "../stores/settings";
import { onFilesDropped } from "../tools/toolkit/files";
import { onMounted, onUnmounted } from "vue";
import {
  records,
  entry,
  saveMany,
  persist,
  convert,
  editEntry,
  item,
  lang,
  when,
  permissions,
  snooze,
  finish,
  openReview,
  say,
  errorText,
  type Entry,
} from "./store";
import Icon from "./Icon.vue";
const route = useRoute(),
  router = useRouter(),
  notifications = computed(() => route.params.section === "notifications");
const history = ref(false),
  query = ref(""),
  granted = ref(false);
const tabs = computed(() =>
  notifications.value ? [lang("未读", "Unread"), lang("已读", "Read")] : [lang("未整理", "Inbox"), lang("已归档", "Archive")],
);
const list = computed(() =>
  records.value.filter(
    (x) =>
      x.kind === (notifications.value ? "notice" : "inbox") &&
      (notifications.value ? x.done : x.archived) === history.value &&
      (x.title + x.body).toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
);
const target = (e: Entry) => item(e.data.target);
async function toggle(e: Entry) {
  await persist(notifications.value ? { ...e, done: !e.done } : { ...e, archived: !e.archived });
}
async function markAll() {
  await saveMany(list.value.map((x) => ({ ...x, done: true })));
}
async function open(e: Entry) {
  if (!notifications.value) {
    editEntry("inbox", e);
    return;
  }
  const t = target(e);
  if (!e.done) await toggle(e);
  if (!t || t.archived) return;
  if (t.kind === "note") openReview(t);
  else if (t.kind === "focus") void router.push("/workspace/focus");
  else editEntry(t.kind, t);
}
async function later(e: Entry, done = false) {
  const t = target(e);
  if (!t) return;
  if (done) await finish(t);
  else await snooze(t, 10);
  await toggle(e);
}
async function request() {
  try {
    granted.value = await permissions(true);
    if (!granted.value) say(lang("请在系统设置中允许 OmniKit 发送通知。", "Enable OmniKit notifications in system settings."));
  } catch (e) {
    say(errorText(e));
  }
}
let off = () => {};
onMounted(() => {
  if (notifications.value) {
    void permissions()
      .then((v) => (granted.value = v))
      .catch(() => {});
    return;
  }
  off = onFilesDropped(({ paths }) => {
    if (!paths.length) return;
    const e = entry("inbox", paths[0].split(/[\\/]/).pop() || lang("文件", "Files"), { data: { files: paths.slice(0, 32) } });
    editEntry("inbox", e);
  });
});
onUnmounted(() => off());
</script>
<template>
  <div class="wb-page">
    <div class="wb-page-title">
      <h1>{{ notifications ? lang("通知与提醒", "Notifications") : lang("收件箱", "Inbox") }}</h1>
      <div v-if="notifications" class="wb-actions">
        <button v-if="!granted && isInApp()" class="btn" @click="request">
          {{ lang("启用系统通知", "Enable notifications") }}
        </button>
        <button v-if="!history && list.length" class="btn" @click="markAll">{{ lang("全部已读", "Mark all read") }}</button>
      </div>
      <button v-else class="btn primary" @click="editEntry('inbox')">
        <Icon name="plus" :size="16" />{{ lang("快速记录", "Capture") }}
      </button>
    </div>
    <div class="card wb-panel">
      <div class="wb-between">
        <div class="wb-tabs">
          <button v-for="(t, i) in tabs" :key="t" :class="{ active: history === !!i }" @click="history = !!i">{{ t }}</button>
        </div>
        <input type="search" v-model="query" :placeholder="lang('搜索', 'Search')" />
      </div>
      <div v-if="!list.length" class="wb-empty">
        <Icon :name="notifications ? 'bell' : 'inbox'" :size="28" />{{
          notifications
            ? lang("没有提醒", "No reminders")
            : lang("随手记、剪贴板内容和拖入的文件都可以放在这里", "Capture notes, clipboard text or drop files here")
        }}
      </div>
      <div v-for="e in list" :key="e.id" class="entry">
        <span class="wb-tile"><Icon :name="notifications ? 'bell' : e.data.files?.length ? 'files' : 'inbox'" /></span>
        <div class="wb-grow">
          <button class="wb-clip" @click="open(e)">
            <b>{{ e.title }}</b>
          </button>
          <p v-if="e.body" class="wb-clip">{{ e.body }}</p>
          <small
            >{{ when(e.dueAt || e.createdAt) }}
            <span v-if="e.data.files?.length"> · {{ e.data.files.length }} {{ lang("个附件", "attachments") }}</span></small
          >
        </div>
        <div class="wb-actions">
          <template v-if="!notifications && !history">
            <button class="btn" @click="convert(e, 'task')">{{ lang("转为待办", "Create task") }}</button>
            <button class="btn" @click="convert(e, 'note')">{{ lang("存入知识库", "Save note") }}</button>
          </template>
          <template v-if="notifications && !history && target(e) && !target(e)?.done && !target(e)?.archived">
            <button v-if="target(e)?.kind === 'task'" class="btn" @click="later(e, true)">{{ lang("完成", "Complete") }}</button>
            <button class="btn" @click="later(e)">{{ lang("10 分钟后", "In 10 min") }}</button>
          </template>
          <button class="wb-action" @click="toggle(e)">
            {{
              notifications
                ? history
                  ? lang("标为未读", "Unread")
                  : lang("标为已读", "Read")
                : history
                  ? lang("恢复", "Restore")
                  : lang("归档", "Archive")
            }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.entry {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 0;
}
.entry + .entry {
  border-top: 1px solid var(--line);
}
.entry p {
  color: var(--muted);
  margin: 3px 0;
}
.entry button.wb-clip {
  text-align: left;
  max-width: 100%;
}
</style>
