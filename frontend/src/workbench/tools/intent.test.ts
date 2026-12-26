import { describe, expect, it } from "vitest";
import { intentFor, pairedTool, maxPaste } from "./intent";
describe("local paste suggestions", () => {
  it.each([
    ['{"id":1234567890123456789}', "dev.json-format"],
    ["https://example.org/a?b=2", "dev.url"],
    ["172.17.2.0/23", "dev.cidr"],
    ["*/5 8-16 * * MON-FRI", "dev.cron"],
    ["0 3 * * *", "dev.cron"],
    ["ERROR worker closed\nINFO retry", "dev.log-viewer"],
    ["key,name,region\n1,api,eu", "data.clean"],
    ["same text in two fields", "text.diff"],
    ["select id from orders", "dev.sql-format"],
    ["<doc/>", "dev.xml-format"],
    ["x\ny\nz", "text.batch"],
    ["# Config\nPORT=80\nNODE_ENV=local", "dev.env"],
    ["export REGION=west", "dev.env"],
  ])("offers a matching tool for %s", (s, id) => {
    expect(intentFor(s).tools[0]).toBe(id);
  });
  it("recognizes complete pasted JSON above the passive clipboard limit", () => {
    const input = JSON.stringify({ payload: "x".repeat(300_000) });
    expect(intentFor(input)).toMatchObject({
      kind: "json",
      tools: ["dev.json-format", "data.json-query", "dev.json-convert", "text.diff"],
    });
    expect(intentFor('{"payload":"' + "x".repeat(300_000) + '" "broken":true}').kind).not.toBe("json");
    expect(intentFor(JSON.stringify({ payload: "x".repeat(maxPaste) })).kind).not.toBe("json");
    expect(intentFor(JSON.stringify({ payload: "界".repeat(Math.ceil(maxPaste / 3)) })).kind).not.toBe("json");
  });
  it("does not treat multiline notes or huge values as cron", () => {
    expect(intentFor("0 5 *\n* *").kind).not.toBe("cron");
    expect(intentFor("0" + " ".repeat(80000) + "1 2 3 4").kind).not.toBe("cron");
  });
  it("never routes pasted text to network or AI execution", () => {
    for (const input of ["q", "a\nb", "https://example.org", "{}", "1691234567"]) {
      expect(intentFor(input).tools.some((id) => id.startsWith("ai.") || id === "dev.http-client")).toBe(false);
    }
  });
});

it("routes pairs using both inputs without losing a sensitive or malformed side", () => {
  expect(pairedTool("key,name\n1,a", "key,name\n2,b")).toBe("data.table-diff");
  expect(pairedTool("PORT=80", "bad line")).toBe("dev.env");
  expect(pairedTool("plain", "APP=demo")).toBe("dev.env");
  expect(pairedTool("one\ntwo", "three\nfour")).toBe("text.diff");
  expect(pairedTool('{"tag":"v1"}', '{"tag":"v2"}')).toBe("text.diff");
});
