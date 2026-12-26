import { reactive, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import type { Settings } from "../../bindings/github.com/daemonx666/omnikit/internal/settings/models";
import * as AppService from "../../bindings/github.com/daemonx666/omnikit/internal/appsvc/service";
import { locale, resolveLocale } from "../i18n/i18n";

export type { Settings };

const LOCAL_KEY = "omnikit.settings";

/** Mirrors settings.Defaults() in Go; used when running the front end alone (vite dev in a browser). */
export function defaultSettings(): Settings {
  return {
    language: "system",
    theme: "system",
    shortcuts: { palette: "Alt+Space" },
    keepRunning: true,
    clipboardHistory: { enabled: false, maxItems: 500, keepDays: 30, encrypt: true, images: true },
    outputMode: "beside",
    outputFolder: "",
    clipboardDetect: true,
    favorites: ["dev.json-format", "image.compress", "pdf.merge", "dev.timestamp"],
    recent: [],
    networkTools: ["converters.currency", "dev.http-client", "text.dictionary", "file.lan-transfer", "audio.speech-to-text", "video.subtitles", "image.remove-bg"],
    binaryPaths: {},
    aiProviders: [],
    aiDefault: { provider: "", model: "" },
    aiToolModels: {},
    aiCustomTools: [],
    updateCheck: true,
    updateSkip: "",
    updateLastCheck: 0,
    launchAtLogin: false,
  };
}

export const settings = reactive<Settings>(defaultSettings());
export const settingsError = ref<string | null>(null);
let inWails = false;
/** True when running inside the desktop app (Go services reachable), false in browser-only dev. */
export const isInApp = () => inWails;
let loaded = false;

export async function loadSettings() {
  try {
    Object.assign(settings, await AppService.GetSettings());
    inWails = true;
  } catch {
    const raw = localStorage.getItem(LOCAL_KEY);
    if (raw) {
      try {
        Object.assign(settings, JSON.parse(raw));
      } catch {
        /* ignore a corrupt dev copy */
      }
    }
  }
  settings.favorites ??= [];
  settings.recent ??= [];
  settings.networkTools ??= [];
  settings.binaryPaths ??= {};
  settings.shortcuts ??= {};
  settings.aiProviders ??= [];
  settings.aiToolModels ??= {};
  settings.aiCustomTools ??= [];
  loaded = true;
  if (inWails) listenForRemoteChanges();
  applyLocale();
  applyTheme();
}

let saveTimer: ReturnType<typeof setTimeout> | undefined;
/** True from a local change until its save finishes; remote updates wait (are skipped) meanwhile. */
let localPending = false;
async function persist() {
  const snapshot = JSON.parse(JSON.stringify(settings)) as Settings;
  if (!inWails) {
    localStorage.setItem(LOCAL_KEY, JSON.stringify(snapshot));
    return;
  }
  try {
    await AppService.SaveSettings(snapshot);
    settingsError.value = null;
  } catch (e) {
    settingsError.value = String(e);
  } finally {
    localPending = false;
  }
}

// Settings saved by another window (the main window and floating windows each
// hold a copy). Applying them must not trigger a save of our own.
let applyingRemote = false;
let listening = false;
function listenForRemoteChanges() {
  if (listening) return;
  listening = true;
  Events.On("settings:changed", (ev: { data: Settings }) => {
    const next = ev.data;
    if (!next || localPending || JSON.stringify(next) === JSON.stringify(settings)) return;
    applyingRemote = true;
    Object.assign(settings, next);
  });
}

watch(
  settings,
  () => {
    if (!loaded) return;
    applyLocale();
    applyTheme();
    if (applyingRemote) {
      applyingRemote = false;
      return;
    }
    localPending = true;
    clearTimeout(saveTimer);
    saveTimer = setTimeout(persist, 250);
  },
  { deep: true },
);

function applyLocale() {
  locale.value = resolveLocale(settings.language);
  document.documentElement.lang = locale.value;
}

const darkQuery = window.matchMedia?.("(prefers-color-scheme: dark)");
function applyTheme() {
  const dark = settings.theme === "dark" || (settings.theme === "system" && !!darkQuery?.matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
}
darkQuery?.addEventListener?.("change", applyTheme);

export function isFavorite(id: string) {
  return (settings.favorites ?? []).includes(id);
}

export function toggleFavorite(id: string) {
  const f = settings.favorites ?? [];
  settings.favorites = f.includes(id) ? f.filter((x) => x !== id) : [...f, id];
}

export const MAX_RECENT = 12;
export function markRecent(id: string) {
  settings.recent = [id, ...(settings.recent ?? []).filter((x) => x !== id)].slice(0, MAX_RECENT);
}

export async function resetSettings() {
  if (inWails) {
    try {
      Object.assign(settings, await AppService.ResetSettings());
      return;
    } catch (e) {
      settingsError.value = String(e);
    }
  }
  Object.assign(settings, defaultSettings());
}
