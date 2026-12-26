<script setup lang="ts">
import { computed, nextTick, onMounted, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { locale } from "../../i18n/i18n";
import { getTool } from "../../tools/registry";
import { pendingInput, hasComparison } from "../../stores/handoff";
import { hasFiles } from "./openFiles";
import { prefs } from "../preferences";
import { canRetain, selectEditor, sessionLimit, undoWindowMs, restoreEditor, leavePlan, type Editor } from "./sessions";
import { dialog, lang, say } from "../store";
import { paletteOpen } from "../../stores/ui";
import ToolView from "../../views/ToolView.vue";
import Icon from "../Icon.vue";
import ToolGlyph from "./ToolGlyph.vue";

const route = useRoute(),
  router = useRouter();
const held = shallowRef<Editor[]>([]),
  current = shallowRef<Editor>();
const modifier = navigator.platform.startsWith("Mac") ? "⌘" : "Ctrl";
const dragging = ref(-1);
const recentlyClosed = shallowRef<{ item: Editor; index: number }>();
const guard = ref<HTMLDialogElement>();
let resolveGuard: ((leave: boolean) => void) | undefined;
let releaseTimer: ReturnType<typeof setTimeout> | undefined;
function discardClosed() {
  clearTimeout(releaseTimer);
  recentlyClosed.value = undefined;
}
function answer(leave: boolean) {
  const settle = resolveGuard;
  resolveGuard = undefined;
  guard.value?.close();
  settle?.(leave);
}
const stopGuard = router.beforeResolve((to, from) => {
  if (from.name !== "tool" || !current.value || to.fullPath === from.fullPath) return;
  const plan = leavePlan(current.value, held.value, prefs.rememberEditors);
  if (plan === "keep") keep(current.value);
  if (plan !== "ask") return;
  if (!guard.value || resolveGuard) return false;
  return new Promise<boolean>((resolve) => {
    resolveGuard = resolve;
    guard.value!.showModal();
  });
});
watch(
  () => prefs.rememberEditors,
  (enabled) => {
    if (!enabled) discardClosed();
  },
);
function reopen() {
  const last = recentlyClosed.value;
  if (!last) return;
  if (held.value.length >= sessionLimit) {
    say(lang("先关闭一个标签以恢复上次内容", "Close a tab to make space"));
    return;
  }
  const restored = restoreEditor(held.value, last.item, last.index);
  const stay = restored.length === sessionLimit && leavePlan(current.value, held.value, prefs.rememberEditors) === "keep";
  held.value = restored;
  discardClosed();
  if (!stay) go(last.item);
}
function editing(item: Editor, e: Event) {
  if (item !== current.value || !canRetain(item.id)) return;
  const node = e.target;
  if (
    node instanceof HTMLTextAreaElement ||
    (node instanceof HTMLInputElement && !["search", "checkbox", "radio", "range", "button"].includes(node.type))
  )
    item.edited = true;
}

function shortcut(e: KeyboardEvent) {
  if (
    e.isComposing ||
    e.defaultPrevented ||
    e.altKey ||
    e.repeat ||
    dialog.value ||
    paletteOpen.value ||
    document.querySelector("dialog[open]")
  )
    return;
  if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === "t" && recentlyClosed.value) {
    e.preventDefault();
    reopen();
    return;
  }
  if (e.ctrlKey && e.key === "Tab" && held.value.length) {
    e.preventDefault();
    const at = current.value ? held.value.indexOf(current.value) : -1;
    const next =
      at < 0
        ? e.shiftKey
          ? held.value.length - 1
          : 0
        : (at + (e.shiftKey ? -1 : 1) + held.value.length) % held.value.length;
    go(held.value[next]);
    return;
  }
  if (e.shiftKey) return;
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "w" && current.value && held.value.includes(current.value)) {
    e.preventDefault();
    void close(current.value);
    return;
  }
  if ((e.metaKey || e.ctrlKey) && /^[1-5]$/.test(e.key)) {
    const next = held.value[Number(e.key) - 1];
    if (next) {
      e.preventDefault();
      go(next);
    }
  }
}
function reorder(to: number) {
  const i = dragging.value;
  dragging.value = -1;
  if (i < 0 || i >= held.value.length || i === to) return;
  const items = held.value.slice();
  items.splice(to, 0, items.splice(i, 1)[0]);
  held.value = items;
}
onMounted(() => window.addEventListener("keydown", shortcut));
onBeforeUnmount(() => {
  window.removeEventListener("keydown", shortcut);
  stopGuard();
  answer(false);
  discardClosed();
});
let count = 0;
const editors = computed(() => {
  const value = current.value;
  const mounted = value && !held.value.includes(value) ? [...held.value, value] : held.value;
  const closed = recentlyClosed.value?.item;
  return closed && !mounted.includes(closed) ? [...mounted, closed] : mounted;
});
const title = (item: Editor) => {
  const name = getTool(item.id)?.name[locale.value] ?? item.id;
  const custom = item.label?.();
  if (custom) return custom;
  const same = editors.value.filter((x) => x.id === item.id && x !== recentlyClosed.value?.item);
  return same.length > 1 ? name + " " + (same.indexOf(item) + 1) : name;
};
function go(item: Editor) {
  if (item !== current.value) void router.push({ path: "/tool/" + item.id, query: { slot: String(item.key) } });
}
watch(
  () => route.fullPath,
  () => {
    if (route.name !== "tool") {
      current.value = undefined;
      return;
    }
    const id = String(route.params.id);
    const incoming = hasFiles(id) || pendingInput.value?.toolId === id || (id === "text.diff" && hasComparison());
    const match = selectEditor(held.value, id, String(route.query.slot ?? ""), incoming);
    current.value = match ?? { id, key: ++count, incoming };
    nextTick(() =>
      document
        .querySelector(".main .strip")
        ?.querySelector('[aria-current="page"]')
        ?.scrollIntoView({ block: "nearest", inline: "nearest" }),
    );
  },
  { immediate: true },
);
function keep(item: Editor) {
  if (held.value.length >= sessionLimit) {
    say(lang("最多保留 5 个标签，请先关闭一个。", "Close a tab before keeping another (limit 5)."));
    return;
  }
  if (!canRetain(item.id) || held.value.includes(item)) return;
  held.value = [...held.value, item];
  nextTick(() =>
    document.querySelector(".main .strip")?.lastElementChild?.scrollIntoView({ block: "nearest", inline: "nearest" }),
  );
}
let closing = false;
async function close(item: Editor) {
  const i = held.value.indexOf(item);
  if (i < 0 || closing) return;
  closing = true;
  try {
    if (item === current.value) {
      const another = held.value[i + 1] ?? held.value[i - 1];
      const target = another ? { path: "/tool/" + another.id, query: { slot: String(another.key) } } : "/workspace/tools";
      if (await router.push(target)) return;
    }
    if (item === current.value) return;
    const preserve = prefs.rememberEditors && (item.hasWork?.() ?? (item.edited || item.incoming));
    if (preserve) {
      // One reversible close. A second close or an explicit release discards the previous instance.
      discardClosed();
      recentlyClosed.value = { item, index: i };
      releaseTimer = setTimeout(discardClosed, undoWindowMs);
    }
    held.value = held.value.filter((v) => v !== item);
  } finally {
    closing = false;
  }
}
</script>
<template>
  <TransitionGroup
    tag="nav"
    v-if="held.length"
    name="tab-flow"
    :aria-label="lang('本次保留的工具', 'Kept tools')"
    class="strip drag"
  >
    <div
      v-for="(item, i) in held"
      :key="item.key"
      class="slot no-drag"
      :class="{ active: current === item, dragging: dragging === i }"
      draggable="true"
      @auxclick.middle.prevent="close(item)"
      @dragstart="dragging = i"
      @dragend="dragging = -1"
      @dragover.prevent
      @drop.prevent="reorder(i)"
    >
      <button
        class="tab"
        :aria-current="current === item ? 'page' : undefined"
        @click="go(item)"
        :title="title(item) + ' · ' + modifier + ' ' + (i + 1)"
      >
        <ToolGlyph :id="item.id" :size="22" /><span class="wb-clip">{{ title(item) }}</span>
      </button>
      <button
        class="close"
        :title="lang('关闭标签', 'Close tab') + ' · ' + title(item) + ' · ' + modifier + ' W'"
        :aria-label="lang('关闭标签', 'Close tab') + ' ' + title(item)"
        @click="close(item)"
      >
        <Icon name="x" :size="13" />
      </button>
    </div>
  </TransitionGroup>
  <div
    v-for="item in editors"
    :key="item.key"
    v-show="current === item"
    class="sheet"
    @input.capture="editing(item, $event)"
    :inert="current !== item || undefined"
  >
    <ToolView :id="item.id" :active="current === item" :session="item">
      <button
        v-if="canRetain(item.id) && !held.includes(item)"
        class="keep"
        @click="keep(item)"
        :title="lang('切换工具时保留输入，仅本窗口有效', 'Keep inputs while switching tools, in this window only')"
      >
        <Icon name="panels-top-left" :size="15" /><span>{{ lang("保留标签", "Keep tab") }}</span>
      </button>
    </ToolView>
  </div>
  <Transition name="close-message">
    <div v-if="recentlyClosed" role="status" class="undo-strip no-drag">
      <Icon name="panels-top-left" :size="15" />
      <span class="wb-clip">{{ lang("已关闭", "Closed") }} · {{ getTool(recentlyClosed.item.id)?.name[locale] }}</span>
      <button class="recover" @click="reopen" :title="modifier + ' ⇧ T'">{{ lang("撤销", "Undo") }}</button>
      <button
        class="release"
        :title="lang('立即释放临时内容', 'Discard now')"
        :aria-label="lang('立即释放临时内容', 'Discard now')"
        @click="discardClosed"
      >
        <Icon name="x" :size="14" />
      </button>
    </div>
  </Transition>
  <dialog class="deck-guard no-drag" ref="guard" aria-labelledby="tab-guard-title" @cancel.prevent="answer(false)">
    <h2 id="tab-guard-title">{{ lang("已保留 5 个标签", "5 tabs already kept") }}</h2>
    <p>
      {{
        lang(
          "继续切换会丢弃当前工具的临时内容。你可以先关闭一个标签，或保存结果。",
          "Leaving will discard your current work. Close another tab or save your result first.",
        )
      }}
    </p>
    <div>
      <button class="btn" @click="answer(true)">{{ lang("放弃并切换", "Discard and leave") }}</button>
      <button class="btn primary" autofocus @click="answer(false)">{{ lang("继续编辑", "Keep editing") }}</button>
    </div>
  </dialog>
</template>
<style scoped>
.deck-guard {
  width: min(390px, 88vw);
  padding: 22px;
  border: 1px solid var(--line);
  border-radius: 17px;
  box-shadow: var(--shadow-float);
  background: var(--panel);
  color: var(--text);
}
.deck-guard::backdrop {
  background: #10111652;
  backdrop-filter: blur(3px);
}
.deck-guard h2 {
  font-size: 17px;
  margin: 0 0 10px;
}
.deck-guard p {
  font-size: 13px;
  line-height: 1.65;
  color: var(--muted);
  margin: 0 0 20px;
}
.deck-guard > div {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
.deck-guard .btn {
  padding: 7px 13px;
  border: 1px solid var(--line);
  border-radius: 8px;
  color: var(--text);
  background: var(--panel);
}
.deck-guard .btn.primary {
  background: var(--action);
  color: var(--action-ink);
}
.undo-strip {
  position: fixed;
  left: 50%;
  bottom: 44px;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 10px;
  max-width: min(520px, 75vw);
  padding: 6px 6px 6px 13px;
  box-shadow: var(--shadow-float);
  background: var(--action);
  color: var(--action-ink);
  border: 1px solid var(--line);
  z-index: 25;
  border-radius: 11px;
  font-size: 12px;
}
.undo-strip button {
  display: flex;
  align-items: center;
  gap: 5px;
  color: inherit;
  border: 0;
  background: transparent;
  cursor: pointer;
  border-radius: 7px;
  flex: none;
  padding: 6px;
}
.undo-strip button.recover {
  padding-inline: 10px;
  background: color-mix(in srgb, currentColor 14%, transparent);
  font-weight: 600;
}
.undo-strip button:hover {
  background: color-mix(in srgb, currentColor 22%, transparent);
}
.close-message-enter-active,
.close-message-leave-active {
  transition:
    opacity 0.16s ease,
    transform 0.18s var(--ease);
}
.close-message-enter-from,
.close-message-leave-to {
  opacity: 0;
  transform: translate(-50%, 8px);
}
.slot .tab .wb-clip {
  max-width: 176px;
}
@media (prefers-reduced-motion: reduce) {
  .close-message-enter-active,
  .close-message-leave-active {
    transition: none;
  }
}

.sheet {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.strip,
.slot,
.tab,
.keep,
.close {
  display: flex;
  align-items: center;
}
.strip {
  flex: none;
  overflow-x: auto;
  gap: 5px;
  padding: 5px 12px;
  min-height: 40px;
  border-bottom: 1px solid var(--line);
  background: var(--bg);
  scrollbar-width: thin;
}
.slot {
  border: 1px solid transparent;
  border-radius: 8px;
  color: var(--muted);
  padding: 2px;
  flex: none;
}
button {
  background: none;
  border: 0;
  color: inherit;
  border-radius: 6px;
}
.tab {
  gap: 7px;
  padding: 0 6px 0 2px;
  font-size: 12px;
  max-width: 180px;
  white-space: nowrap;
}
.active {
  background: var(--panel);
  border-color: var(--line);
  color: var(--accent);
  box-shadow: var(--wb-shadow);
}
.close {
  padding: 4px;
  color: var(--muted);
}
.close:hover,
.keep:hover,
.slot:not(.active):hover {
  background: var(--soft);
  color: var(--text);
}
.keep {
  gap: 5px;
  padding: 5px 8px;
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
}
@media (max-width: 1030px) {
  .keep span {
    display: none;
  }
}
.slot {
  min-width: 0;
  flex: 0 1 auto;
  transition:
    background 0.16s,
    color 0.16s;
}
.slot.active {
  flex-shrink: 0;
  color: var(--text);
  box-shadow: 0 1px 3px #281c0b09;
}
.slot.dragging {
  opacity: 0.4;
}
.slot .tab {
  min-width: 46px;
  padding-block: 1px;
}
.close {
  opacity: 0.55;
}
.slot:hover .close,
.slot.active .close,
.slot:focus-within .close {
  opacity: 1;
}
.tab-flow-move,
.tab-flow-enter-active {
  transition:
    transform 0.24s var(--ease),
    opacity 0.18s;
}
.tab-flow-enter-from {
  transform: translateX(-7px);
  opacity: 0;
}
.sheet:not([inert]) {
  animation: fade-in 0.15s var(--ease);
}
</style>
