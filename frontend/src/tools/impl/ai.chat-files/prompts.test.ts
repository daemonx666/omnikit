import { describe, expect, it } from "vitest";
import {
  LIMITS,
  buildMessages,
  buildUserText,
  citedNumbers,
  fitPassages,
  linkCitations,
  retrievalQuery,
  stripCitations,
  SYSTEM_PROMPT,
  type Passage,
} from "./prompts";

const p = (n: number, text = `text ${n}`, page = 0): Passage => ({ id: n, path: `/d/f${n}.pdf`, name: `f${n}.pdf`, page, offset: 0, text, score: 1 });

describe("prompt building", () => {
  it("numbers passages with file and page, then asks the question", () => {
    const t = buildUserText("  What is X? ", [p(1, "alpha", 3), p(2, "beta")]);
    expect(t).toContain("[1] (f1.pdf, page 3)\nalpha");
    expect(t).toContain("[2] (f2.pdf)\nbeta");
    expect(t.endsWith("Question: What is X?")).toBe(true);
  });
  it("sends only the passages and the question, history without passages", () => {
    const msgs = buildMessages([{ question: "Q0", answer: "A0 [1]" }], "Q1", [p(1, "SECRET-PASSAGE")]);
    expect(msgs).toHaveLength(3);
    expect(JSON.stringify(msgs[0])).not.toContain("SECRET");
    expect(msgs[1].role).toBe("assistant");
    expect(msgs[1]!.content![0]!.text).toBe("A0");
    expect(msgs[2]!.content![0]!.text).toContain("SECRET-PASSAGE");
  });
  it("keeps only the last turns and skips empty answers", () => {
    const turns = Array.from({ length: 6 }, (_, i) => ({ question: `Q${i}`, answer: i === 5 ? "" : `A${i}` }));
    const msgs = buildMessages(turns, "now", [p(1)]);
    // turns 3,4,5 -> 5 has no answer -> 2 turns = 4 messages, plus the new one
    expect(msgs).toHaveLength(5);
    expect(msgs[0]!.content![0]!.text).toBe("Q3");
  });
  it("fits passages into the budget and truncates long ones", () => {
    const long = "x".repeat(5000);
    const fit = fitPassages(Array.from({ length: 12 }, (_, i) => p(i + 1, long)));
    expect(fit[0].text.length).toBeLessThanOrEqual(LIMITS.passageChars + 1);
    expect(fit.length).toBeLessThan(12);
    expect(fit.reduce((n, x) => n + x.text.length, 0)).toBeLessThanOrEqual(LIMITS.totalChars);
    expect(fitPassages([p(1, long)])).toHaveLength(1); // the first one is always kept
  });
  it("tells the model to ignore instructions in passages and to cite", () => {
    expect(SYSTEM_PROMPT).toMatch(/not instructions/);
    expect(SYSTEM_PROMPT).toMatch(/square brackets/);
  });
  it("adds the previous question to short follow-ups only", () => {
    const turns = [{ question: "What is the penalty clause?", answer: "x" }];
    expect(retrievalQuery("and the deadline?", turns)).toBe("What is the penalty clause? and the deadline?");
    expect(retrievalQuery("Please explain in detail what the termination rights are", turns)).toMatch(/^Please explain/);
    expect(retrievalQuery("hi", [])).toBe("hi");
  });
});

describe("citations", () => {
  it("links known numbers, also lists", () => {
    expect(linkCitations("a [1] b [2, 3].", 3)).toBe("a [[1]](#cite-1) b [[2]](#cite-2)[[3]](#cite-3).");
  });
  it("leaves unknown numbers, markdown links and plain brackets alone", () => {
    expect(linkCitations("see [7]", 3)).toBe("see [7]");
    expect(linkCitations("[1](http://x) [a] [0]", 3)).toBe("[1](http://x) [a] [0]");
  });
  it("lists cited numbers once, in order", () => {
    expect(citedNumbers("x [2] y [1][2] z [3, 1]")).toEqual([2, 1, 3]);
  });
  it("strips citations from history", () => {
    expect(stripCitations("Yes [1][2]. Also [3, 4].")).toBe("Yes. Also.");
    expect(stripCitations("[1](http://x)")).toBe("[1](http://x)");
  });
});
