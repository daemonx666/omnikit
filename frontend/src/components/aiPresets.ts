// Provider presets for Settings → AI. Base URLs are the providers' documented
// API roots; model lists are suggestions the user can change or refetch.
export interface Preset {
  id: string;
  name: string;
  protocol: "openai" | "anthropic" | "gemini";
  baseUrl: string;
  models: string[];
  /** Runs on this computer; no API key needed. */
  local?: boolean;
}

export const PRESETS: Preset[] = [
  { id: "openai", name: "OpenAI", protocol: "openai", baseUrl: "https://api.openai.com/v1", models: [] },
  { id: "anthropic", name: "Anthropic (Claude)", protocol: "anthropic", baseUrl: "https://api.anthropic.com", models: [] },
  { id: "gemini", name: "Google Gemini", protocol: "gemini", baseUrl: "https://generativelanguage.googleapis.com", models: [] },
  { id: "deepseek", name: "DeepSeek", protocol: "openai", baseUrl: "https://api.deepseek.com/v1", models: ["deepseek-chat", "deepseek-reasoner"] },
  { id: "openrouter", name: "OpenRouter", protocol: "openai", baseUrl: "https://openrouter.ai/api/v1", models: [] },
  { id: "qwen", name: "通义千问 Qwen", protocol: "openai", baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1", models: [] },
  { id: "kimi", name: "Kimi (Moonshot)", protocol: "openai", baseUrl: "https://api.moonshot.cn/v1", models: [] },
  { id: "zhipu", name: "智谱 GLM", protocol: "openai", baseUrl: "https://open.bigmodel.cn/api/paas/v4", models: [] },
  { id: "ollama", name: "Ollama", protocol: "openai", baseUrl: "http://localhost:11434/v1", models: [], local: true },
  { id: "lmstudio", name: "LM Studio", protocol: "openai", baseUrl: "http://localhost:1234/v1", models: [], local: true },
  { id: "custom", name: "Custom", protocol: "openai", baseUrl: "", models: [] },
];

/** A provider id based on `base` that is not in `taken` ("openai", "openai-2", …). */
export function newProviderId(base: string, taken: string[]): string {
  const clean = base.toLowerCase().replace(/[^a-z0-9-]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 32) || "provider";
  if (!taken.includes(clean)) return clean;
  for (let i = 2; ; i++) {
    const id = `${clean}-${i}`;
    if (!taken.includes(id)) return id;
  }
}
