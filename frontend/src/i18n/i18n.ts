import { computed, ref } from "vue";
import type { Locale } from "../tools/types";
import zhCN from "./locales/zh-CN.json";
import en from "./locales/en.json";

export type MessageKey = keyof typeof zhCN;
export const MESSAGES: Record<Locale, Record<MessageKey, string>> = { "zh-CN": zhCN, en };

/** Resolve "system" to a supported locale using the WebView's language. */
export function resolveLocale(pref: string, navLang = typeof navigator !== "undefined" ? navigator.language : "en"): Locale {
  if (pref === "zh-CN" || pref === "en") return pref;
  return navLang.toLowerCase().startsWith("zh") ? "zh-CN" : "en";
}

export const locale = ref<Locale>(resolveLocale("system"));

export function translate(loc: Locale, key: MessageKey, params?: Record<string, string | number>): string {
  const msg = MESSAGES[loc][key] ?? MESSAGES.en[key] ?? key;
  return params ? msg.replace(/\{(\w+)\}/g, (_, k) => String(params[k] ?? `{${k}}`)) : msg;
}

export function useI18n() {
  const t = (key: MessageKey, params?: Record<string, string | number>) => translate(locale.value, key, params);
  return { t, locale: computed(() => locale.value) };
}
