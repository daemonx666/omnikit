// AI gateway helpers for AI tools. The Go side (internal/ai) holds the API keys
// and talks to the providers; pages stream answers with streamAI / useAiRun.
import { computed, onUnmounted, ref, shallowRef } from "vue";
import { Events } from "@wailsio/runtime";
import { isInApp, settings } from "../../stores/settings";
import { locale } from "../../i18n/i18n";
import * as AIService from "../../../bindings/github.com/daemonx666/omnikit/internal/ai/service";
import type { Message, Part, ProviderStatus, Request, Result, TestResult, Usage } from "../../../bindings/github.com/daemonx666/omnikit/internal/ai/models";
import type { AIProvider, ModelRef } from "../../../bindings/github.com/daemonx666/omnikit/internal/settings/models";

export type { Message, Part, ProviderStatus, Request, Result, TestResult, Usage, AIProvider, ModelRef };

/** A request as tools build it: `toolId` picks the tool's model; everything else optional. */
export type AiRequest = Partial<Omit<Request, "messages" | "model">> & { messages: Message[]; model?: ModelRef };

/** Shorthand for a user message with text and optional images (data: URLs). */
export function userMessage(text: string, images: string[] = []): Message {
  const content: Part[] = [{ type: "text", text }];
  for (const image of images) content.push({ type: "image", image });
  return { role: "user", content };
}

/** True when at least one enabled provider has a model (keys are checked when sending). */
export const aiConfigured = computed(() => (settings.aiProviders ?? []).some((p) => p.enabled && (p.models?.length ?? 0) > 0));

export interface ModelChoice {
  ref: ModelRef;
  provider: string; // provider display name
  label: string; // "Provider · model"
}

/** Every model of every enabled provider. */
export const modelChoices = computed<ModelChoice[]>(() =>
  (settings.aiProviders ?? [])
    .filter((p) => p.enabled)
    .flatMap((p) => (p.models ?? []).map((m) => ({ ref: { provider: p.id, model: m }, provider: p.name, label: `${p.name} · ${m}` }))),
);

/** The model a tool will use: its override, else the default, else the first available. */
export function effectiveModel(toolId: string): ModelChoice | null {
  const choices = modelChoices.value;
  const find = (r?: ModelRef | null) => (r?.model ? choices.find((c) => c.ref.provider === r.provider && c.ref.model === r.model) : undefined);
  return find(settings.aiToolModels?.[toolId]) ?? find(settings.aiDefault) ?? choices[0] ?? null;
}

/** Set (or with null, clear) a tool's model override. Main window only. */
export function setToolModel(toolId: string, ref: ModelRef | null) {
  const next = { ...(settings.aiToolModels ?? {}) };
  if (ref) next[toolId] = ref;
  else delete next[toolId];
  settings.aiToolModels = next;
}

interface StreamEvent {
  id: string;
  delta?: string;
  done?: boolean;
  result?: Result;
  error?: string;
}

/** Error thrown by streamAI / completeAI; `code` is e.g. "AI_AUTH" (see aiErrorText). */
export class AiError extends Error {
  constructor(
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

function toAiError(e: unknown): AiError {
  if (e instanceof AiError) return e;
  const msg = String((e as Error)?.message ?? e);
  const m = /^(AI_[A-Z_]+)(?::\s*([\s\S]*))?$/.exec(msg.trim());
  return m ? new AiError(m[1], m[2] ?? "") : new AiError("AI_ERROR", msg);
}

/**
 * Send a request and stream the answer. `onDelta` gets each new piece of text.
 * Abort with `signal`. Resolves with the full result; rejects with AiError.
 */
export async function streamAI(req: AiRequest, opts: { onDelta?: (d: string) => void; signal?: AbortSignal } = {}): Promise<Result> {
  if (!isInApp()) throw new AiError("AI_NOT_IN_APP", "");
  if (opts.signal?.aborted) throw new AiError("AI_CANCELLED", "");
  const full: Request = {
    toolId: req.toolId ?? "",
    model: req.model ?? { provider: "", model: "" },
    system: req.system ?? "",
    messages: req.messages,
    temperature: req.temperature,
    maxTokens: req.maxTokens,
    json: req.json,
  };
  // Subscribe before starting so no event is missed; buffer until we know our id.
  let id = "";
  const early: StreamEvent[] = [];
  let settle: ((ev: StreamEvent) => void) | null = null;
  const handle = (ev: StreamEvent) => {
    if (ev.delta) opts.onDelta?.(ev.delta);
    if (ev.done) settle?.(ev);
  };
  const off = Events.On("ai:stream", (e: { data: StreamEvent }) => {
    const ev = e.data;
    if (!id) early.push(ev);
    else if (ev.id === id) handle(ev);
  });
  try {
    const finished = new Promise<StreamEvent>((resolve) => (settle = resolve));
    try {
      id = await AIService.AIStart(full);
    } catch (e) {
      throw toAiError(e);
    }
    early.filter((ev) => ev.id === id).forEach(handle);
    const onAbort = () => void AIService.AICancel(id);
    opts.signal?.addEventListener("abort", onAbort, { once: true });
    const ev = await finished;
    opts.signal?.removeEventListener("abort", onAbort);
    if (ev.error) throw toAiError(ev.error);
    return ev.result!;
  } finally {
    off();
  }
}

/** streamAI without deltas. */
export const completeAI = (req: AiRequest, signal?: AbortSignal) => streamAI(req, { signal });

const ERRORS: Record<"zh-CN" | "en", Record<string, string>> = {
  "zh-CN": {
    AI_NO_PROVIDER: "还没有设置 AI 服务商或模型。请到 设置 → AI 添加。",
    AI_NO_KEY: "这个服务商还没有填写 API Key。请到 设置 → AI 填写。",
    AI_AUTH: "API Key 无效或没有权限。",
    AI_RATE_LIMIT: "请求太频繁或额度用完了，请稍后再试。",
    AI_NETWORK: "连不上 AI 服务。请检查网络、Base URL 或代理设置。",
    AI_HTTP: "AI 服务返回了错误。",
    AI_BAD_INPUT: "请求内容无效。",
    AI_CANCELLED: "已停止。",
    AI_UNSUPPORTED: "这个服务商不支持该功能。",
    AI_NOT_IN_APP: "AI 工具需要在 OmniKit 桌面应用中使用。",
    AI_ERROR: "出错了。",
  },
  en: {
    AI_NO_PROVIDER: "No AI provider or model is set up yet. Add one in Settings → AI.",
    AI_NO_KEY: "This provider has no API key yet. Add it in Settings → AI.",
    AI_AUTH: "The API key is invalid or lacks permission.",
    AI_RATE_LIMIT: "Too many requests or out of quota. Try again later.",
    AI_NETWORK: "Could not reach the AI service. Check your network, the base URL or the proxy.",
    AI_HTTP: "The AI service returned an error.",
    AI_BAD_INPUT: "The request is invalid.",
    AI_CANCELLED: "Stopped.",
    AI_UNSUPPORTED: "This provider does not support that.",
    AI_NOT_IN_APP: "AI tools run in the OmniKit desktop app.",
    AI_ERROR: "Something went wrong.",
  },
};

/** A readable, translated message for an AI error (with the provider's details appended). */
export function aiErrorText(e: unknown): string {
  const err = toAiError(e);
  const dict = ERRORS[locale.value] ?? ERRORS.en;
  const base = dict[err.code] ?? dict.AI_ERROR;
  return err.message && err.code !== "AI_CANCELLED" ? `${base} (${err.message})` : base;
}

/** Whether an error means the user should go to Settings → AI. */
export const needsSetup = (e: unknown) => ["AI_NO_PROVIDER", "AI_NO_KEY", "AI_AUTH"].includes(toAiError(e).code);

/**
 * State for one streamed answer: run(req) streams into `text`, stop() aborts,
 * regenerate() repeats the last request. Stops automatically when the page unmounts.
 */
export function useAiRun() {
  const text = ref("");
  const running = ref(false);
  const error = shallowRef<AiError | null>(null);
  const usage = ref<Usage | null>(null);
  const result = shallowRef<Result | null>(null);
  let ctrl: AbortController | null = null;
  let last: AiRequest | null = null;

  async function run(req: AiRequest, onDelta?: (d: string) => void): Promise<Result | null> {
    stop();
    last = req;
    const mine = new AbortController();
    ctrl = mine;
    text.value = "";
    error.value = null;
    usage.value = null;
    result.value = null;
    running.value = true;
    try {
      const r = await streamAI(req, {
        signal: mine.signal,
        onDelta: (d) => {
          if (ctrl !== mine) return;
          text.value += d;
          onDelta?.(d);
        },
      });
      if (ctrl === mine) {
        usage.value = r.usage;
        result.value = r;
      }
      return r;
    } catch (e) {
      if (ctrl === mine) error.value = toAiError(e);
      return null;
    } finally {
      if (ctrl === mine) {
        running.value = false;
        ctrl = null;
      }
    }
  }
  function stop() {
    ctrl?.abort();
  }
  const regenerate = () => (last ? run(last) : Promise.resolve(null));
  onUnmounted(stop);
  return { text, running, error, usage, result, run, stop, regenerate };
}

// --- Settings → AI helpers ---

export const providerStatus = async (): Promise<ProviderStatus[]> => (isInApp() ? ((await AIService.AIStatus()) ?? []) : []);
export const setProviderKey = (id: string, key: string) => AIService.AISetKey(id, key);
export const fetchProviderModels = async (id: string): Promise<string[]> => (await AIService.AIListModels(id)) ?? [];
export const testProvider = (id: string, model: string): Promise<TestResult> => AIService.AITest(id, model);

/** Read a File as a data: URL (for image parts). */
export function fileToDataUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(file);
  });
}
