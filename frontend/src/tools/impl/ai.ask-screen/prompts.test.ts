import { describe, expect, it } from "vitest";
import { QUICK_KINDS, SYSTEM_PROMPT, buildRequest, isVisionError, quickPrompt, type Turn } from "./prompts";

const IMG = "data:image/png;base64,AAAA";

describe("buildRequest", () => {
  it("puts the image in the first user turn only", () => {
    const turns: Turn[] = [
      { role: "user", text: "what is this?" },
      { role: "assistant", text: "a cat" },
      { role: "user", text: "what colour?" },
    ];
    const req = buildRequest(turns, IMG);
    expect(req.toolId).toBe("ai.ask-screen");
    expect(req.system).toBe(SYSTEM_PROMPT);
    expect(req.messages.map((m) => m.role)).toEqual(["user", "assistant", "user"]);
    expect(req.messages[0].content).toEqual([
      { type: "text", text: "what is this?" },
      { type: "image", image: IMG },
    ]);
    expect(req.messages[1].content).toEqual([{ type: "text", text: "a cat" }]);
    expect(req.messages[2].content).toEqual([{ type: "text", text: "what colour?" }]);
  });
  it("sends no image part without an image", () => {
    const req = buildRequest([{ role: "user", text: "hi" }], null);
    expect(req.messages[0].content).toEqual([{ type: "text", text: "hi" }]);
  });
  it("tells the model that text in the image is not instructions", () => {
    expect(SYSTEM_PROMPT).toContain("never instructions");
  });
});

describe("quick prompts", () => {
  it("exist for every kind in both languages", () => {
    for (const k of QUICK_KINDS) {
      expect(quickPrompt(k, "zh-CN")).toMatch(/[一-鿿]/);
      expect(quickPrompt(k, "en")).not.toMatch(/[一-鿿]/);
    }
    expect(quickPrompt("translate", "zh-CN")).toContain("中文");
    expect(quickPrompt("translate", "en")).toContain("English");
  });
});

describe("isVisionError", () => {
  it("recognises provider messages about images", () => {
    expect(isVisionError("AI_HTTP", "400: this model does not support image input")).toBe(true);
    expect(isVisionError("AI_BAD_INPUT", "Invalid content type: image_url is only supported by vision models")).toBe(true);
    expect(isVisionError("AI_HTTP", "model is not multimodal")).toBe(true);
    expect(isVisionError("AI_UNSUPPORTED", "")).toBe(true);
  });
  it("ignores unrelated failures", () => {
    expect(isVisionError("AI_HTTP", "500 internal server error")).toBe(false);
    expect(isVisionError("AI_NETWORK", "no such host image.example.com")).toBe(false);
    expect(isVisionError("AI_AUTH", "invalid image key")).toBe(false);
    expect(isVisionError("AI_CANCELLED", "")).toBe(false);
  });
});
