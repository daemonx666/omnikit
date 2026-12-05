import { describe, expect, it } from "vitest";
import { formatXml, validate } from "./xml";

const fmt = async (s: string, i: 2 | 4 | "tab" | 0 = 2) => {
  const r = await formatXml(s, i);
  if (!r.ok) throw new Error(r.error.message);
  return r.output;
};

describe("XML formatter", () => {
  it("indents nested elements and keeps leaf text inline", async () => {
    expect(await fmt("<a><b>1</b><c><d/></c></a>")).toBe("<a>\n  <b>1</b>\n  <c>\n    <d/>\n  </c>\n</a>");
    expect(await fmt("<a><b>1</b></a>", 4)).toBe("<a>\n    <b>1</b>\n</a>");
    expect(await fmt("<a><b>1</b></a>", "tab")).toBe("<a>\n\t<b>1</b>\n</a>");
  });
  it("keeps declaration, comments, CDATA, PIs, DOCTYPE and attribute order", async () => {
    const src =
      '<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE a [<!ENTITY x "y">]><?pi data?><a z="1" b=\'2\' a="3"><!-- note --><![CDATA[<raw> & stuff]]><b>x &amp; y</b></a>';
    const out = await fmt(src);
    expect(out).toBe(
      [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<!DOCTYPE a [<!ENTITY x "y">]>',
        "<?pi data?>",
        "<a z=\"1\" b='2' a=\"3\">",
        "  <!-- note -->",
        "  <![CDATA[<raw> & stuff]]>",
        "  <b>x &amp; y</b>",
        "</a>",
      ].join("\n"),
    );
  });
  it("keeps text exactly, including inner spaces and Unicode", async () => {
    expect(await fmt("<a><b>  中文 😀  \t x </b></a>")).toBe("<a>\n  <b>  中文 😀  \t x </b>\n</a>");
  });
  it("handles '>' inside attribute values", async () => {
    expect(await fmt('<a t="1>2"><b/></a>')).toBe('<a t="1>2">\n  <b/>\n</a>');
  });
  it("is idempotent", async () => {
    const once = await fmt("<a><b>1</b><c><!--x--><d>t</d></c></a>");
    expect(await fmt(once)).toBe(once);
  });
  it("puts mixed content text on its own line without altering it", async () => {
    expect(await fmt("<p>Hello <b>big</b> world</p>")).toBe("<p>\n  Hello\n  <b>big</b>\n  world\n</p>");
  });
  it("minifies by removing only whitespace between nodes", async () => {
    expect(await fmt("<?xml version=\"1.0\"?>\n<a>\n  <!-- c -->\n  <b> x  y </b>\n  <c/>\n</a>\n", 0)).toBe(
      '<?xml version="1.0"?><a><!-- c --><b> x  y </b><c/></a>',
    );
    expect(await fmt("<p>a <b>b</b> c</p>", 0)).toBe("<p>a <b>b</b> c</p>");
  });
});

describe("XML validation", () => {
  it("reports line and column", async () => {
    const r = await formatXml("<a>\n  <b>\n</a>", 2);
    expect(r.ok).toBe(false);
    if (!r.ok) {
      expect(r.error.line).toBe(3);
      expect(r.error.column).toBeGreaterThan(0);
    }
  });
  it("rejects garbage and accepts a BOM", async () => {
    expect((await validate("not xml")) === true).toBe(false);
    expect((await validate("﻿<a/>")) === true).toBe(true);
    expect((await validate("<a b=1/>")) === true).toBe(false);
  });
});
