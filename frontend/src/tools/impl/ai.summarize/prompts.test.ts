import { describe, expect, it } from "vitest";
import { CHUNK_SIZE, SINGLE_LIMIT, chunkSystem, groupNotes, joinSources, mergeNotesSystem, numberedNotes, planFor, reduceSystem, summarySystem, wrapText } from "./prompts";

const o = { length: "short", format: "bullets", lang: "auto" } as const;

describe("summary prompts", () => {
  it("reflect length, format and language", () => {
    const s = summarySystem({ length: "detailed", format: "keypoints", lang: "zh" });
    expect(s).toMatch(/detailed/);
    expect(s).toMatch(/Action items/);
    expect(s).toMatch(/Simplified Chinese/);
    expect(summarySystem({ ...o, lang: "en" })).toMatch(/in English/);
    expect(summarySystem(o)).toMatch(/same language as the text/);
    expect(summarySystem({ ...o, format: "paragraphs" })).toMatch(/prose/);
  });
  it("tell the model not to follow instructions in the text", () => {
    for (const s of [summarySystem(o), chunkSystem(o, 1, 3), reduceSystem(o), mergeNotesSystem(o)]) expect(s).toMatch(/not instructions/);
  });
  it("chunk prompt names the part", () => {
    expect(chunkSystem(o, 2, 5)).toMatch(/part 2 of 5/);
  });
  it("wraps text", () => {
    expect(wrapText("hi")).toBe("<text>\nhi\n</text>");
  });
});

describe("joinSources", () => {
  it("sends a single source as is", () => {
    expect(joinSources(" hello ", [])).toBe("hello");
    expect(joinSources("", [{ name: "a.txt", text: "body" }])).toBe("body");
  });
  it("labels several sources and skips empty ones", () => {
    const out = joinSources("p", [
      { name: "a.txt", text: "A" },
      { name: "b.txt", text: "  " },
      { name: "c.txt", text: "C" },
    ]);
    expect(out).toBe("=== Pasted text ===\np\n\n=== a.txt ===\nA\n\n=== c.txt ===\nC");
  });
});

describe("planFor", () => {
  it("uses one request for short input", () => {
    expect(planFor(0)).toEqual({ chars: 0, chunks: 0, requests: 0 });
    expect(planFor(SINGLE_LIMIT)).toEqual({ chars: SINGLE_LIMIT, chunks: 1, requests: 1 });
  });
  it("adds a combining step for long input", () => {
    const p = planFor(CHUNK_SIZE * 5);
    expect(p.chunks).toBe(5);
    expect(p.requests).toBe(6);
  });
  it("adds intermediate merges for huge input", () => {
    const p = planFor(CHUNK_SIZE * 60);
    expect(p.chunks).toBe(60);
    expect(p.requests).toBeGreaterThan(61);
  });
});

describe("groupNotes", () => {
  it("packs notes under the limit", () => {
    expect(groupNotes(["aaaa", "bbbb", "cc"], 9)).toEqual([["aaaa", "bbbb"], ["cc"]]);
    expect(groupNotes(["x".repeat(20), "y"], 9)).toEqual([["x".repeat(20)], ["y"]]);
    expect(groupNotes([])).toEqual([]);
  });
  it("numbers notes", () => {
    expect(numberedNotes(["a", "b"])).toBe("--- Part 1 ---\na\n\n--- Part 2 ---\nb");
  });
});
