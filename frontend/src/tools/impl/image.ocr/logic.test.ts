import { describe, expect, it } from "vitest";
import { avgConfidence, blobToBase64, chosenLanguages, combineTexts, languageLabel, sortLanguages, textOf } from "./logic";

const res = { lines: [{ text: "a", confidence: 0.9 }, { text: "b", confidence: 0.7 }], text: "a\nb", paragraphs: "a b" };

describe("ocr logic", () => {
  it("picks text by join mode and tolerates null", () => {
    expect(textOf(res, "lines")).toBe("a\nb");
    expect(textOf(res, "paragraphs")).toBe("a b");
    expect(textOf(null, "lines")).toBe("");
  });
  it("averages confidence, ignoring engines that give none", () => {
    expect(avgConfidence(res)).toBe(80);
    expect(avgConfidence({ ...res, lines: [{ text: "x", confidence: 0 }] })).toBeNull();
    expect(avgConfidence({ ...res, lines: null })).toBeNull();
  });
  it("combines texts with headings only for several files", () => {
    expect(combineTexts([{ name: "a.png", text: "hi" }])).toBe("hi");
    expect(combineTexts([{ name: "a.png", text: "hi" }, { name: "b.png", text: "  " }])).toBe("hi");
    expect(combineTexts([{ name: "a.png", text: "你好" }, { name: "b.png", text: "yo" }])).toBe("# a.png\n你好\n\n# b.png\nyo");
    expect(combineTexts([])).toBe("");
  });
  it("sorts common languages first", () => {
    expect(sortLanguages(["fr-FR", "en-US", "de-DE", "zh-Hans"])).toEqual(["zh-Hans", "en-US", "de-DE", "fr-FR"]);
  });
  it("labels languages and falls back to the tag", () => {
    expect(languageLabel("en-US", "en")).toContain("en-US");
    expect(languageLabel("not a tag!!", "en")).toBe("not a tag!!");
  });
  it("only sends supported explicit languages", () => {
    expect(chosenLanguages("auto", ["en-US"], ["en-US"])).toEqual([]);
    expect(chosenLanguages("custom", ["en-US", "xx"], ["en-US", "zh-Hans"])).toEqual(["en-US"]);
  });
  it("encodes blobs", async () => {
    expect(await blobToBase64(new Blob(["hi"]))).toBe("aGk=");
  });
});
