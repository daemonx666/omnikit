// Only opt-in non-sensitive options. Never persist a tool's source, credentials,
// free text, prompt, device IDs, file paths, request headers or clipboard data.
export const presetDefaults: Record<string, Record<string, unknown>> = {
  "dev.json-format": { indent: 2, sortKeys: false },
  "dev.base64": { direction: "auto", urlSafe: false, padding: true, dataUrl: false },
  "dev.timestamp": { zone: "local", unit: "auto" },
  "dev.url": { action: "encode", mode: "component" },
  "dev.xml-format": { indent: 2 },
  "dev.json-convert": { from: "json", to: "yaml", indent: 2, inferTypes: true, expandKeys: false },
  "dev.code-format": { lang: "js", printWidth: 80, tabWidth: 2, semi: true, singleQuote: false },
  "dev.sql-format": { dialect: "sql", keywordCase: "upper", indent: 2 },
  "dev.id-gen": { type: "uuid4", count: 10, uppercase: false, hyphens: true, nanoLength: 21 },
  "text.cjk-spacing": { keepCode: true, keepLinks: true, normalizePunct: false, removeCjkSpaces: false },
  "text.zh-convert": { kind: "s2t", variant: "t" },
  "text.diff": { mode: "lines", view: "side", ignoreWhitespace: false, ignoreCase: false, collapse: true },
  "text.find-replace": { regex: false, caseSensitive: false, wholeWord: false, multiline: false },
  "text.to-image": { width: 750, fontSize: 32, lineHeight: 1.7, padding: 56, theme: "light" },
  "text.md-wechat": { theme: "clean", fontSize: 16, hardBreaks: false, imageCaptions: true },
  "text.markdown": { view: "split" },
  "image.compress": {
    opts: { quality: 75, format: "keep", maxDim: null, reduceColors: false, colors: 256, strip: true, background: "#ffffff" },
  },
  "image.convert": { opts: { format: "jpeg", quality: 90, background: "#ffffff" } },
  "image.compress-target": { opts: { value: 500, unit: "KB", format: "keep", minQuality: 30, background: "#ffffff" } },
  "image.resize": { opts: { mode: "width", width: 1280, height: 720, percent: 50, noUpscale: true, quality: 92 } },
  "image.strip-exif": { opts: { keepOrientation: false } },
  "office.merge-sheets": { mode: "single", sheets: "first", header: true, sourceColumn: false, numbers: true },
  "office.workday": { mode: "count", includeStart: true, includeEnd: true },
  "converters.length": { unit: "m", digits: 10 },
  "converters.calculator": { deg: true },
  "design.icon-library": { size: 48, stroke: 2, useColor: false, color: "#2f6bff", scale: 2 },
  "data.quick-chart": { kind: "bar", legend: true, dataLabels: false, bg: "white" },
  "data.csv-editor": { colW: 160 },
  "video.extract-audio": { opts: { format: "auto", bitrate: 192 } },
  "video.subtitles": { language: "auto", translate: false, srt: true, vtt: false, maxChars: 0, maxLines: 2, burn: false },
};
function clean(key: string, value: unknown, standard: unknown): unknown {
  if (standard === null) return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : null;
  if (typeof standard === "object") {
    const from = value && typeof value === "object" ? value : {};
    return Object.fromEntries(Object.entries(standard).map(([k, v]) => [k, clean(k, (from as Record<string, unknown>)[k], v)]));
  }
  if (key === "indent" && value === "tab") return value;
  if (typeof value !== typeof standard) return standard;
  if (typeof value === "string" && !/^[\w.+#:/-]{1,48}$/.test(value)) return standard;
  if (typeof value === "number" && (!Number.isFinite(value) || value < 0 || value > 1000000)) return standard;
  return value;
}
export function readPreset(toolId: string, storage: Storage): Record<string, unknown> | null {
  if (!Object.hasOwn(presetDefaults, toolId)) return null;
  const result: Record<string, unknown> = {};
  for (const [key, fallback] of Object.entries(presetDefaults[toolId])) {
    try {
      const raw = storage.getItem(`omnikit.tool.${toolId}.${key}`);
      result[key] = clean(key, raw === null ? fallback : JSON.parse(raw), fallback);
    } catch {
      result[key] = fallback;
    }
  }
  return result;
}
export function applyPreset(toolId: string, values: Record<string, unknown>, storage: Storage) {
  if (!Object.hasOwn(presetDefaults, toolId)) throw Error("Unsupported tool");
  for (const [key, fallback] of Object.entries(presetDefaults[toolId]))
    if (Object.hasOwn(values, key)) {
      storage.setItem(`omnikit.tool.${toolId}.${key}`, JSON.stringify(clean(key, values[key], fallback)));
    }
}
