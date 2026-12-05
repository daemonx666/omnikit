import { describe, expect, it } from "vitest";
import { ZH_PROMPT, asSttData, asSubData, canBurn, clock, errorCode, languageLabel, promptForLanguage } from "./speech";

describe("promptForLanguage", () => {
  it("fills the Chinese default only into an empty box", () => {
    expect(promptForLanguage("zh", "")).toBe(ZH_PROMPT);
    expect(promptForLanguage("zh", "  ")).toBe(ZH_PROMPT);
    expect(promptForLanguage("zh", "my terms")).toBe("my terms");
  });
  it("removes the untouched default when leaving Chinese", () => {
    expect(promptForLanguage("en", ZH_PROMPT)).toBe("");
    expect(promptForLanguage("auto", ZH_PROMPT + "!")).toBe(ZH_PROMPT + "!");
  });
});

describe("errorCode", () => {
  it("finds known codes inside messages", () => {
    expect(errorCode("WHISPER_NOT_FOUND")).toBe("WHISPER_NOT_FOUND");
    expect(errorCode("job failed: MODEL_NOT_INSTALLED")).toBe("MODEL_NOT_INSTALLED");
    expect(errorCode("whisper-cli failed: exit status 1")).toBeNull();
    expect(errorCode(undefined)).toBeNull();
  });
});

describe("clock", () => {
  it("formats milliseconds", () => {
    expect(clock(0)).toBe("00:00:00");
    expect(clock(3723456)).toBe("01:02:03");
    expect(clock(-5)).toBe("00:00:00");
  });
});

describe("job data", () => {
  it("narrows safely", () => {
    expect(asSttData(null)).toBeNull();
    expect(asSttData({ text: "hi", language: "en" })?.text).toBe("hi");
    expect(asSubData({ preview: [] })?.cues).toBe(0);
    expect(asSubData("x")).toBeNull();
  });
});

describe("canBurn", () => {
  it("needs the subtitles filter and an H.264 encoder", () => {
    expect(canBurn(["subtitles"], ["libx264"])).toBe(true);
    expect(canBurn(["subtitles"], ["aac"])).toBe(false);
    expect(canBurn(["crop"], ["libx264"])).toBe(false);
    expect(canBurn(null, null)).toBe(false);
  });
});

describe("languageLabel", () => {
  it("uses the auto label and localized names", () => {
    expect(languageLabel("auto", "en", "Auto")).toBe("Auto");
    expect(languageLabel("zh", "en", "Auto").length).toBeGreaterThan(1);
    expect(languageLabel("xx-invalid-code-", "en", "Auto")).toBeTruthy();
  });
});
