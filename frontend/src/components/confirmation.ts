import { onScopeDispose, shallowRef } from "vue";
import { locale } from "../i18n/i18n";

// WKWebView does not guarantee a JavaScript confirm panel. Keep a single
// application dialog and cancel it if the requesting page goes away.
type Question = {
  key: symbol;
  message: string;
  accept: string;
  destructive: boolean;
  resolve: (accepted: boolean) => void;
};
export const question = shallowRef<Question>();
export function reply(key: symbol, approved: boolean) {
  const active = question.value;
  if (active?.key !== key) return;
  question.value = undefined;
  active.resolve(approved);
}
export function useConfirmation() {
  let disposed = false;
  let owned: symbol | undefined;
  onScopeDispose(() => {
    disposed = true;
    if (owned) reply(owned, false);
  });
  return (message: string, accept = locale.value === "zh-CN" ? "确认" : "Confirm", destructive = false) => {
    if (disposed || question.value || !message.trim()) return Promise.resolve(false);
    const key = Symbol();
    owned = key;
    return new Promise<boolean>((resolve) => {
      question.value = { key, message, accept, destructive, resolve };
    });
  };
}
