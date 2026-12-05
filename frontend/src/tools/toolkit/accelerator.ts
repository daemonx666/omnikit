// Global shortcut accelerators in the format Wails expects ("CmdOrCtrl+Shift+2").

const IS_MAC = typeof navigator !== "undefined" && /Mac/.test(navigator.userAgent);

const CODE_KEYS: Record<string, string> = {
  Space: "Space", Enter: "Enter", Tab: "Tab", Backspace: "Backspace", Delete: "Delete", Escape: "Escape",
  ArrowUp: "Up", ArrowDown: "Down", ArrowLeft: "Left", ArrowRight: "Right", Home: "Home", End: "End",
  PageUp: "Page Up", PageDown: "Page Down", Minus: "-", Equal: "=", BracketLeft: "[", BracketRight: "]",
  Backslash: "\\", Semicolon: ";", Quote: "'", Comma: ",", Period: ".", Slash: "/", Backquote: "`",
};

/**
 * Turn a keydown into a Wails accelerator ("CmdOrCtrl+Shift+2", "Alt+Space").
 * Returns "" for a lone modifier, and null for a key without any modifier
 * (global shortcuts need at least one, except F-keys).
 */
export function acceleratorFromEvent(e: Pick<KeyboardEvent, "code" | "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey">): string | null {
  let key = "";
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3);
  else if (/^Digit[0-9]$/.test(e.code)) key = e.code.slice(5);
  else if (/^F([1-9]|1[0-9]|2[0-4])$/.test(e.code)) key = e.code;
  else if (CODE_KEYS[e.code]) key = CODE_KEYS[e.code];
  else if (["Meta", "Control", "Alt", "Shift"].includes(e.key)) return "";
  if (!key) return null;
  const mods: string[] = [];
  // ⌘ on macOS and Ctrl elsewhere both map to CmdOrCtrl; a real Ctrl on macOS stays Ctrl.
  if (IS_MAC ? e.metaKey : e.ctrlKey) mods.push("CmdOrCtrl");
  if (IS_MAC && e.ctrlKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  if (e.shiftKey) mods.push("Shift");
  if (!mods.length && !/^F\d+$/.test(key)) return null;
  if (mods.length === 1 && mods[0] === "Shift" && !/^F\d+$/.test(key)) return null;
  return [...mods, key].join("+");
}

/** Show an accelerator the platform way: "⌥ Space", "⌘⇧2" on macOS, "Ctrl+Shift+2" elsewhere. */
export function formatAccelerator(acc: string): string {
  if (!acc) return "";
  const parts = acc.split("+");
  if (!IS_MAC) return parts.map((p) => (p === "CmdOrCtrl" || p === "Cmd" ? "Ctrl" : p === "Option" ? "Alt" : p)).join("+");
  const sym: Record<string, string> = { CmdOrCtrl: "⌘", Cmd: "⌘", Command: "⌘", Ctrl: "⌃", Control: "⌃", Alt: "⌥", Option: "⌥", Shift: "⇧" };
  const mods = parts.slice(0, -1).map((p) => sym[p] ?? p).join("");
  const key = parts[parts.length - 1];
  return mods + (key.length > 1 ? " " + key : key);
}
