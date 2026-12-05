import type { Category } from "./types";

/** Sidebar order. Names live in the locale files under `category.<id>`. */
export const CATEGORIES: Category[] = [
  { id: "image", icon: "🖼️" },
  { id: "pdf", icon: "📄" },
  { id: "file", icon: "📁" },
  { id: "audio", icon: "🎵" },
  { id: "video", icon: "🎬" },
  { id: "text", icon: "📝" },
  { id: "dev", icon: "💻" },
  { id: "office", icon: "💼" },
  { id: "converters", icon: "🔢" },
  { id: "design", icon: "🎨" },
  { id: "data", icon: "📊" },
  { id: "utilities", icon: "🧰" },
  { id: "security", icon: "🔐" },
  { id: "ai", icon: "🤖" },
];
