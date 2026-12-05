// Encoding ids shared with Go (internal/tools/filetools/encoding.go).
export const SOURCE_IDS = ["utf-8", "utf-8-bom", "gb18030", "big5", "shift_jis", "euc-kr", "windows-1252", "utf-16le", "utf-16be"] as const;
export const TARGET_IDS = ["utf-8", "utf-8-bom", "gb18030", "gbk", "big5", "shift_jis", "utf-16le"] as const;

const LABELS: Record<string, string> = {
  ascii: "ASCII",
  "utf-8": "UTF-8",
  "utf-8-bom": "UTF-8 BOM",
  "utf-16le": "UTF-16 LE",
  "utf-16be": "UTF-16 BE",
  gb18030: "GB18030 / GBK",
  gbk: "GBK",
  big5: "Big5",
  shift_jis: "Shift_JIS",
  "euc-kr": "EUC-KR",
  "windows-1252": "Windows-1252",
};

export function encodingLabel(id: string): string {
  return LABELS[id] ?? id;
}

/** Target labels carry the BOM hint that matters when saving. */
export function targetLabel(id: string): string {
  if (id === "utf-16le") return "UTF-16 LE (with BOM)";
  if (id === "gb18030") return "GB18030";
  return encodingLabel(id);
}

/** Go says "gb18030 → utf-8" in a result note; show it with readable names. */
export function prettyNote(note: string | undefined): string {
  if (!note) return "";
  const m = note.split(" → ");
  return m.length === 2 ? `${encodingLabel(m[0])} → ${encodingLabel(m[1])}` : note;
}
