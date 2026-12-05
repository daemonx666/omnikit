import { describe, expect, it } from "vitest";
import { CalcError, evaluate, formatResult, formatResultLocale, tryEvaluate } from "./calc";

const ev = (s: string, deg = false) => evaluate(s, { deg });
const code = (s: string) => {
  const r = tryEvaluate(s);
  return r.ok ? "ok" : r.error.code;
};

describe("calculator", () => {
  it("does basic arithmetic with precedence", () => {
    expect(ev("1+2*3")).toBe(7);
    expect(ev("(1+2)*3")).toBe(9);
    expect(ev("10-4-3")).toBe(3);
    expect(ev("2×3÷4")).toBe(1.5);
    expect(ev("100/10/5")).toBe(2);
    expect(ev("7-−2")).toBe(9);
  });
  it("handles powers right-associatively and unary minus below power", () => {
    expect(ev("2^3^2")).toBe(512);
    expect(ev("-2^2")).toBe(-4);
    expect(ev("2^-2")).toBe(0.25);
    expect(ev("(-2)^2")).toBe(4);
    expect(ev("--3")).toBe(3);
    expect(ev("-(3+4)")).toBe(-7);
  });
  it("handles implicit multiplication", () => {
    expect(ev("2π")).toBeCloseTo(2 * Math.PI, 14);
    expect(ev("2(3+4)")).toBe(14);
    expect(ev("(1+1)(2+2)")).toBe(8);
    expect(ev("3sqrt(4)")).toBe(6);
    expect(ev("2e")).toBeCloseTo(2 * Math.E, 14);
    expect(ev("2e3")).toBe(2000);
    expect(ev("2pi")).toBeCloseTo(2 * Math.PI, 14);
  });
  it("handles percent, modulo and factorial", () => {
    expect(ev("50%")).toBe(0.5);
    expect(ev("200*50%")).toBe(100);
    expect(ev("7%3")).toBe(1);
    expect(ev("10%(3)")).toBe(1);
    expect(ev("5!")).toBe(120);
    expect(ev("0!")).toBe(1);
    expect(ev("3!+1")).toBe(7);
    expect(ev("(2+1)!")).toBe(6);
    expect(ev("170!")).toBeGreaterThan(7e306);
  });
  it("evaluates functions", () => {
    expect(ev("sqrt(16)")).toBe(4);
    expect(ev("cbrt(27)")).toBe(3);
    expect(ev("abs(-3)")).toBe(3);
    expect(ev("floor(2.7)")).toBe(2);
    expect(ev("ceil(2.1)")).toBe(3);
    expect(ev("round(2.5)")).toBe(3);
    expect(ev("ln(e)")).toBe(1);
    expect(ev("log(1000)")).toBe(3);
    expect(ev("log2(8)")).toBe(3);
    expect(ev("log28")).toBeCloseTo(Math.log10(28), 14);
    expect(ev("exp(0)")).toBe(1);
    expect(ev("sin30", true)).toBe(0.5);
    expect(ev("sqrt 2*2")).toBeCloseTo(2 * Math.SQRT2, 14);
    expect(ev("√9")).toBe(3);
    expect(ev("tanh(0)")).toBe(0);
    expect(ev("cosh(0)")).toBe(1);
    expect(ev("sinh(0)")).toBe(0);
  });
  it("trigonometry in degrees and radians", () => {
    expect(ev("sin(30)", true)).toBe(0.5);
    expect(ev("cos(60)", true)).toBeCloseTo(0.5, 14);
    expect(ev("sin(180)", true)).toBe(0);
    expect(ev("cos(90)", true)).toBe(0);
    expect(ev("tan(45)", true)).toBeCloseTo(1, 14);
    expect(ev("asin(1)", true)).toBe(90);
    expect(ev("acos(0)", true)).toBe(90);
    expect(ev("atan(1)", true)).toBeCloseTo(45, 12);
    expect(ev("sin(π/2)")).toBe(1);
    expect(ev("atan(1)")).toBeCloseTo(Math.PI / 4, 14);
    expect(ev("arcsin(0.5)", true)).toBeCloseTo(30, 12);
  });
  it("uses ans", () => {
    expect(evaluate("ans*2", { ans: 21 })).toBe(42);
    expect(code("ans")).toBe("unknown");
  });
  it("reports errors", () => {
    expect(code("1/0")).toBe("divZero");
    expect(code("5%0")).toBe("divZero");
    expect(code("0^-1")).toBe("divZero");
    expect(code("")).toBe("empty");
    expect(code("   ")).toBe("empty");
    expect(code("1+")).toBe("syntax");
    expect(code("*2")).toBe("syntax");
    expect(code("1 $ 2")).toBe("syntax");
    expect(code("(1+2")).toBe("paren");
    expect(code("1+2)")).toBe("paren");
    expect(code("sqrt(-1)")).toBe("domain");
    expect(code("ln(0)")).toBe("domain");
    expect(code("asin(2)")).toBe("domain");
    expect(code("(-8)^(1/3)")).toBe("domain");
    expect(code("tan(90)")).toBe("ok"); // radians
    expect(tryEvaluate("tan(90)", { deg: true }).ok).toBe(false);
    expect(code("2.5!")).toBe("factorial");
    expect(code("(-1)!")).toBe("factorial");
    expect(code("171!")).toBe("overflow");
    expect(code("10^400")).toBe("overflow");
    expect(code("foo(2)")).toBe("unknown");
    expect(code("2x")).toBe("unknown");
  });
  it("never uses eval-like escapes", () => {
    expect(code("constructor")).toBe("unknown");
    expect(code("process.exit()")).toBe("syntax");
    expect(code("alert(1)")).toBe("unknown");
    expect(code("1;2")).toBe("syntax");
    expect(tryEvaluate("(".repeat(5000) + "1" + ")".repeat(5000)).ok).toBeDefined();
  });
  it("rounds display to 15 significant digits", () => {
    expect(formatResult(0.1 + 0.2)).toBe("0.3");
    expect(formatResult(ev("sin(π)"))).toBe("1.22464679914735e-16");
    expect(formatResult(1 / 3)).toBe("0.333333333333333");
    expect(formatResult(0)).toBe("0");
    expect(formatResult(-0)).toBe("0");
    expect(formatResult(1e22)).toBe("1e22");
    expect(formatResult(123456789012345678)).toBe("123456789012346000");
    expect(formatResultLocale(1234567.891, "en")).toBe("1,234,567.891");
    expect(formatResultLocale(0.1 + 0.2, "en")).toBe("0.3");
  });
  it("error objects carry codes", () => {
    try {
      evaluate("1/0");
    } catch (e) {
      expect(e).toBeInstanceOf(CalcError);
      expect((e as CalcError).code).toBe("divZero");
    }
  });
});
