import { describe, expect, it, vi } from "vitest";

vi.mock("../../toolkit/ai", () => ({
  userMessage: (text: string) => ({ role: "user", content: [{ type: "text", text }] }),
}));

import type { AiRequest } from "../../toolkit/ai";
import type { TaskHelpers } from "../ai.summarize/task";
import { extractAll, extractOne, resultCsv, resultJson, type Row } from "./run";
import { fieldsToSchema } from "./schema";

const schema = fieldsToSchema([{ name: "name", type: "string", description: "", required: true }]);

function fake(replies: string[]) {
  const reqs: AiRequest[] = [];
  const log: string[] = [];
  let n = 0;
  const h: TaskHelpers = {
    signal: new AbortController().signal,
    async ask(req) {
      reqs.push(req);
      return replies[n++] ?? "";
    },
    setText: (s) => log.push(`set:${s}`),
    append: () => {},
    progress: (d, t, l = "") => log.push(`p:${d}/${t}:${l}`),
  };
  return { h, reqs, log };
}

describe("extractOne", () => {
  it("returns a valid first reply without retrying", async () => {
    const f = fake(['{"name":"Ann"}']);
    const r = await extractOne(f.h, { name: "a", text: "Ann here" }, schema, { stream: false });
    expect(r).toMatchObject({ value: { name: "Ann" }, errors: [], retried: false });
    expect(f.reqs).toHaveLength(1);
    expect(f.reqs[0].json).toBe(true);
    expect(f.reqs[0].toolId).toBe("ai.extract-json");
  });

  it("retries once with the error message", async () => {
    const f = fake(["{}", '{"name":"Bob"}']);
    const r = await extractOne(f.h, { name: "a", text: "Bob" }, schema, { stream: true });
    expect(r).toMatchObject({ value: { name: "Bob" }, errors: [], retried: true });
    expect(f.reqs).toHaveLength(2);
    const msgs = f.reqs[1].messages;
    expect(msgs.map((m) => m.role)).toEqual(["user", "assistant", "user"]);
    expect(msgs[1].content?.[0].text).toBe("{}");
    expect(msgs[2].content?.[0].text).toContain("$.name: missing required field");
    expect(f.log).toContain("set:");
  });

  it("retries on invalid JSON and reports a second failure", async () => {
    const f = fake(["not json", "still not json"]);
    const r = await extractOne(f.h, { name: "a", text: "x" }, schema, { stream: false });
    expect(r.retried).toBe(true);
    expect(r.value).toBeUndefined();
    expect(r.errors[0]).toMatch(/^Invalid JSON/);
    expect(f.reqs).toHaveLength(2);
  });

  it("keeps the first parsed value when the retry is unparseable", async () => {
    const f = fake(["{}", "garbage"]);
    const r = await extractOne(f.h, { name: "a", text: "x" }, schema, { stream: false });
    expect(r.value).toEqual({});
    expect(r.errors).toEqual(["$.name: missing required field"]);
  });
});

describe("extractAll", () => {
  it("runs each unit and reports progress", async () => {
    const f = fake(['{"name":"A"}', '{"name":"B"}']);
    const rows: Row[] = [];
    await extractAll(
      f.h,
      [
        { name: "a.txt", text: "A" },
        { name: "b.txt", text: "B" },
      ],
      schema,
      (r) => rows.push(r),
    );
    expect(rows.map((r) => r.name)).toEqual(["a.txt", "b.txt"]);
    expect(f.log.filter((l) => l.startsWith("p:"))).toEqual(["p:0/2:a.txt", "p:1/2:b.txt"]);
  });
});

describe("result output", () => {
  const rows: Row[] = [
    { name: "a.txt", value: { name: "A", n: 1 }, errors: [], retried: false, raw: "" },
    { name: "b.txt", value: undefined, errors: ["x"], retried: true, raw: "bad" },
  ];
  it("writes JSON for one run and for a batch", () => {
    expect(resultJson([rows[0]], false, false)).toBe(JSON.stringify({ name: "A", n: 1 }, null, 2));
    expect(resultJson([rows[1]], false, false)).toBe("bad");
    expect(JSON.parse(resultJson(rows, true, true))).toEqual([{ _file: "a.txt", name: "A", n: 1 }, null]);
    expect(JSON.parse(resultJson(rows, true, false))).toEqual([{ name: "A", n: 1 }, null]);
  });
  it("writes CSV with the schema columns first", () => {
    expect(resultCsv(rows, schema, true)).toBe("file,name,n\r\na.txt,A,1\r\nb.txt,,\r\n");
    expect(resultCsv(rows, schema, false)).toBe("name,n\r\nA,1\r\n,\r\n");
  });
});
