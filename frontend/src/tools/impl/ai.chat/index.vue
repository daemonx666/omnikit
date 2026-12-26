<script setup lang="ts">
import { computed, nextTick, onMounted, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Call } from "@wailsio/runtime";
import { useToolI18n } from "../../toolkit/i18n";
import { usePersisted } from "../../toolkit/persisted";
import { isInApp } from "../../../stores/settings";
import { onFilesDropped, pickFiles } from "../../toolkit/files";
import { AiError, aiConfigured, aiErrorText, effectiveModel, needsSetup, streamAI } from "../../toolkit/ai";
import AiModelPicker from "../../toolkit/AiModelPicker.vue";
import CopyButton from "../../toolkit/CopyButton.vue";
import { takePendingInput } from "../../../stores/handoff";
import { createChatLifetime } from "./lifetime";
import ChatMessage from "./ChatMessage.vue";
import messages from "./messages";
import {
  BUDGETS,
  DEFAULT_BUDGET,
  IMAGE_MIME,
  autoTitle,
  buildRequestMessages,
  estimateTokens,
  isImageName,
  likelySupportsImages,
  type ChatMsg,
} from "./chatlogic";
import {
  createChat,
  deleteChat,
  listChats,
  loadChat,
  newId,
  renameChat,
  saveChat,
  type AiChat,
  type AiChatMeta,
} from "./chatstore";
import { expandDropped, fileErrorText, imageFromFile, imageFromPath, readTexts, supportedExts } from "./files";

import { useConfirmation } from "../../../components/confirmation";
const ask = useConfirmation();
const props = withDefaults(defineProps<{ workspaceContext?: string }>(), { workspaceContext: "" });
const route = useRoute(),
  router = useRouter();
const ID = "ai.chat";
// Claim once during setup, before any asynchronous list load can outlive this view.
const initialPending = takePendingInput(ID);
const lifetime = createChatLifetime();
const DROP_ID = "ai-chat-drop";
const { t, locale } = useToolI18n(messages);

// --- conversation list ---
const list = ref<AiChatMeta[]>([]);
const query = ref("");
const chat = shallowRef<AiChat | null>(null);
const msgs = ref<ChatMsg[]>([]); // messages of the open conversation
const pendingSystem = usePersisted(ID, "system", "");
const budget = usePersisted(ID, "budget", DEFAULT_BUDGET);
const showSystem = ref(false);

async function refresh() {
  if (!lifetime.active()) return false;
  const current = lifetime.request("list");
  try {
    const rows = await listChats(query.value);
    if (!current()) return false;
    list.value = rows;
    return true;
  } catch {
    if (current()) notices.value = [...notices.value, t("loadFailed")];
    return false;
  }
}
let searchTimer: ReturnType<typeof setTimeout> | undefined;
watch(query, () => {
  clearTimeout(searchTimer);
  lifetime.invalidate("list");
  lifetime.invalidate("initialize");
  if (lifetime.active()) searchTimer = setTimeout(() => void refresh(), 250);
});

async function open(id: string) {
  if (generating.value || !lifetime.active()) return;
  lifetime.invalidate("initialize");
  const current = lifetime.request("open");
  try {
    const opened = await loadChat(id);
    if (!current()) return;
    chat.value = opened;
    msgs.value = opened.messages as ChatMsg[];
    const savedClient = localStorage.getItem(`omnikit.ai.chat.client.${id}`);
    localClient.value = savedClient === "codex" || savedClient === "claude" ? savedClient : "";
    streamError.value = null;
    editing.value = null;
    await scrollEnd(true);
  } catch {
    if (!current()) return;
    notices.value = [...notices.value, t("openFailed")];
    await refresh();
  }
}
function startNew() {
  if (generating.value || !lifetime.active()) return;
  lifetime.invalidate("initialize");
  lifetime.invalidate("open");
  chat.value = null;
  localClient.value = "";
  msgs.value = [];
  streamError.value = null;
  editing.value = null;
}
async function ensureChat(firstText: string) {
  if (!lifetime.active()) return null;
  if (chat.value) return chat.value;
  lifetime.invalidate("initialize");
  const current = lifetime.request("open");
  const c = await createChat(autoTitle(firstText) || t("untitled"), pendingSystem.value);
  if (!current()) return null;
  chat.value = c;
  rememberClient();
  msgs.value = [];
  return c;
}
async function persist() {
  const c = chat.value;
  if (!c) return;
  const saved = await saveChat({ ...c, messages: msgs.value });
  if (!lifetime.active() || chat.value?.id !== c.id) return;
  chat.value = { ...saved, messages: msgs.value };
  await refresh();
}

// rename / delete
const renaming = ref("");
const renameText = ref("");
const confirmingDelete = ref("");
function startRename(m: AiChatMeta) {
  renaming.value = m.id;
  renameText.value = m.title;
}
async function commitRename() {
  const id = renaming.value;
  renaming.value = "";
  if (!id) return;
  const title = renameText.value.trim() || t("untitled");
  await renameChat(id, title);
  if (!lifetime.active()) return;
  if (chat.value?.id === id) chat.value = { ...chat.value, title };
  await refresh();
}
async function remove(id: string) {
  if (confirmingDelete.value !== id) {
    confirmingDelete.value = id;
    setTimeout(() => confirmingDelete.value === id && (confirmingDelete.value = ""), 3000);
    return;
  }
  confirmingDelete.value = "";
  await deleteChat(id);
  if (!lifetime.active()) return;
  if (chat.value?.id === id) startNew();
  await refresh();
}
function when(ms: number): string {
  const d = new Date(ms);
  const today = new Date();
  return d.toDateString() === today.toDateString()
    ? d.toLocaleTimeString(locale.value, { hour: "2-digit", minute: "2-digit" })
    : d.toLocaleDateString(locale.value, { month: "short", day: "numeric" });
}

// system prompt of the open conversation (or the default for the next one)
const systemText = computed({
  get: () => (chat.value ? chat.value.system : pendingSystem.value),
  set: (v: string) => {
    if (chat.value) chat.value = { ...chat.value, system: v };
    else pendingSystem.value = v;
  },
});
async function commitSystem() {
  if (chat.value) await persist();
}

// --- composer ---
const draft = ref(initialPending ?? "");
const images = ref<string[]>([]);
const files = ref<{ name: string; chars: number; text: string }[]>([]);
const notices = ref<string[]>([]);
const textarea = ref<HTMLTextAreaElement | null>(null);

function autosize() {
  const el = textarea.value;
  if (!el) return;
  el.style.height = "auto";
  el.style.height = Math.min(el.scrollHeight, 160) + "px";
}
watch(draft, () => nextTick(autosize));

const modelName = computed(() => effectiveModel(ID)?.ref.model ?? "");
const imageWarn = computed(() => images.value.length > 0 && !likelySupportsImages(modelName.value));

async function addFiles(paths: string[]) {
  if (!lifetime.active()) return;
  const imgs = paths.filter(isImageName);
  const docs = paths.filter((p) => !isImageName(p));
  for (const p of imgs) {
    try {
      const image = await imageFromPath(p);
      if (!lifetime.active()) return;
      images.value = [...images.value, image];
    } catch {
      if (!lifetime.active()) return;
      notices.value = [...notices.value, t("tooBig", { name: p.split(/[\\/]/).pop() ?? p })];
    }
  }
  if (docs.length) {
    const documents = await readTexts(docs);
    if (!lifetime.active()) return;
    for (const d of documents) {
      if (d.error) notices.value = [...notices.value, t("fileFail", { name: d.name, error: fileErrorText(d.error) })];
      else files.value = [...files.value, { name: d.name, chars: d.chars, text: d.text }];
    }
  }
}
async function pickAttachments() {
  const exts = [...new Set([...(await supportedExts()), ...Object.keys(IMAGE_MIME)])];
  if (!lifetime.active()) return;
  const picked = await pickFiles({ exts, filterName: "Files", multiple: true });
  if (lifetime.active()) await addFiles(picked);
}
async function onPaste(e: ClipboardEvent) {
  const picked = Array.from(e.clipboardData?.files ?? []).filter((f) => f.type.startsWith("image/"));
  if (!picked.length) return;
  e.preventDefault();
  for (const f of picked) {
    const url = await imageFromFile(f);
    if (!lifetime.active()) return;
    if (url) images.value = [...images.value, url];
    else notices.value = [...notices.value, t("tooBig", { name: f.name || "image" })];
  }
}
const dragging = ref(false);
async function onDomDrop(e: DragEvent) {
  dragging.value = false;
  const picked = Array.from(e.dataTransfer?.files ?? []).filter((f) => f.type.startsWith("image/"));
  if (!picked.length) return;
  e.preventDefault();
  for (const f of picked) {
    const url = await imageFromFile(f);
    if (!lifetime.active()) return;
    if (url) images.value = [...images.value, url];
  }
}
let offDrop = () => {};
onMounted(async () => {
  // Register while mounted, before any await, so teardown always owns this listener.
  offDrop = onFilesDropped(async (payload) => {
    if (!lifetime.active() || payload.target !== DROP_ID) return;
    const paths = await expandDropped(payload.paths);
    if (lifetime.active()) await addFiles(paths);
  });
  const current = lifetime.request("initialize");
  const loaded = await refresh();
  if (!loaded || !current()) return;
  if (route.query.newChat === "1") startRequestedChat();
  else if (typeof route.query.chat === "string") await open(route.query.chat);
  else if (initialPending === null && !draft.value && !images.value.length && !files.value.length && list.value.length)
    await open(list.value[0].id);
  if (lifetime.active())
    void nextTick(() => {
      if (lifetime.active()) autosize();
    });
});
watch(
  () => route.query.newChat,
  (value) => {
    if (value === "1") {
      if (generating.value) stop();
      else startRequestedChat();
    }
  },
);
watch(
  () => route.query.chat,
  (id) => {
    if (route.query.newChat !== "1" && typeof id === "string" && id !== chat.value?.id) void open(id);
  },
);
onBeforeUnmount(() => {
  lifetime.dispose();
  offDrop();
  clearTimeout(searchTimer);
  stop();
});

// --- generation ---
const localClient = ref<"" | "codex" | "claude">("");
function rememberClient() {
  if (chat.value) localStorage.setItem(`omnikit.ai.chat.client.${chat.value.id}`, localClient.value);
}
const generating = ref(false);
function startRequestedChat() {
  if (!lifetime.active()) return;
  startNew();
  const { newChat: _newChat, chat: _chat, ...query } = route.query;
  void router.replace({ query });
}
watch(generating, (value) => {
  if (!value && route.query.newChat === "1") startRequestedChat();
});
function recordReply(id: string, service: string) {
  localStorage.setItem(`omnikit.ai.reply.client.${id}`, service || "gateway");
}
const streamText = ref("");
const streamError = shallowRef<AiError | null>(null);
let ctrl: AbortController | null = null;

const built = computed(() => buildRequestMessages(msgs.value, budget.value));
const draftTokens = computed(
  () => estimateTokens(draft.value) + files.value.reduce((n, f) => n + estimateTokens(f.text), 0),
);

async function generate(previousModel?: { provider: string; model: string }) {
  const c = chat.value;
  if (!c || generating.value || !lifetime.active()) return;
  const req = buildRequestMessages(msgs.value, budget.value);
  if (!req.messages.length) return;
  const service = localClient.value;
  const chosenModel = previousModel ?? effectiveModel(ID)?.ref;
  const mine = new AbortController();
  ctrl = mine;
  generating.value = true;
  streamText.value = "";
  streamError.value = null;
  await scrollEnd(true);
  try {
    if (!lifetime.active() || mine.signal.aborted) throw new AiError("AI_CANCELLED", "");
    if (service) {
      if (req.messages.some((m) => m.content?.some((p) => p.type === "image")))
        throw new AiError(
          "AI_ERROR",
          locale.value === "en" ? "Local CLI mode does not support images." : "本地 CLI 模式暂不支持图片。 ",
        );
      const requestID = crypto.randomUUID();
      const abort = () => {
        void Call.ByName("github.com/daemonx666/omnikit/internal/localai.Service.CancelChat", requestID);
      };
      mine.signal.addEventListener("abort", abort, { once: true });
      try {
        if (!lifetime.active() || mine.signal.aborted) throw new AiError("AI_CANCELLED", "");
        const prompt = [
          c.system,
          props.workspaceContext,
          ...req.messages.map((m) => `${m.role}:\n${(m.content ?? []).map((p) => p.text ?? "").join("\n")}`),
        ]
          .filter(Boolean)
          .join("\n\n");
        const text = (await Call.ByName(
          "github.com/daemonx666/omnikit/internal/localai.Service.Chat",
          requestID,
          service,
          prompt,
        )) as string;
        if (!lifetime.active() || mine.signal.aborted) throw new AiError("AI_CANCELLED", "");
        const id = newId();
        recordReply(id, service);
        msgs.value.push({ id, role: "assistant", text, inputTokens: 0, outputTokens: 0 });
      } finally {
        mine.signal.removeEventListener("abort", abort);
      }
      return;
    }
    const r = await streamAI(
      {
        toolId: ID,
        model: chosenModel,
        system: [c.system, props.workspaceContext].filter(Boolean).join("\n\n"),
        messages: req.messages,
      },
      {
        signal: mine.signal,
        onDelta: (d) => {
          if (!lifetime.active()) return;
          streamText.value += d;
          void scrollEnd();
        },
      },
    );
    if (!lifetime.active() || mine.signal.aborted) throw new AiError("AI_CANCELLED", "");
    const id = newId();
    recordReply(id, service);
    if (chosenModel) localStorage.setItem(`omnikit.ai.reply.model.${id}`, JSON.stringify(chosenModel));
    msgs.value.push({
      id,
      role: "assistant",
      text: r.text || streamText.value,
      inputTokens: r.usage?.inputTokens ?? 0,
      outputTokens: r.usage?.outputTokens ?? 0,
    });
  } catch (e) {
    const err = mine.signal.aborted
      ? new AiError("AI_CANCELLED", "")
      : e instanceof AiError
        ? e
        : new AiError("AI_ERROR", String((e as Error)?.message ?? e));
    if (streamText.value.trim())
      msgs.value.push({ id: newId(), role: "assistant", text: streamText.value, error: err.code });
    else if (err.code !== "AI_CANCELLED") streamError.value = err;
  } finally {
    if (ctrl === mine) {
      ctrl = null;
      streamText.value = "";
      try {
        await persist();
      } finally {
        generating.value = false;
      }
      await scrollEnd();
    }
  }
}
function stop() {
  ctrl?.abort();
}

const canSend = computed(
  () =>
    (aiConfigured.value || !!localClient.value) &&
    !generating.value &&
    (draft.value.trim() !== "" || images.value.length > 0 || files.value.length > 0),
);
async function send() {
  if (!canSend.value || !lifetime.active()) return;
  if (localClient.value && images.value.length) {
    streamError.value = new AiError(
      "AI_ERROR",
      locale.value === "en" ? "Local CLI mode does not support images." : "本地 CLI 模式暂不支持图片。",
    );
    return;
  }
  if (
    localClient.value &&
    !(await ask(
      locale.value === "en"
        ? "Send this conversation and enabled context using your local CLI login? The CLI may use its own configuration. Tools are disabled where supported; its approval rules still apply."
        : "使用本机 CLI 登录发送此对话和已启用的上下文？CLI 可能读取自身配置；支持时禁用工具，并保留其审批规则。",
    ))
  )
    return;
  const text = draft.value.trim();
  const c = await ensureChat(text || files.value[0]?.name || "");
  if (!c || !lifetime.active()) return;
  msgs.value.push({
    id: newId(),
    role: "user",
    text,
    images: images.value.length ? [...images.value] : undefined,
    files: files.value.length ? files.value.map((f) => ({ ...f })) : undefined,
  });
  draft.value = "";
  images.value = [];
  files.value = [];
  notices.value = [];
  await persist();
  await generate();
}
function onKey(e: KeyboardEvent) {
  // Enter sends; Shift+Enter adds a line. Never while an IME is composing (Chinese/Japanese input).
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
    e.preventDefault();
    void send();
  }
}

async function regenerate() {
  if (generating.value) return;
  const previous = msgs.value.at(-1);
  const service = previous?.role === "assistant" ? localStorage.getItem(`omnikit.ai.reply.client.${previous.id}`) : null;
  if (service === "gateway" || service === "codex" || service === "claude") {
    localClient.value = service === "gateway" ? "" : service;
    rememberClient();
  }
  if (
    localClient.value &&
    !(await ask(
      locale.value === "en" ? "Send this conversation again using the local CLI?" : "确认再次通过本机 CLI 发送此对话？",
    ))
  )
    return;
  let previousModel: { provider: string; model: string } | undefined;
  try {
    const saved = previous ? JSON.parse(localStorage.getItem(`omnikit.ai.reply.model.${previous.id}`) || "null") : null;
    if (saved && typeof saved.provider === "string" && typeof saved.model === "string") previousModel = saved;
  } catch {
    /* use configured model */
  }
  while (msgs.value.length && msgs.value[msgs.value.length - 1].role === "assistant") msgs.value.pop();
  await generate(previousModel);
}

// edit & resend
const editing = ref<{ id: string; text: string } | null>(null);
function startEdit(m: ChatMsg) {
  editing.value = { id: m.id, text: m.text };
}
async function resend() {
  const ed = editing.value;
  if (!ed || generating.value) return;
  if (
    localClient.value &&
    !(await ask(
      locale.value === "en" ? "Send the edited conversation using the local CLI?" : "确认通过本机 CLI 发送修改后的对话？",
    ))
  )
    return;
  const idx = msgs.value.findIndex((m) => m.id === ed.id);
  editing.value = null;
  if (idx < 0) return;
  const old = msgs.value[idx];
  msgs.value = [...msgs.value.slice(0, idx), { ...old, id: newId(), text: ed.text.trim() }];
  await persist();
  await generate();
}

// --- scrolling ---
const scroller = ref<HTMLElement | null>(null);
let stick = true;
function onScroll() {
  const el = scroller.value;
  if (el) stick = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
}
async function scrollEnd(force = false) {
  if (!lifetime.active()) return;
  if (force) stick = true;
  await nextTick();
  if (!lifetime.active()) return;
  const el = scroller.value;
  if (el && stick) el.scrollTop = el.scrollHeight;
}

const lastAssistantId = computed(() => {
  const l = msgs.value[msgs.value.length - 1];
  return l && l.role === "assistant" ? l.id : "";
});
const title = computed(() => chat.value?.title || t("newChat"));
const fmt = (n: number) => n.toLocaleString(locale.value);
</script>

<template>
  <div class="tool-page">
    <div v-if="!aiConfigured && !localClient" class="local-hint">
      <span>{{ t("chooseProvider") }}</span>
      <RouterLink to="/workspace/services">{{ t("localAccounts") }}</RouterLink>
      <RouterLink class="btn" to="/settings/ai">{{ t("configure") }}</RouterLink>
    </div>
    <div class="chat">
      <aside class="side pane">
        <div class="side-top">
          <button class="btn primary grow" :disabled="generating" @click="startNew">＋ {{ t("newChat") }}</button>
        </div>
        <input v-model="query" type="search" class="search" :placeholder="t('search')" :aria-label="t('search')" />
        <div class="list">
          <p v-if="!list.length" class="muted empty-list">{{ query ? t("noMatch") : t("noChats") }}</p>
          <div v-for="m in list" :key="m.id" class="item" :class="{ on: chat?.id === m.id }" @click="open(m.id)">
            <template v-if="renaming === m.id">
              <input
                v-model="renameText"
                type="text"
                class="rename"
                @click.stop
                @keydown.enter="commitRename"
                @keydown.esc="renaming = ''"
                @blur="commitRename"
              />
            </template>
            <template v-else>
              <div class="row1">
                <span class="ttl">{{ m.title || t("untitled") }}</span>
                <span class="acts">
                  <button class="icon-btn" :disabled="generating" :title="t('rename')" @click.stop="startRename(m)">
                    ✎
                  </button>
                  <button
                    class="icon-btn"
                    :disabled="generating"
                    :class="{ danger: confirmingDelete === m.id }"
                    :title="t('del')"
                    @click.stop="remove(m.id)"
                  >
                    {{ confirmingDelete === m.id ? t("confirmDel") : "🗑" }}
                  </button>
                </span>
              </div>
              <small class="muted sub">{{
                m.snippet || `${when(m.updated)} · ${t("messagesCount", { n: m.messages })}`
              }}</small>
            </template>
          </div>
        </div>
      </aside>

      <section
        :id="DROP_ID"
        class="main"
        data-file-drop-target
        :class="{ dragging }"
        @dragover.prevent="dragging = true"
        @dragleave="dragging = false"
        @drop="onDomDrop"
      >
        <div class="head">
          <b class="htitle" :title="title">{{ title }}</b>
          <button class="btn" :class="{ on: showSystem || systemText }" :aria-expanded="showSystem" @click="showSystem = !showSystem">
            {{ t("system") }}
          </button>
          <label class="ctx" :title="t('contextTip')">
            <span class="muted">{{ t("context") }}</span>
            <select v-model.number="budget" :aria-label="t('context')">
              <option v-for="b in BUDGETS" :key="b" :value="b">{{ fmt(b) }}</option>
            </select>
          </label>
          <div class="providers" :class="{ configured: aiConfigured && !localClient }">
            <select
              v-model="localClient"
              :disabled="generating"
              @change="rememberClient"
              :aria-label="t('provider')"
            >
              <option value="">{{ aiConfigured ? t("configuredModel") : t("selectProvider") }}</option>
              <option value="codex">Codex CLI</option>
              <option value="claude">Claude Code</option>
            </select>
            <AiModelPicker v-if="aiConfigured && !localClient" :tool-id="ID" />
          </div>
        </div>
        <div v-if="showSystem" class="sys">
          <textarea
            v-model="systemText"
            rows="3"
            spellcheck="false"
            :placeholder="t('systemPlaceholder')"
            @blur="commitSystem"
          />
          <small class="muted">{{ t("systemHint") }}</small>
        </div>

        <div ref="scroller" class="scroll" @scroll="onScroll">
          <div v-if="!msgs.length && !generating" class="welcome">
            <b>{{ t("emptyTitle") }}</b>
            <p class="muted">{{ t("emptyBody") }}</p>
            <p v-if="!isInApp()" class="muted">{{ t("notSaved") }}</p>
          </div>
          <p v-if="built.dropped > 0" class="notice muted">{{ t("dropped", { n: built.dropped }) }}</p>
          <p v-if="built.oversize" class="notice danger">{{ t("oversize") }}</p>
          <div v-for="m in msgs" :key="m.id" class="msg" :class="m.role">
            <div class="who muted">
              <span>{{ m.role === "user" ? t("you") : t("assistant") }}</span>
              <span class="spacer" />
              <template v-if="editing?.id !== m.id">
                <small v-if="m.role === 'assistant' && (m.inputTokens || m.outputTokens)" class="muted">{{
                  t("tokens", { in: m.inputTokens ?? 0, out: m.outputTokens ?? 0 })
                }}</small>
                <CopyButton v-if="m.text" :text="m.text" />
                <button v-if="m.role === 'user'" class="icon-btn" :disabled="generating" @click="startEdit(m)">
                  {{ t("edit") }}
                </button>
                <button v-if="m.id === lastAssistantId" class="icon-btn" :disabled="generating" @click="regenerate">
                  {{ t("regenerate") }}
                </button>
              </template>
            </div>
            <div v-if="editing?.id === m.id" class="edit">
              <textarea v-model="editing.text" rows="3" @keydown.esc="editing = null" />
              <div class="edit-bar">
                <button class="btn" @click="editing = null">{{ t("cancel") }}</button>
                <button
                  class="btn primary"
                  :disabled="!editing.text.trim() && !m.images?.length && !m.files?.length"
                  @click="resend"
                >
                  {{ t("resend") }}
                </button>
              </div>
            </div>
            <ChatMessage v-else :msg="m" />
          </div>
          <div v-if="generating" class="msg assistant">
            <div class="who muted">
              <span>{{ t("assistant") }}</span>
              <span class="spacer" />
              <button class="btn" @click="stop">{{ t("stop") }}</button>
            </div>
            <ChatMessage :msg="{ role: 'assistant', text: streamText }" streaming />
          </div>
          <p v-if="streamError" class="danger notice err">
            {{ t("errorPrefix") }}{{ aiErrorText(streamError) }}
            <RouterLink v-if="needsSetup(streamError)" to="/settings/ai">→</RouterLink>
            <button class="icon-btn" @click="regenerate">{{ t("regenerate") }}</button>
          </p>
        </div>

        <div class="composer pane">
          <div v-if="images.length || files.length || notices.length" class="attach">
            <span v-for="(src, i) in images" :key="'i' + i" class="thumb">
              <img :src="src" alt="" />
              <button class="x" :title="t('removeAttach')" @click="images = images.filter((_, j) => j !== i)">✕</button>
            </span>
            <span v-for="(f, i) in files" :key="'f' + i" class="chip">
              📄 {{ f.name }} <small class="muted">{{ t("chars", { n: fmt(f.chars) }) }}</small>
              <button class="x2" :title="t('removeAttach')" @click="files = files.filter((_, j) => j !== i)">✕</button>
            </span>
            <small v-for="(n, i) in notices" :key="'n' + i" class="danger">{{ n }}</small>
          </div>
          <p v-if="imageWarn" class="warn">⚠ {{ t("imageWarn", { model: modelName || "?" }) }}</p>
          <div class="input-row">
            <button class="icon-btn clip" :title="t('attach')" @click="pickAttachments">📎</button>
            <textarea
              ref="textarea"
              v-model="draft"
              rows="1"
              spellcheck="false"
              :placeholder="t('placeholder')"
              @keydown="onKey"
              @paste="onPaste"
            />
            <button class="btn primary" :disabled="!canSend" @click="send">{{ t("send") }}</button>
          </div>
          <div class="foot muted">
            <small>{{ t("willSend") }}</small>
            <span class="spacer" />
            <small>{{ t("contextTokens", { n: fmt(built.tokens + draftTokens) }) }}</small>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.tool-page {
  min-width: 0;
  overflow: auto;
}
.local-hint {
  flex-wrap: wrap;
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 8px 12px;
  border-radius: 9px;
  background: var(--accent-soft);
  font-size: 13px;
}
.local-hint span {
  flex: 1 1 230px;
}
.local-hint a {
  color: var(--text);
  white-space: nowrap;
}
.chat {
  flex: 1;
  min-height: 248px;
  display: grid;
  grid-template-columns: clamp(166px, 18vw, 210px) minmax(0, 1fr);
  gap: 12px;
}
.side {
  padding: 8px;
  gap: 8px;
}
.side-top {
  display: flex;
}
.grow {
  flex: 1;
}
.search {
  width: 100%;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  margin: 0 -4px;
}
.empty-list {
  padding: 8px;
  font-size: 12px;
}
.item {
  padding: 6px 8px;
  border-radius: 6px;
  cursor: pointer;
  min-width: 0;
}
.item:hover {
  background: var(--soft);
}
.item.on {
  background: var(--accent-soft);
}
.row1 {
  display: flex;
  align-items: center;
  gap: 4px;
}
.ttl {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
}
.acts {
  display: none;
  gap: 0;
}
.item:hover .acts,
.item.on .acts {
  display: inline-flex;
}
.acts .icon-btn {
  padding: 0 4px;
}
.sub {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rename {
  width: 100%;
}
.main {
  container: chat-main / inline-size;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
  min-width: 0;
  border-radius: var(--radius);
}
.main.dragging {
  outline: 2px dashed var(--accent);
  outline-offset: -2px;
}
.head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  flex-shrink: 0;
  gap: 6px 8px;
  min-height: 30px;
}
.providers {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  min-width: 0;
}
.providers :deep(.ai-model select) {
  min-width: 0;
  text-overflow: ellipsis;
}
@container chat-main (max-width: 840px) {
  .providers.configured {
    flex: 1 0 100%;
  }
  .providers :deep(.ai-model) {
    flex: 1;
  }
  .providers :deep(.ai-model select) {
    flex: 1;
    max-width: none;
  }
}
.htitle {
  flex: 1 1 72px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.btn.on {
  background: var(--accent-soft);
  color: var(--accent);
}
.ctx {
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.sys {
  max-height: 36%;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sys textarea,
.edit textarea {
  width: 100%;
  resize: vertical;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--panel);
  padding: 6px 8px;
  font: inherit;
  line-height: 1.5;
}
.scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 4px 4px 4px 0;
}
.welcome {
  text-align: center;
  padding: 48px 24px;
  max-width: 460px;
  margin: 0 auto;
}
.notice {
  font-size: 12px;
  text-align: center;
  margin: 6px 0;
}
.err {
  text-align: left;
}
.msg {
  margin-bottom: 14px;
}
.msg.user {
  margin-left: 48px;
}
.who {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  margin-bottom: 3px;
  min-height: 22px;
}
.edit-bar {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  margin-top: 6px;
}
.composer {
  padding: 8px 10px;
  gap: 6px;
  flex: 0 0 auto;
}
.attach {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.thumb {
  position: relative;
}
.thumb img {
  height: 52px;
  border-radius: 6px;
  border: 1px solid var(--line);
  display: block;
}
.x {
  position: absolute;
  top: -5px;
  right: -5px;
  width: 16px;
  height: 16px;
  line-height: 14px;
  padding: 0;
  font-size: 9px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--panel);
  cursor: pointer;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 260px;
  font-size: 12px;
  padding: 2px 4px 2px 8px;
  border-radius: 10px;
  background: var(--soft);
  border: 1px solid var(--line);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.x2 {
  border: 0;
  background: transparent;
  cursor: pointer;
  color: var(--muted);
  font-size: 10px;
}
.warn {
  margin: 0;
  font-size: 12px;
  color: var(--danger);
}
.input-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}
.input-row textarea {
  min-width: 0;
  flex: 1;
  min-height: 34px;
  max-height: 160px;
  resize: none;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
  padding: 7px 10px;
  font: inherit;
  line-height: 1.5;
  outline: none;
}
.input-row textarea:focus {
  border-color: var(--accent);
}
.clip {
  font-size: 16px;
  padding: 4px 6px;
}
.foot small:last-child {
  white-space: nowrap;
}
.foot {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
