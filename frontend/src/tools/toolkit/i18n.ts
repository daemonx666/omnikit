import { locale } from "../../i18n/i18n";

/** Messages for one tool, kept next to the tool. Both locales must have the same keys (tested). */
export type ToolMessages<K extends string = string> = { "zh-CN": Record<K, string>; en: Record<K, string> };

export function defineMessages<K extends string>(m: { "zh-CN": Record<K, string>; en: Record<K, string> }): ToolMessages<K> {
  return m;
}

/** `t("key", { n: 3 })` using the current UI language; `{name}` placeholders are filled from params. */
export function useToolI18n<K extends string>(m: ToolMessages<K>) {
  const t = (key: K, params?: Record<string, string | number>): string => {
    const msg = m[locale.value]?.[key] ?? m.en[key] ?? key;
    return params ? msg.replace(/\{(\w+)\}/g, (_, k) => String(params[k] ?? `{${k}}`)) : msg;
  };
  return { t, locale };
}
