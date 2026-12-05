export type Locale = "zh-CN" | "en";
export type LocalizedText = Record<Locale, string>;

export type CategoryId =
  | "image" | "pdf" | "file" | "audio" | "video" | "text" | "dev" | "office"
  | "converters" | "design" | "data" | "utilities" | "security" | "ai";

/** Page layout family, see docs/specs/mvp.md section 3. */
export type Archetype =
  | "text-transform" | "file-batch" | "generator" | "calculator" | "editor" | "system" | "ai";

/** Where the tool's work runs. */
export type Runtime = "web" | "go" | "ffmpeg" | "model" | "system" | "ai";

export interface ToolManifest {
  id: string;
  category: CategoryId;
  name: LocalizedText;
  description?: LocalizedText;
  /** Extra search words in any language. Names and pinyin are indexed automatically. */
  keywords?: string[];
  /** An emoji shown before the name (custom AI tools). */
  icon?: string;
  archetype: Archetype;
  runtime: Runtime;
  /** Needs public data from the internet (user can disable). */
  network?: boolean;
}

export interface Category {
  id: CategoryId;
  icon: string;
}
