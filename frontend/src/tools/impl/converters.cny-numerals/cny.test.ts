import { describe, expect, it } from "vitest";
import { parseCnyUpper, toChineseLower, toCnyUpper } from "./cny";

const up = (x: string | number) => {
  const r = toCnyUpper(x);
  if (!r.ok) throw new Error(`fail ${x} ${r.error}`);
  return r.text;
};

describe("人民币大写", () => {
  it("handles zero and tiny amounts", () => {
    expect(up(0)).toBe("零元整");
    expect(up("0.00")).toBe("零元整");
    expect(up("0.05")).toBe("伍分");
    expect(up("0.5")).toBe("伍角");
    expect(up("0.55")).toBe("伍角伍分");
    expect(up("0.01")).toBe("壹分");
  });
  it("writes 壹拾 for a leading ten", () => {
    expect(up(10)).toBe("壹拾元整");
    expect(up("10.01")).toBe("壹拾元零壹分");
    expect(up(12)).toBe("壹拾贰元整");
    expect(up(110)).toBe("壹佰壹拾元整");
  });
  it("decides 整 only after 元", () => {
    expect(up("100.10")).toBe("壹佰元壹角");
    expect(up("100.00")).toBe("壹佰元整");
    expect(up("100.01")).toBe("壹佰元零壹分");
    expect(up("100.11")).toBe("壹佰元壹角壹分");
    expect(up("1.5")).toBe("壹元伍角");
  });
  it("places 零 correctly in the integer part", () => {
    expect(up(101)).toBe("壹佰零壹元整");
    expect(up(1001)).toBe("壹仟零壹元整");
    expect(up(1010)).toBe("壹仟零壹拾元整");
    expect(up(1100)).toBe("壹仟壹佰元整");
    expect(up(10001)).toBe("壹万零壹元整");
    expect(up(100000)).toBe("壹拾万元整");
    expect(up(100001)).toBe("壹拾万零壹元整");
    expect(up(101000)).toBe("壹拾万壹仟元整");
    expect(up(1000000)).toBe("壹佰万元整");
    expect(up("1,000,000")).toBe("壹佰万元整");
    expect(up(1000001)).toBe("壹佰万零壹元整");
    expect(up(10100000)).toBe("壹仟零壹拾万元整");
    expect(up(100000000)).toBe("壹亿元整");
    expect(up(100000001)).toBe("壹亿零壹元整");
    expect(up(100010000)).toBe("壹亿零壹万元整");
    expect(up(100100000)).toBe("壹亿零壹拾万元整");
    expect(up(110000000)).toBe("壹亿壹仟万元整");
    expect(up(101000000)).toBe("壹亿零壹佰万元整");
    expect(up(100001234)).toBe("壹亿零壹仟贰佰叁拾肆元整");
    expect(up(123456789)).toBe("壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖元整");
    expect(up(1234)).toBe("壹仟贰佰叁拾肆元整");
  });
  it("handles very large amounts", () => {
    expect(up("1000000000000")).toBe("壹万亿元整");
    expect(up("100000000000000")).toBe("壹佰万亿元整");
    expect(up("1000100000000")).toBe("壹万亿零壹亿元整");
    expect(up("1000000000001")).toBe("壹万亿零壹元整");
    expect(up("9999999999999999.99")).toBe("玖仟玖佰玖拾玖万亿玖仟玖佰玖拾玖亿玖仟玖佰玖拾玖万玖仟玖佰玖拾玖元玖角玖分");
    expect(toCnyUpper("10000000000000000")).toEqual({ ok: false, error: "tooLarge" });
  });
  it("handles negatives", () => {
    expect(up(-1234.5)).toBe("负壹仟贰佰叁拾肆元伍角");
    expect(up("-0.05")).toBe("负伍分");
    expect(up("-0.001")).toBe("零元整");
  });
  it("rounds half up beyond two decimals and reports it", () => {
    const r = toCnyUpper("1.005");
    expect(r).toMatchObject({ ok: true, text: "壹元零壹分", rounded: true, normalized: "1.01" });
    expect(toCnyUpper("1.004")).toMatchObject({ text: "壹元整", rounded: true });
    expect(toCnyUpper("1.999")).toMatchObject({ text: "贰元整", rounded: true });
    expect(toCnyUpper("0.995")).toMatchObject({ text: "壹元整" });
    expect(toCnyUpper("1.500")).toMatchObject({ rounded: false });
    expect(toCnyUpper("1.5000001")).toMatchObject({ rounded: true });
  });
  it("is exact for big decimal strings", () => {
    expect(toCnyUpper("123456789012.34")).toMatchObject({ normalized: "123456789012.34" });
  });
  it("rejects bad input", () => {
    expect(toCnyUpper("")).toEqual({ ok: false, error: "empty" });
    expect(toCnyUpper("abc")).toEqual({ ok: false, error: "invalid" });
    expect(toCnyUpper("1.2.3")).toEqual({ ok: false, error: "invalid" });
    expect(toCnyUpper("¥1,234.00")).toMatchObject({ text: "壹仟贰佰叁拾肆元整" });
  });
  it("supports 圆", () => {
    expect(toCnyUpper(5, { yuanChar: "圆" })).toMatchObject({ text: "伍圆整" });
  });
});

describe("中文小写数字", () => {
  it("converts integers", () => {
    expect(toChineseLower(1234)).toBe("一千二百三十四");
    expect(toChineseLower(0)).toBe("零");
    expect(toChineseLower(10)).toBe("十");
    expect(toChineseLower(12)).toBe("十二");
    expect(toChineseLower(110)).toBe("一百一十");
    expect(toChineseLower(1010)).toBe("一千零一十");
    expect(toChineseLower(10001)).toBe("一万零一");
    expect(toChineseLower(100000000)).toBe("一亿");
    expect(toChineseLower("100000001")).toBe("一亿零一");
    expect(toChineseLower(-5)).toBe("负五");
  });
  it("converts decimals digit by digit", () => {
    expect(toChineseLower("12.50")).toBe("十二点五");
    expect(toChineseLower("0.05")).toBe("零点零五");
    expect(toChineseLower("3.14159")).toBe("三点一四一五九");
  });
  it("rejects bad input", () => {
    expect(toChineseLower("x")).toBeNull();
    expect(toChineseLower("1".repeat(17))).toBeNull();
  });
});

describe("大写 -> 数字", () => {
  const p = (s: string) => {
    const r = parseCnyUpper(s);
    return r.ok ? r.value : r.error;
  };
  it("parses typical amounts", () => {
    expect(p("零元整")).toBe("0");
    expect(p("伍分")).toBe("0.05");
    expect(p("伍角")).toBe("0.5");
    expect(p("壹拾元零壹分")).toBe("10.01");
    expect(p("拾元零壹分")).toBe("10.01");
    expect(p("壹佰元壹角")).toBe("100.1");
    expect(p("壹佰元壹角整")).toBe("100.1");
    expect(p("壹亿零壹元整")).toBe("100000001");
    expect(p("壹佰万元整")).toBe("1000000");
    expect(p("壹万亿元整")).toBe("1000000000000");
    expect(p("负壹仟贰佰叁拾肆元伍角")).toBe("-1234.5");
    expect(p("壹仟贰佰叁拾肆元整")).toBe("1234");
    expect(p("壹圆整")).toBe("1");
  });
  it("parses lower-case numerals too", () => {
    expect(p("一千二百三十四元")).toBe("1234");
    expect(p("十二元")).toBe("12");
  });
  it("rejects malformed text", () => {
    expect(p("")).toBe("empty");
    expect(p("abc")).toBe("invalid");
    expect(p("壹壹元")).toBe("invalid");
    expect(p("元")).toBe("invalid");
    expect(p("壹拾佰元")).toBe("invalid");
    expect(p("壹元壹壹分")).toBe("invalid");
  });
  it("round-trips every integer up to 30000 and many large numbers", () => {
    for (let n = 0; n <= 30000; n++) {
      const text = up(n);
      expect(p(text), String(n)).toBe(String(n));
    }
    let seed = 12345;
    const rnd = () => (seed = (seed * 1103515245 + 12345) & 0x7fffffff);
    for (let k = 0; k < 3000; k++) {
      const digits = 1 + (rnd() % 15);
      let s = String(1 + (rnd() % 9));
      for (let i = 1; i < digits; i++) s += rnd() % 3 === 0 ? "0" : String(rnd() % 10);
      const cents = String(rnd() % 100).padStart(2, "0");
      const amount = `${s}.${cents}`;
      const norm = (toCnyUpper(amount) as { normalized: string }).normalized;
      const back = parseCnyUpper(up(amount));
      expect(back.ok && back.value, amount).toBe(norm.replace(/\.00$/, "").replace(/(\.\d)0$/, "$1"));
    }
  });
});
