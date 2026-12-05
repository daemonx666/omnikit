import { describe, expect, it } from "vitest";
import type { Message } from "../../toolkit/ai";
import { autoTitle, buildRequestMessages, estimateTokens, extOf, fileBlock, isImageName, likelySupportsImages, messageText, messageTokens, sendable, type ChatMsg } from "./chatlogic";

const u = (text: string, extra: Partial<ChatMsg> = {}): ChatMsg => ({ id: text, role: "user", text, ...extra });
const a = (text: string, extra: Partial<ChatMsg> = {}): ChatMsg => ({ id: text, role: "assistant", text, ...extra });
const text = (m: Message) => m.content?.find((p) => p.type === "text")?.text;

describe("estimateTokens", () => {
  it("counts CJK per character and Latin per four", () => {
    expect(estimateTokens("")).toBe(0);
    expect(estimateTokens("你好世界")).toBe(4);
    expect(estimateTokens("abcdefgh")).toBe(2);
    expect(estimateTokens("你好abcd")).toBe(3);
  });
});

describe("messageText", () => {
  it("puts quoted files before the typed text", () => {
    const m = u("summarize", { files: [{ name: 'a"b.txt', chars: 3, text: "abc" }] });
    expect(messageText(m)).toBe(`${fileBlock('a"b.txt', "abc")}\n\nsummarize`);
    expect(fileBlock('a"b.txt', "x")).toBe(`<file name="a'b.txt">\nx\n</file>`);
  });
  it("handles a file-only message", () => {
    expect(messageText(u("", { files: [{ name: "a", chars: 1, text: "x" }] }))).toBe(fileBlock("a", "x"));
  });
  it("counts images in tokens", () => {
    expect(messageTokens(u("", { images: ["data:image/png;base64,AA"] }))).toBeGreaterThan(800);
  });
});

describe("sendable", () => {
  it("skips failed and empty assistant turns", () => {
    expect(sendable([u("1"), a("", {}), u("2"), a("partial", { error: "AI_NETWORK" }), a("stopped one", { error: "AI_CANCELLED" }), a("ok")]).map((m) => m.text)).toEqual(["1", "2", "stopped one", "ok"]);
  });
});

describe("buildRequestMessages", () => {
  it("keeps everything under budget", () => {
    const r = buildRequestMessages([u("hi"), a("hello"), u("bye")], 1000);
    expect(r.dropped).toBe(0);
    expect(r.messages.map((m) => m.role)).toEqual(["user", "assistant", "user"]);
    expect(r.oversize).toBe(false);
  });
  it("drops the oldest turns beyond the budget and starts on a user message", () => {
    const big = "x".repeat(400); // ~104 tokens each
    const msgs = [u(big), a(big), u(big), a(big), u("last")];
    const r = buildRequestMessages(msgs, 230);
    expect(r.dropped).toBe(2);
    expect(r.messages.map((m) => m.role)).toEqual(["user", "assistant", "user"]);
    // budget that cuts between a user and its answer removes the dangling assistant too
    const r2 = buildRequestMessages(msgs, 120);
    expect(r2.messages[0].role).toBe("user");
    expect(r2.dropped + r2.messages.length).toBe(5);
  });
  it("always keeps the newest message even when it alone is too big", () => {
    const r = buildRequestMessages([u("old"), a("answer"), u("y".repeat(4000))], 100);
    expect(r.messages).toHaveLength(1);
    expect(r.dropped).toBe(2);
    expect(r.oversize).toBe(true);
  });
  it("attaches images and file text to user messages", () => {
    const r = buildRequestMessages([u("look", { images: ["data:image/png;base64,AA"], files: [{ name: "n.txt", chars: 1, text: "T" }] })], 1000);
    expect(r.messages[0].content!.map((p) => p.type)).toEqual(["text", "image"]);
    expect(text(r.messages[0])).toContain('<file name="n.txt">');
  });
  it("handles an empty conversation", () => {
    expect(buildRequestMessages([], 100)).toEqual({ messages: [], dropped: 0, tokens: 0, oversize: false });
  });
});

describe("autoTitle", () => {
  it("uses the first non-empty line and shortens it", () => {
    expect(autoTitle("\n\n  Hello world \nsecond")).toBe("Hello world");
    expect(autoTitle("你".repeat(40))).toBe("你".repeat(28) + "…");
    expect(autoTitle("  ")).toBe("");
  });
});

describe("images", () => {
  it("recognizes likely vision models", () => {
    for (const m of ["gpt-4o-mini", "claude-sonnet-4-5", "gemini-2.0-flash", "qwen2.5-vl-72b", "llava:13b", "gpt-5"]) expect(likelySupportsImages(m), m).toBe(true);
    for (const m of ["deepseek-chat", "gpt-3.5-turbo", "qwen2.5:7b", "llama3.1"]) expect(likelySupportsImages(m), m).toBe(false);
  });
  it("detects image files", () => {
    expect(extOf("A.PNG")).toBe("png");
    expect(isImageName("x.JPG")).toBe(true);
    expect(isImageName("x.pdf")).toBe(false);
    expect(extOf("noext")).toBe("");
  });
});
