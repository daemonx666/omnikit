<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { Clipboard } from "@wailsio/runtime";
import { isInApp } from "../stores/settings";
import { pickFiles, reveal } from "../tools/toolkit/files";
import {
  lang,
  entry,
  selected,
  item,
  original,
  dialog,
  editEntry,
  call,
  saveMany,
  reviews,
  rate,
  openReview,
  permissions,
  say,
  errorText,
  registerWorkspaceDialogGuard,
  localInput,
  dayKey,
  parseTask,
  toast,
  type Entry,
} from "./store";
import { prefs } from "./preferences";
import Icon from "./Icon.vue";
import { useConfirmation } from "../components/confirmation";
const ask = useConfirmation();
const router = useRouter();
const element = ref<HTMLDialogElement>(),
  busy = ref(false),
  error = ref(""),
  guardNotice = ref(""),
  answer = ref(false),
  addition = ref(""),
  tags = ref(""),
  habitMode = ref("interval");
const options = computed(() => [
  ["task", "circle-check-big", lang("待办", "Task")],
  ["event", "calendar-days", lang("日程", "Event")],
  ["note", "notebook-pen", lang("笔记", "Note")],
  ["inbox", "inbox", lang("快速记录", "Capture")],
  ["habit", "heart-pulse", lang("习惯", "Habit")],
  ["chat", "sparkles", lang("AI 对话", "AI chat")],
]);
const title = computed(() =>
  dialog.value === "new"
    ? lang("新建", "New")
    : dialog.value === "review"
      ? lang("知识回顾", "Review")
      : dialog.value === "readonly"
        ? lang("订阅日程", "Subscribed event")
        : (selected.value?.updatedAt ? lang("编辑", "Edit ") : lang("新建", "New ")) +
          (options.value.find((x) => x[0] === selected.value?.kind)?.[2] || ""),
);
const form = selected;
let initialDraft = "";
let seededDraft = false;
function draftSnapshot() {
  return JSON.stringify([form.value, tags.value, addition.value, habitMode.value]);
}
function clearDialog() {
  dialog.value = "";
  selected.value = undefined;
  original.value = undefined;
  initialDraft = "";
  seededDraft = false;
}
async function requestClose(replacing = false) {
  if (busy.value) {
    guardNotice.value = lang("正在保存，请完成后重试。", "Saving in progress. Try again when it finishes.");
    if (replacing) say(lang("快捷操作未打开，请在保存完成后重试。", "The shortcut did not open. Try again after saving."));
    return false;
  }
  const dirty = dialog.value === "edit" && !!form.value && (seededDraft || draftSnapshot() !== initialDraft);
  const expected = form.value;
  if (
    dirty &&
    !(await ask(
      lang("当前内容尚未保存，确定放弃修改？", "You have unsaved changes. Discard them?"),
      lang("放弃修改", "Discard changes"),
      true,
    ))
  ) {
    guardNotice.value = replacing
      ? lang("已保留当前编辑，快捷操作未打开。", "Your edit was kept; the shortcut did not open.")
      : lang("已保留未保存的修改。", "Your unsaved changes were kept.");
    return false;
  }
  if (form.value !== expected || busy.value) return false;
  clearDialog();
  return true;
}
function close() {
  void requestClose();
}
let unregisterDialogGuard = () => {};
onMounted(() => {
  unregisterDialogGuard = registerWorkspaceDialogGuard(() => requestClose(true));
});
onBeforeUnmount(() => unregisterDialogGuard());

watch(
  [dialog, selected],
  async () => {
    if (!dialog.value) {
      element.value?.close();
      return;
    }
    const e = selected.value;
    if (e) {
      if (!Array.isArray(e.data.subtasks)) e.data.subtasks = [];
      if (!Array.isArray(e.data.files)) e.data.files = [];
      tags.value = Array.isArray(e.data.tags) ? e.data.tags.join(", ") : "";
      habitMode.value = e.data.time ? "time" : "interval";
    }
    error.value = "";
    guardNotice.value = "";
    answer.value = false;
    addition.value = "";
    seededDraft = !!e && !e.updatedAt && (!!e.title.trim() || !!e.body || !!e.data.files?.length);
    initialDraft = e && dialog.value === "edit" ? draftSnapshot() : "";
    await nextTick();
    if (!dialog.value) return;
    if (!element.value?.open) element.value?.showModal();
    element.value?.querySelector<HTMLInputElement>("[data-first]")?.focus();
  },
  { immediate: true },
);
async function create(kind: string) {
  if (kind === "chat") {
    if (!(await requestClose())) return;
    void router.push("/workspace/ai?newChat=1");
    return;
  }
  editEntry(kind);
}
function addSub() {
  if (!form.value || !addition.value.trim()) return;
  form.value.data.subtasks.push({ title: addition.value.trim(), done: false });
  addition.value = "";
}
const val = (e: Event) => (e.target as HTMLInputElement).value;
function setDate(key: "due" | "end", s: string) {
  const f = form.value;
  if (!f) return;
  let n = s ? +new Date(s.length === 10 ? s + "T09:00" : s) : 0;
  if (key === "due") {
    if (f.kind === "event") {
      const point = f.data.calendarUID && !f.data.allDay && f.data.endAt === f.dueAt;
      f.data.endAt = point ? n : n + Math.max(60000, (f.data.endAt || f.dueAt + 3600000) - f.dueAt);
    }
    f.dueAt = n;
  } else f.data.endAt = n;
}
function natural() {
  const f = form.value;
  if (!f) return;
  const p = parseTask(f.title);
  if (!p.title || p.title === f.title) {
    error.value = lang("试试「明天下午3点开会」。", "Try “tomorrow 15:00 meeting”.");
    return;
  }
  error.value = "";
  f.title = p.title;
  f.dueAt = p.dueAt;
  f.data.remind = p.remind;
  f.data.allDay = !p.remind;
}
async function files() {
  const f = form.value;
  if (!f) return;
  try {
    const paths = await pickFiles({ multiple: true });
    f.data.files = [...new Set([...f.data.files, ...paths])].slice(0, 32);
  } catch (e) {
    error.value = errorText(e);
  }
}
async function paste() {
  try {
    const text = isInApp() ? await Clipboard.Text() : await navigator.clipboard.readText();
    if (text && form.value) {
      form.value.body = text;
      if (!form.value.title) form.value.title = text.trim().split("\n")[0].slice(0, 64);
    }
  } catch {
    error.value = lang("无法读取剪贴板，请手动粘贴。", "Paste the text manually.");
  }
}
async function save() {
  if (!form.value || busy.value) return;
  const e = form.value;
  error.value = "";
  guardNotice.value = "";
  busy.value = true;
  try {
    if (!e.title.trim()) throw Error("WORKSPACE_INPUT");
    e.title = e.title.trim();
    e.data.tags = [
      ...new Set(
        tags.value
          .split(/[,，]/)
          .map((t) => t.trim())
          .filter(Boolean),
      ),
    ];
    if (e.kind === "task") {
      addSub();
      e.data.subtasks = e.data.subtasks.filter((s: any) => s.title?.trim());
      if (e.data.repeat && e.data.repeat !== "none" && !e.dueAt) throw Error("WORKSPACE_DATE");
    }
    if (e.kind === "event") {
      const point = e.data.calendarNamespace && e.data.calendarUID && !e.data.allDay && e.data.endAt === e.dueAt;
      if (!e.dueAt || !e.data.endAt || (!point && e.data.endAt <= e.dueAt)) throw Error("WORKSPACE_DATE");
    }
    if (e.kind === "habit") {
      if (habitMode.value === "interval") e.data.time = "";
      if (habitMode.value === "time" && !e.data.time) throw Error("WORKSPACE_DATE");
      if (e.data.remind && (e.data.start >= e.data.end || (e.data.pause && e.data.resume && e.data.pause >= e.data.resume)))
        throw Error("WORKSPACE_DATE");
      e.nextAt =
        e.data.remind && !e.data.paused
          ? isInApp()
            ? await call<number>("NextHabit", e.data)
            : Date.now() + Number(e.data.interval || 60) * 60000
          : 0;
    } else {
      const old = item(e.id);
      e.nextAt = e.data.remind && !e.done ? e.dueAt : 0;
      if (e.data.remind && !e.dueAt) throw Error("WORKSPACE_DATE");
      // Editing a title must not re-arm a delivered reminder or undo snooze.
      if (old && old.dueAt === e.dueAt && !!old.data.remind === !!e.data.remind) e.nextAt = old.nextAt;
    }
    if (e.nextAt && isInApp() && !(await permissions(false).catch(() => false))) {
      const allowed = await permissions(true).catch(() => false);
      if (!allowed) say(lang("系统通知未启用，提醒保留在通知中心", "Notifications off. Reminders stay in the app."));
    }
    const changes = [e];
    if (original.value) changes.push({ ...original.value, archived: true });
    const result = await saveMany(changes);
    busy.value = false;
    clearDialog();
    if (e.kind === "note") void router.push({ path: "/workspace/notes", query: { item: result[0].id } });
    if (!toast.value) say(lang("已保存", "Saved"));
  } catch (err) {
    error.value = errorText(err);
  } finally {
    busy.value = false;
  }
}
async function grade(n: number) {
  const f = selected.value;
  if (!f || busy.value) return;
  busy.value = true;
  try {
    await rate(f, n);
    busy.value = false;
    if (reviews.value.length) openReview(reviews.value[0]);
    else {
      clearDialog();
      say(lang("回顾已完成", "Review complete"));
    }
  } catch (e) {
    error.value = errorText(e);
  } finally {
    busy.value = false;
  }
}
function reviewToggle(on: boolean) {
  if (!form.value) return;
  form.value.dueAt = on ? +new Date(dayKey() + "T" + prefs.reviewTime) : 0;
  if (!on) form.value.data.remind = false;
}
</script>
<template>
  <dialog
    ref="element"
    class="wb-modal"
    aria-labelledby="wb-dialog-heading"
    @cancel.prevent="close"
    @click="$event.target === element && !busy && close()"
  >
    <div class="box">
      <div class="wb-between head">
        <h2 id="wb-dialog-heading">{{ title }}</h2>
        <button class="wb-iconbtn" :aria-label="lang('关闭', 'Close')" @click="close"><Icon name="x" /></button>
      </div>
      <div v-if="guardNotice" class="wb-error guard-notice" role="status">{{ guardNotice }}</div>
      <div v-if="dialog === 'new'" class="new-options">
        <button v-for="[k, i, t] in options" :key="k" @click="create(k)">
          <span class="wb-tile"><Icon :name="i" /></span>{{ t }}
        </button>
      </div>
      <template v-else-if="form && ['readonly', 'review'].includes(dialog)">
        <article class="reading">
          <small>{{ form.data.source || form.data.format || lang("我的笔记", "Note") }}</small>
          <h2>{{ form.title }}</h2>
          <p v-if="answer || dialog === 'readonly'">{{ form.body || lang("暂无正文", "No content") }}</p>
          <p v-else>
            {{
              form.data.question || lang("先回想一下这条笔记的要点。", "Recall the main idea before revealing your note.")
            }}
          </p>
        </article>
        <div v-if="dialog === 'review'" class="wb-actions wb-end">
          <button v-if="!answer" class="btn primary" @click="answer = true">{{ lang("查看笔记", "Reveal") }}</button>
          <template v-else>
            <small class="wb-grow">{{ form.data.mode === "fixed" ? lang("固定间隔", "Fixed") : "FSRS" }}</small>
            <button
              v-for="(label, i) in [lang('再来', 'Again'), lang('困难', 'Hard'), lang('记得', 'Good'), lang('容易', 'Easy')]"
              :key="label"
              :disabled="busy"
              class="btn"
              :class="{ primary: i === 2 }"
              @click="grade(i + 1)"
            >
              {{ label }}
            </button>
          </template>
        </div>
      </template>
      <form v-else-if="form" class="wb-form" @submit.prevent="save">
        <label class="wb-field"
          >{{ lang("标题", "Title") }}
          <div class="wb-row">
            <input
              data-first
              v-model="form.title"
              required
              maxlength="200"
              class="wb-grow"
              :placeholder="
                form.kind === 'task'
                  ? lang('明天下午3点项目评审', 'Tomorrow 15:00 project review')
                  : lang('输入标题', 'Add a title')
              "
            />
            <button v-if="form.kind === 'task'" type="button" class="btn" @click="natural">
              {{ lang("识别时间", "Parse date") }}
            </button>
            <button v-if="form.kind === 'inbox'" class="btn" type="button" @click="paste">
              {{ lang("粘贴", "Paste") }}
            </button>
          </div></label
        >
        <template v-if="form.kind === 'task'">
          <div class="wb-row">
            <label class="wb-field"
              >{{ lang("分类", "List") }}<input v-model="form.data.category" list="categories" maxlength="35" /><datalist
                id="categories"
              >
                <option v-for="v in [lang('工作', 'Work'), lang('生活', 'Personal'), lang('学习', 'Study')]" :key="v">
                  {{ v }}
                </option>
              </datalist></label
            >
            <label class="wb-field"
              >{{ lang("优先级", "Priority")
              }}<select v-model.number="form.data.priority">
                <option :value="0">{{ lang("普通", "Normal") }}</option>
                <option :value="1">{{ lang("重要", "Important") }}</option>
                <option :value="2">{{ lang("紧急", "Urgent") }}</option>
              </select></label
            >
            <label class="wb-field"
              >{{ lang("重复", "Repeat")
              }}<select v-model="form.data.repeat">
                <option
                  v-for="[k, v] in [
                    ['none', lang('不重复', 'None')],
                    ['day', lang('每天', 'Daily')],
                    ['weekday', lang('工作日', 'Weekdays')],
                    ['week', lang('每周', 'Weekly')],
                    ['month', lang('每月', 'Monthly')],
                    ['year', lang('每年', 'Yearly')],
                    ['custom', lang('自定义', 'Custom')],
                  ]"
                  :key="k"
                  :value="k"
                >
                  {{ v }}
                </option>
              </select></label
            >
          </div>
          <div v-if="form.data.repeat && form.data.repeat !== 'none'" class="wb-row">
            <label v-if="form.data.repeat === 'custom'" class="wb-field"
              >{{ lang("间隔天数", "Every N days")
              }}<input v-model.number="form.data.every" type="number" min="1" max="365" required /></label
            ><label class="wb-field"
              >{{ lang("重复至（可选）", "Repeat until (optional)") }}<input v-model="form.data.until" type="date"
            /></label>
          </div>
        </template>
        <div v-if="['event', 'task'].includes(form.kind)" class="wb-row">
          <label class="wb-field"
            >{{ form.kind === "event" ? lang("开始", "Start") : lang("截止时间", "Due")
            }}<input
              type="datetime-local"
              :required="form.kind === 'event' || form.data.remind"
              :value="localInput(form.dueAt)"
              @change="
                setDate('due', val($event));
                form.data.allDay = false;
              "
          /></label>
          <label v-if="form.kind === 'event'" class="wb-field"
            >{{ lang("结束", "End")
            }}<input
              type="datetime-local"
              required
              :value="localInput(form.data.endAt)"
              @change="setDate('end', val($event))"
          /></label>
          <label v-else class="check"
            ><input type="checkbox" v-model="form.data.allDay" />{{ lang("全天", "All day") }}</label
          >
          <label class="check"><input type="checkbox" v-model="form.data.remind" />{{ lang("提醒", "Remind me") }}</label>
        </div>
        <template v-if="form.kind === 'habit'">
          <label class="check"
            ><input type="checkbox" v-model="form.data.remind" />{{ lang("启用习惯提醒", "Enable reminders") }}</label
          >
          <template v-if="form.data.remind">
            <div class="wb-row">
              <label class="wb-field"
                >{{ lang("频率", "Frequency")
                }}<select v-model="habitMode">
                  <option value="interval">{{ lang("循环间隔", "Interval") }}</option>
                  <option value="time">{{ lang("固定时间", "Fixed time") }}</option>
                </select></label
              >
              <label v-if="habitMode === 'interval'" class="wb-field"
                >{{ lang("每隔（分钟）", "Every (minutes)")
                }}<input v-model.number="form.data.interval" type="number" min="1" max="1440" required
              /></label>
              <label v-else class="wb-field"
                >{{ lang("时间", "Time") }}<input v-model="form.data.time" type="time" required
              /></label>
            </div>
            <div class="wb-row">
              <label class="wb-field"
                >{{ lang("开始", "From") }}<input type="time" v-model="form.data.start" required /></label
              ><label class="wb-field">{{ lang("结束", "To") }}<input type="time" required v-model="form.data.end" /></label
              ><label class="check"
                ><input type="checkbox" v-model="form.data.weekdays" />{{ lang("仅工作日", "Weekdays") }}</label
              >
            </div>
            <div class="wb-row">
              <label class="wb-field"
                >{{ lang("午休开始", "Break starts") }}<input type="time" v-model="form.data.pause" /></label
              ><label class="wb-field"
                >{{ lang("午休结束", "Break ends") }}<input type="time" v-model="form.data.resume"
              /></label>
            </div>
          </template>
        </template>
        <template v-if="form.kind === 'note'">
          <div class="wb-row">
            <label class="wb-field"
              >{{ lang("类型", "Type")
              }}<select v-model="form.data.format">
                <option
                  v-for="[k, v] in [
                    ['note', lang('笔记', 'Note')],
                    ['book', lang('书籍', 'Book')],
                    ['article', lang('文章', 'Article')],
                    ['document', lang('文档', 'Document')],
                    ['summary', lang('摘要', 'Summary')],
                  ]"
                  :key="k"
                  :value="k"
                >
                  {{ v }}
                </option>
              </select></label
            >
            <label class="wb-field" style="flex: 2"
              >{{ lang("来源或作者", "Source or author") }}<input v-model="form.data.source" maxlength="1600"
            /></label>
          </div>
          <label class="check"
            ><input
              type="checkbox"
              :checked="!!form.dueAt"
              @change="reviewToggle(($event.target as HTMLInputElement).checked)"
            />{{ lang("加入间隔复习", "Add to spaced review") }}</label
          >
          <template v-if="form.dueAt">
            <div class="wb-row">
              <label class="wb-field"
                >{{ lang("下次回顾", "Next review")
                }}<input
                  type="datetime-local"
                  required
                  :value="localInput(form.dueAt)"
                  @change="setDate('due', val($event))"
              /></label>
              <label class="wb-field"
                >{{ lang("间隔", "Schedule")
                }}<select v-model="form.data.mode">
                  <option value="fsrs">FSRS</option>
                  <option value="fixed">{{ lang("固定间隔", "Fixed") }}</option>
                </select></label
              >
              <label v-if="form.data.mode === 'fixed'" class="wb-field"
                >{{ lang("间隔天数", "Days") }}<input type="number" v-model.number="form.data.interval" min="1" max="3650"
              /></label>
              <label class="check"><input type="checkbox" v-model="form.data.remind" />{{ lang("提醒", "Notify") }}</label>
            </div>
            <label class="wb-field"
              >{{ lang("回顾问题（可选）", "Review prompt (optional)") }}<input v-model="form.data.question" maxlength="500"
            /></label>
          </template>
        </template>
        <label class="wb-field"
          >{{ form.kind === "note" ? "Markdown" : lang("内容", "Details")
          }}<textarea v-model="form.body" :rows="form.kind === 'note' ? 9 : 3" maxlength="8000000" />
        </label>
        <div v-if="form.kind === 'task'" class="subtasks">
          <div v-for="(v, i) in form.data.subtasks" :key="i" class="wb-row">
            <input type="checkbox" v-model="v.done" /><input class="wb-grow" v-model="v.title" maxlength="180" /><button
              type="button"
              class="wb-iconbtn"
              :title="lang('移除此子项', 'Remove subtask')"
              @click="form.data.subtasks.splice(i, 1)"
            >
              <Icon name="x" :size="15" />
            </button>
          </div>
          <div class="wb-row">
            <input
              class="wb-grow"
              v-model="addition"
              :placeholder="lang('输入子任务，按回车添加', 'Enter a subtask, then press Enter')"
              maxlength="180"
              @keydown.enter.prevent="addSub"
            /><button type="button" class="btn" @click="addSub">
              <Icon name="plus" :size="15" />{{ lang("子任务", "Subtask") }}
            </button>
          </div>
        </div>
        <div class="wb-row">
          <input
            class="wb-grow"
            v-model="tags"
            :aria-label="lang('标签', 'Tags')"
            :placeholder="lang('标签，用逗号分隔', 'Tags, separated by commas')"
            maxlength="600"
          /><button v-if="isInApp()" type="button" class="btn" @click="files">
            <Icon name="folder-open" :size="15" />{{ lang("添加附件", "Attach files") }}
          </button>
        </div>
        <div v-for="(p, i) in form.data.files" :key="p" class="wb-row">
          <button type="button" class="wb-action wb-clip" @click="reveal(p)">{{ p }}</button><button
            type="button"
            class="wb-iconbtn"
            @click="form.data.files.splice(i, 1)"
            :title="lang('解除关联', 'Detach')"
          >
            <Icon name="x" :size="15" />
          </button>
        </div>
        <div class="wb-end">
          <button type="button" class="btn" @click="close">{{ lang("取消", "Cancel") }}</button><button
            class="btn primary"
            type="submit"
            :disabled="busy"
          >
            {{ busy ? lang("保存中", "Saving") : lang("保存", "Save") }}
          </button>
        </div>
      </form>
      <div v-if="error" class="wb-error" role="alert">{{ error }}</div>
    </div>
  </dialog>
</template>
<style scoped>
dialog {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 17px;
  padding: 0;
  width: min(555px, 94vw);
  max-height: 90vh;
  box-shadow: 0 18px 80px #192c502e;
  overscroll-behavior: contain;
}
dialog::backdrop {
  background: #11213b50;
  backdrop-filter: blur(3px);
}
.box {
  padding: 18px 22px 22px;
}
.head {
  margin-bottom: 16px;
}
.guard-notice {
  position: sticky;
  top: 0;
  z-index: 2;
  margin-bottom: 12px;
  background: var(--panel);
}
.wb-modal h2 {
  font-size: 18px;
}
.wb-modal input:not([type="checkbox"]),
.wb-modal textarea {
  min-width: 0;
  width: 100%;
}
.check {
  display: flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
  font-size: 13px;
}
.new-options {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}
.new-options button {
  border: 1px solid var(--line);
  padding: 16px;
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 12px;
  font-weight: 500;
  border-radius: 11px;
}
.new-options button:hover {
  background: var(--soft);
}
.reading {
  border-radius: 11px;
  background: color-mix(in srgb, #d0a35b 12%, var(--panel));
  padding: 22px;
  margin-bottom: 16px;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  user-select: text;
}
.reading p {
  line-height: 1.9;
}
.reading h2 {
  margin: 14px 0;
  font-size: 21px;
}
.subtasks {
  display: grid;
  gap: 7px;
}
</style>
