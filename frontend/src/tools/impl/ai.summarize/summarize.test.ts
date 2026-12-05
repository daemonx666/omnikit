import { describe, expect, it, vi } from "vitest";

vi.mock("../../toolkit/ai", () => ({
  userMessage: (text: string) => ({ role: "user", content: [{ type: "text", text }] }),
}));

import type { AiRequest } from "../../toolkit/ai";
import { CHUNK_SIZE, SINGLE_LIMIT } from "./prompts";
import { summarizeUnits } from "./summarize";
import type { TaskHelpers } from "./task";

const o = { length: "medium", format: "bullets", lang: "auto" } as const;

function fake() {
  const reqs: { system: string; text: string; stream: boolean }[] = [];
  const out: string[] = [];
  const progress: [number, number, string][] = [];
  const h: TaskHelpers = {
    signal: new AbortController().signal,
    async ask(req: AiRequest, opts) {
      const text = req.messages[0].content?.[0].text ?? "";
      reqs.push({ system: req.system ?? "", text, stream: !!opts?.stream });
      const answer = `answer${reqs.length}`;
      if (opts?.stream) out.push(answer);
      return answer;
    },
    setText: () => {},
    append: (s) => out.push(s),
    progress: (d, t, l = "") => progress.push([d, t, l]),
  };
  return { h, reqs, out, progress };
}

describe("summarizeUnits", () => {
  it("uses one streamed request for short text", async () => {
    const f = fake();
    await summarizeUnits(f.h, [{ name: "a", text: "short text" }], o);
    expect(f.reqs).toHaveLength(1);
    expect(f.reqs[0].stream).toBe(true);
    expect(f.reqs[0].text).toBe("<text>\nshort text\n</text>");
    expect(f.out).toEqual(["answer1"]);
    expect(f.progress[0]).toEqual([0, 1, ""]);
  });

  it("maps chunks then reduces for long text", async () => {
    const f = fake();
    const text = Array.from({ length: 5 }, (_, i) => `${i}`.repeat(CHUNK_SIZE - 10)).join("\n\n");
    expect(text.length).toBeGreaterThan(SINGLE_LIMIT);
    await summarizeUnits(f.h, [{ name: "a", text }], o);
    const maps = f.reqs.filter((r) => r.system.includes("part "));
    expect(maps.length).toBe(5);
    expect(maps.every((r) => !r.stream)).toBe(true);
    const last = f.reqs[f.reqs.length - 1];
    expect(last.stream).toBe(true);
    expect(last.system).toMatch(/Merge them into one coherent summary/);
    expect(last.text).toContain("--- Part 1 ---\nanswer1");
    expect(last.text).toContain("--- Part 5 ---\nanswer5");
    expect(f.reqs).toHaveLength(6);
    // progress never exceeds the total
    for (const [d, t] of f.progress) expect(d).toBeLessThan(t);
  });

  it("merges notes in groups when they are still too long", async () => {
    const f = fake();
    const long = "n".repeat(12000);
    const h: TaskHelpers = {
      ...f.h,
      async ask(req, opts) {
        const r = await f.h.ask(req, opts);
        return opts?.stream ? r : /part \d+ of/.test(req.system ?? "") ? long : "short merged";
      },
    };
    const text = Array.from({ length: 6 }, (_, i) => `${i}`.repeat(CHUNK_SIZE - 10)).join("\n\n");
    await summarizeUnits(h, [{ name: "a", text }], o);
    expect(f.reqs.some((r) => r.system.includes("shorter combined notes"))).toBe(true);
    expect(f.reqs[f.reqs.length - 1].stream).toBe(true);
  });

  it("adds headings for several units", async () => {
    const f = fake();
    await summarizeUnits(
      f.h,
      [
        { name: "a.txt", text: "one" },
        { name: "b.txt", text: "two" },
      ],
      o,
    );
    expect(f.out).toEqual(["## a.txt\n\n", "answer1", "\n\n## b.txt\n\n", "answer2"]);
    expect(f.progress.map((p) => p[2])).toEqual(["a.txt", "b.txt"]);
  });
});
