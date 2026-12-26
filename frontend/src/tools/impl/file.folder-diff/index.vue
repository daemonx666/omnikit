<script setup lang="ts">
import { computed, getCurrentInstance, onBeforeUnmount, onMounted, ref, shallowRef } from "vue";
import { useRouter } from "vue-router";
import { Call } from "@wailsio/runtime";
import { isInApp } from "../../../stores/settings";
import { lang } from "../../../workbench/store";
import { useToolI18n } from "../../toolkit/i18n";
import { pickFolder, onFilesDropped, statFile } from "../../toolkit/files";
import { saveFile } from "../../toolkit/file";
import { useWorkingDocument } from "../../../workbench/tools/workingDocument";
import { receiveFiles, stageFiles } from "../../../workbench/tools/openFiles";
import Icon from "../../../workbench/Icon.vue";
import FolderBadge from "./FolderBadge.vue";
import FolderResults from "./FolderResults.vue";
import {
  compareLocal,
  nativeFolder,
  uploadedFolder,
  resolveEntry,
  sorted,
  type Folder,
  type Comparison,
  type FolderRow,
} from "./folders";
import { examplePair } from "./examples";
import messages from "./messages";

const { t } = useToolI18n(messages);
const router = useRouter();
const id = "file.folder-diff",
  rootId = "folder-diff-" + getCurrentInstance()?.uid;
const service = "github.com/daemonx666/omnikit/internal/filesvc.Service.";
const root = ref<HTMLElement>(),
  picker = ref<HTMLInputElement>(),
  table = ref<InstanceType<typeof FolderResults>>();
const sides = [0, 1] as const;
const folders = shallowRef<[Folder?, Folder?]>([]);
const comparison = shallowRef<Comparison>();
const running = ref(false),
  choosing = ref(false),
  saving = ref(false),
  ignore = ref(true),
  message = ref(""),
  error = ref(false),
  progress = ref("");
const ready = computed(() => !!folders.value[0] && !!folders.value[1]);
const example = computed(() => folders.value.some((f) => f?.type === "local" && f.example));
const native = computed(() => folders.value[0]?.type === "native");
let side: 0 | 1 = 0,
  job = 0,
  disposed = false,
  stop = () => {},
  abort: (() => void) | undefined;
let flash: ReturnType<typeof setTimeout> | undefined;
useWorkingDocument(
  () => folders.value.some(Boolean),
  () => folders.value[1]?.name || folders.value[0]?.name || "",
);
function tell(text = "", bad = false) {
  clearTimeout(flash);
  message.value = text;
  error.value = bad;
  if (text && !bad) flash = setTimeout(() => (message.value = ""), 2900);
}
function failure(e: unknown) {
  const reason = String(e);
  tell(t(reason.includes("FOLDER_LIMIT") ? "limit" : reason.includes("FOLDER_INVALID") ? "invalid" : "fail"), true);
}
function stopJob() {
  ++job;
  abort?.();
  abort = undefined;
  running.value = false;
  progress.value = "";
}
async function run() {
  const [a, b] = folders.value;
  if (!a || !b) return;
  stopJob();
  const version = job;
  running.value = true;
  comparison.value = undefined;
  tell();
  try {
    let result: Comparison;
    if (a.type === "native" && b.type === "native") {
      const call = Call.ByName(service + "CompareFolders", a.root, b.root, ignore.value);
      abort = () => {
        void call.cancel().catch(() => undefined);
      };
      result = await call;
    } else if (a.type === "local" && b.type === "local") {
      const ctl = new AbortController();
      abort = () => ctl.abort();
      result = await compareLocal(a, b, ignore.value, ctl.signal, (n, total) => {
        if (version === job && total) progress.value = Math.round((n / total) * 100) + "%";
      });
    } else throw Error("FOLDER_INVALID");
    if (version !== job || disposed) return;
    if (!result || !Array.isArray(result.rows)) throw Error();
    comparison.value = { ...result, rows: sorted(result.rows) };
  } catch (e) {
    if (!disposed && version === job) failure(e);
  } finally {
    if (version === job) {
      abort = undefined;
      running.value = false;
      progress.value = "";
    }
  }
}
function load(pair: [Folder?, Folder?]) {
  stopJob();
  tell();
  folders.value = pair;
  comparison.value = undefined;
  if (ready.value) void run();
}
function assign(f: Folder, i: 0 | 1) {
  const pair: [Folder?, Folder?] = example.value ? [] : [...folders.value];
  pair[i] = f;
  load(pair);
}
function clear(i: 0 | 1) {
  const pair: [Folder?, Folder?] = [...folders.value];
  pair[i] = undefined;
  load(pair);
}
function cancel() {
  stopJob();
  tell(t("cancelled"));
}
async function choose(i: 0 | 1) {
  if (choosing.value) return;
  if (!isInApp()) {
    side = i;
    if (picker.value) {
      picker.value.value = "";
      picker.value.click();
    }
    return;
  }
  const version = job;
  choosing.value = true;
  try {
    const path = await pickFolder(t(i ? "right" : "left"));
    if (!disposed && version === job && path) assign(nativeFolder(path), i);
  } catch (e) {
    if (!disposed && version === job) failure(e);
  } finally {
    choosing.value = false;
  }
}
function importBrowser() {
  const files = Array.from(picker.value?.files ?? []);
  if (!files.length) return;
  try {
    assign(uploadedFolder(files), side);
  } catch (e) {
    failure(e);
  } finally {
    if (picker.value) picker.value.value = "";
  }
}
async function drop(paths: string[], which?: 0 | 1) {
  if (!paths.length) return;
  const version = job;
  if (paths.length > 2) {
    tell(t("invalid"), true);
    return;
  }
  try {
    const stats = await Promise.all(paths.map((path) => statFile(path)));
    if (disposed || version !== job || root.value?.closest("[inert]")) return;
    if (stats.some((info) => !info.isDir)) throw Error("FOLDER_INVALID");
    if (paths.length === 2) load([nativeFolder(paths[0]), nativeFolder(paths[1])]);
    else assign(nativeFolder(paths[0]), which ?? (folders.value[0] && !folders.value[1] ? 1 : 0));
  } catch {
    if (version === job && !disposed) tell(t("invalid"), true);
  }
}
async function inspect(row: FolderRow, target: string) {
  const [l, r] = folders.value;
  if (!l || !r || running.value || root.value?.closest("[inert]")) return;
  try {
    const missing = () => new File([], lang("此侧不存在", "Absent on this side"), { type: "text/plain" });
    const files = [
      row.status === "added" ? missing() : resolveEntry(l, row.path),
      row.status === "removed" ? missing() : resolveEntry(r, row.path),
    ];
    const clear = stageFiles(target, files);
    try {
      if (await router.push("/tool/" + target)) clear();
      else setTimeout(clear, 15000);
    } catch (e) {
      clear();
      throw e;
    }
  } catch (e) {
    failure(e);
  }
}
async function reveal(row: FolderRow, which: 0 | 1) {
  const f = folders.value[which];
  if (!f || f.type !== "native") return;
  try {
    await Call.ByName(service + "Reveal", resolveEntry(f, row.path));
  } catch (e) {
    failure(e);
  }
}
async function save() {
  if (!table.value?.count || saving.value) return;
  saving.value = true;
  try {
    if (await saveFile("folder-changes.json", table.value.asJSON())) tell(t("succesful"));
  } catch (e) {
    failure(e);
  } finally {
    saving.value = false;
  }
}
function toggleIgnore() {
  ignore.value = !ignore.value;
  if (ready.value) void run();
}
onMounted(() => {
  const incoming = receiveFiles(id);
  if (incoming.length && incoming.every((f) => typeof f === "string")) void drop(incoming as string[]);
  stop = onFilesDropped(({ paths, target }) => {
    if (!root.value || root.value.closest("[inert]")) return;
    if (target && ![rootId, rootId + "-0", rootId + "-1"].includes(target)) return;
    void drop(paths, target === rootId + "-0" ? 0 : target === rootId + "-1" ? 1 : undefined);
  });
});
onBeforeUnmount(() => {
  disposed = true;
  stopJob();
  stop();
  clearTimeout(flash);
});
</script>
<template>
  <section
    class="tool-page folders"
    :class="{ blank: !comparison }"
    :id="rootId"
    ref="root"
    data-file-drop-target
    @dragover.prevent
    @drop.prevent="!isInApp() && tell(t('pick'), true)"
  >
    <input type="file" multiple ref="picker" hidden webkitdirectory @change="importBrowser" />
    <div v-if="!comparison" class="intro">
      <h2>{{ isInApp() ? t("drop") : t("pick") }}</h2>
      <p>{{ t("hint") }}</p>
    </div>
    <div class="controls">
      <div class="pair">
        <template v-for="i in sides" :key="i">
          <button
            v-if="i"
            class="swap icon"
            :title="t('switch')"
            :aria-label="t('switch')"
            :disabled="running || !folders.some(Boolean)"
            @click="load([folders[1], folders[0]])"
          >
            <Icon name="arrow-left-right" :size="16" />
          </button>
          <div class="holder" :class="{ assigned: !!folders[i] }" :id="rootId + '-' + i" data-file-drop-target>
            <button class="pick-side" :disabled="running || choosing" @click="choose(i)">
              <FolderBadge :right="!!i" />
              <span class="folder-name">
                <small>{{ t(i ? "right" : "left") }}</small>
                <b class="wb-clip" :title="folders[i]?.name">{{ folders[i]?.name || t("choose") }}</b>
              </span>
              <Icon class="change" name="chevrons-up-down" :size="14" />
            </button>
            <button
              v-if="folders[i] && !running"
              class="release icon"
              :title="t('close')"
              :aria-label="t('close') + ' ' + t(i ? 'right' : 'left')"
              @click="clear(i)"
            >
              <Icon name="x" :size="13" />
            </button>
          </div>
        </template>
      </div>
      <div class="tools">
        <span v-if="example" class="sample-label">{{ t("sampleLabel") }}</span>
        <span class="local" v-else><Icon name="shield-check" :size="14" />{{ t("readOnly") }}</span>
        <label class="ignore" title=".git · .hg · .svn · node_modules · .DS_Store · Thumbs.db">
          <input type="checkbox" :checked="ignore" :disabled="running" @change="toggleIgnore" />{{ t("ignore") }}
        </label>
        <div class="spacer" />
        <button v-if="!comparison && !running && !folders.some(Boolean)" class="btn sample" @click="load(examplePair())">
          {{ t("sample") }}<Icon name="chevron-right" :size="14" />
        </button>
        <button v-if="running" class="btn cancel" @click="cancel">{{ t("cancel") }}</button>
        <button v-else-if="ready" class="btn refresh" @click="run">
          <Icon name="refresh-cw" :size="14" />{{ comparison ? t("refresh") : t("compare") }}
        </button>
        <button
          v-if="comparison"
          class="btn primary export"
          :title="t('exportHint')"
          :disabled="!table?.count || saving"
          @click="save"
        >
          <Icon name="file-down" :size="14" />{{ t("export") }}
        </button>
      </div>
    </div>
    <div v-if="message" class="feedback" :role="error ? 'alert' : 'status'" :class="{ error }">
      <Icon :name="error ? 'circle-alert' : 'circle-check-big'" :size="15" />{{ message
      }}<button class="icon" :aria-label="t('dismiss')" @click="tell()"><Icon name="x" :size="13" /></button>
    </div>
    <div v-if="running" class="loading" role="status">
      <Icon name="refresh-cw" :size="14" />{{ t("loading") }} {{ progress }}
    </div>
    <FolderResults
      v-if="comparison"
      ref="table"
      :result="comparison"
      :ignore-common="ignore"
      :native="native"
      @inspect="inspect"
      @reveal="reveal"
      @failure="tell(t('fail'), true)"
    />
  </section>
</template>
<style scoped src="./folders.css"></style>
