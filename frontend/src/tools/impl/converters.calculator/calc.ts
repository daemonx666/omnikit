/**
 * Expression evaluator with its own tokenizer and recursive-descent parser. No eval, no Function.
 *
 * Grammar (lowest to highest precedence):
 *   expr    := term (('+' | '-') term)*
 *   term    := unary (('*' | '/' | '%' | implicit) unary)*        % is modulo when an operand follows, else percent
 *   unary   := ('-' | '+') unary | power
 *   power   := postfix ('^' unary)?                                 right associative: 2^3^2 = 2^9, -2^2 = -4
 *   postfix := primary ('!' | '%')*
 *   primary := number | constant | func (paren | unary) | '(' expr ')' | '√' unary
 */

export type CalcErrorCode =
  | "empty"
  | "syntax"
  | "divZero"
  | "domain"
  | "factorial"
  | "overflow"
  | "unknown"
  | "paren";

export class CalcError extends Error {
  constructor(
    public code: CalcErrorCode,
    public detail = "",
    public pos = -1,
  ) {
    super(code + (detail ? `: ${detail}` : ""));
  }
}

type Tok =
  | { t: "num"; v: number; pos: number }
  | { t: "id"; v: string; pos: number }
  | { t: "op"; v: string; pos: number }
  | { t: "end"; pos: number };

const FUNCS = new Set([
  "sin", "cos", "tan", "asin", "acos", "atan", "sinh", "cosh", "tanh", "ln", "log", "log2",
  "sqrt", "cbrt", "abs", "exp", "floor", "ceil", "round",
]);
const ALIASES: Record<string, string> = {
  arcsin: "asin", arccos: "acos", arctan: "atan", lg: "log", log10: "log", "√": "sqrt",
};
const CONSTS: Record<string, number> = { pi: Math.PI, "π": Math.PI, e: Math.E };

function tokenize(src: string): Tok[] {
  const toks: Tok[] = [];
  let i = 0;
  while (i < src.length) {
    const c = src[i];
    if (/\s/.test(c)) {
      i++;
      continue;
    }
    const num = /^(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?/.exec(src.slice(i));
    if (num) {
      toks.push({ t: "num", v: Number(num[0]), pos: i });
      i += num[0].length;
      continue;
    }
    if (/[A-Za-z]/.test(c)) {
      let j = i;
      while (j < src.length && /[A-Za-z]/.test(src[j])) j++;
      let word = src.slice(i, j).toLowerCase();
      // log2 is a function name; but "log28" is log(28).
      if (word === "log" && src[j] === "2" && !/[\d.]/.test(src[j + 1] ?? "")) {
        word = "log2";
        j++;
      }
      if (word === "log" && src.slice(j, j + 2) === "10" && !/[\d.]/.test(src[j + 2] ?? "")) j += 2;
      toks.push({ t: "id", v: word, pos: i });
      i = j;
      continue;
    }
    if (c === "π" || c === "√") {
      toks.push({ t: "id", v: c, pos: i });
      i++;
      continue;
    }
    const map: Record<string, string> = { "×": "*", "÷": "/", "−": "-", "–": "-", "（": "(", "）": ")", "＊": "*" };
    const op = map[c] ?? c;
    if ("+-*/^%!()".includes(op)) {
      toks.push({ t: "op", v: op, pos: i });
      i++;
      continue;
    }
    throw new CalcError("syntax", c, i);
  }
  toks.push({ t: "end", pos: src.length });
  return toks;
}

export interface EvalOptions {
  /** Trig functions take/return degrees. */
  deg?: boolean;
  /** Value of `ans`. */
  ans?: number;
}

const FACT_MAX = 170;

export function factorial(n: number): number {
  if (!Number.isInteger(n) || n < 0) throw new CalcError("factorial");
  if (n > FACT_MAX) throw new CalcError("overflow");
  let r = 1;
  for (let i = 2; i <= n; i++) r *= i;
  return r;
}

function rad(x: number, deg: boolean) {
  return deg ? (x * Math.PI) / 180 : x;
}
/** In degree mode, clean float noise (sin 30° = 0.49999999999999994 -> 0.5). */
function snapDeg(v: number, deg: boolean) {
  return deg && v !== 0 ? Number(v.toPrecision(15)) : v;
}
function unrad(x: number, deg: boolean) {
  return deg ? (x * 180) / Math.PI : x;
}

function callFunc(name: string, x: number, deg: boolean): number {
  switch (name) {
    case "sin":
      if (deg) {
        const m = ((x % 360) + 360) % 360;
        if (m % 180 === 0) return 0;
        if (m === 90) return 1;
        if (m === 270) return -1;
      }
      return snapDeg(Math.sin(rad(x, deg)), deg);
    case "cos":
      if (deg) {
        const m = ((x % 360) + 360) % 360;
        if (m % 180 === 90) return 0;
        if (m === 0) return 1;
        if (m === 180) return -1;
      }
      return snapDeg(Math.cos(rad(x, deg)), deg);
    case "tan": {
      if (deg) {
        const m = ((x % 180) + 180) % 180;
        if (m === 90) throw new CalcError("domain", "tan");
        if (m === 0) return 0;
      } else if (Math.abs(Math.cos(x)) < 1e-15) throw new CalcError("domain", "tan");
      return snapDeg(Math.tan(rad(x, deg)), deg);
    }
    case "asin":
      if (x < -1 || x > 1) throw new CalcError("domain", "asin");
      return unrad(Math.asin(x), deg);
    case "acos":
      if (x < -1 || x > 1) throw new CalcError("domain", "acos");
      return unrad(Math.acos(x), deg);
    case "atan":
      return unrad(Math.atan(x), deg);
    case "sinh":
      return Math.sinh(x);
    case "cosh":
      return Math.cosh(x);
    case "tanh":
      return Math.tanh(x);
    case "ln":
      if (x <= 0) throw new CalcError("domain", "ln");
      return Math.log(x);
    case "log":
      if (x <= 0) throw new CalcError("domain", "log");
      return roundNear(Math.log10(x));
    case "log2":
      if (x <= 0) throw new CalcError("domain", "log2");
      return roundNear(Math.log2(x));
    case "sqrt":
      if (x < 0) throw new CalcError("domain", "sqrt");
      return Math.sqrt(x);
    case "cbrt":
      return Math.cbrt(x);
    case "abs":
      return Math.abs(x);
    case "exp":
      return Math.exp(x);
    case "floor":
      return Math.floor(x);
    case "ceil":
      return Math.ceil(x);
    case "round":
      return Math.round(x);
  }
  throw new CalcError("unknown", name);
}

/** log10(1000) style results: snap to an integer when within float noise. */
function roundNear(v: number): number {
  const r = Math.round(v);
  return Math.abs(v - r) < 1e-13 * Math.max(1, Math.abs(v)) ? r : v;
}

class Parser {
  private i = 0;
  constructor(
    private toks: Tok[],
    private opts: EvalOptions,
  ) {}

  private get cur(): Tok {
    return this.toks[this.i];
  }
  private isOp(v: string): boolean {
    const c = this.cur;
    return c.t === "op" && c.v === v;
  }
  private startsOperand(tok: Tok): boolean {
    return tok.t === "num" || tok.t === "id" || (tok.t === "op" && tok.v === "(");
  }

  parse(): number {
    const v = this.expr();
    if (this.cur.t !== "end") {
      if (this.isOp(")")) throw new CalcError("paren", "", this.cur.pos);
      throw new CalcError("syntax", this.describe(this.cur), this.cur.pos);
    }
    return v;
  }
  private describe(t: Tok) {
    return t.t === "end" ? "" : String(t.v);
  }
  private expr(): number {
    let v = this.term();
    for (;;) {
      if (this.isOp("+")) {
        this.i++;
        v += this.term();
      } else if (this.isOp("-")) {
        this.i++;
        v -= this.term();
      } else return this.check(v);
    }
  }
  private check(v: number): number {
    if (Number.isNaN(v)) throw new CalcError("domain");
    if (!Number.isFinite(v)) throw new CalcError("overflow");
    return v;
  }
  private term(): number {
    let v = this.unary();
    for (;;) {
      const c = this.cur;
      if (c.t === "op" && (c.v === "*" || c.v === "/")) {
        this.i++;
        const r = this.unary();
        if (c.v === "/") {
          if (r === 0) throw new CalcError("divZero", "", c.pos);
          v /= r;
        } else v *= r;
      } else if (c.t === "op" && c.v === "%") {
        // Only reached when an operand follows (postfix handled percent otherwise): modulo.
        this.i++;
        const r = this.unary();
        if (r === 0) throw new CalcError("divZero", "", c.pos);
        v = v % r;
      } else if (this.startsOperand(c)) {
        v *= this.unary(); // implicit multiplication: 2π, 2(3+4), 3sin(30)
      } else return this.check(v);
      this.check(v);
    }
  }
  private unary(): number {
    if (this.isOp("-")) {
      this.i++;
      return -this.unary();
    }
    if (this.isOp("+")) {
      this.i++;
      return this.unary();
    }
    return this.power();
  }
  private power(): number {
    const base = this.postfix();
    if (this.isOp("^")) {
      this.i++;
      const exp = this.unary();
      if (base === 0 && exp < 0) throw new CalcError("divZero");
      const r = Math.pow(base, exp);
      if (Number.isNaN(r)) throw new CalcError("domain", "^");
      return this.check(r);
    }
    return base;
  }
  private postfix(): number {
    let v = this.primary();
    for (;;) {
      if (this.isOp("!")) {
        this.i++;
        v = factorial(v);
      } else if (this.isOp("%") && !this.startsOperand(this.toks[this.i + 1])) {
        // Skip "%(": treated as modulo by the term loop; a bare "%" before an operator/end is percent.
        this.i++;
        v = v / 100;
      } else return v;
    }
  }
  private primary(): number {
    const c = this.cur;
    if (c.t === "num") {
      this.i++;
      return c.v;
    }
    if (c.t === "op" && c.v === "(") {
      this.i++;
      const v = this.expr();
      if (!this.isOp(")")) throw new CalcError("paren", "", this.cur.pos);
      this.i++;
      return v;
    }
    if (c.t === "id") {
      this.i++;
      const name = ALIASES[c.v] ?? c.v;
      if (name in CONSTS) return CONSTS[name];
      if (name === "ans") {
        if (this.opts.ans === undefined) throw new CalcError("unknown", "ans", c.pos);
        return this.opts.ans;
      }
      if (FUNCS.has(name)) {
        // Function argument: parenthesised, or a bare unary operand (sin30, sqrt 2).
        const arg = this.isOp("(") ? this.parenArg() : this.funcOperand();
        return this.check(callFunc(name, arg, !!this.opts.deg));
      }
      throw new CalcError("unknown", c.v, c.pos);
    }
    if (c.t === "end") throw new CalcError("syntax", "", c.pos);
    throw new CalcError("syntax", this.describe(c), c.pos);
  }
  private parenArg(): number {
    this.i++;
    const v = this.expr();
    if (!this.isOp(")")) throw new CalcError("paren", "", this.cur.pos);
    this.i++;
    // allow factorial / power directly after the closing paren: sin(30)^2
    return v;
  }
  private funcOperand(): number {
    if (this.isOp("-")) {
      this.i++;
      return -this.funcOperand();
    }
    return this.postfix();
  }
}

export function evaluate(src: string, opts: EvalOptions = {}): number {
  if (!src.trim()) throw new CalcError("empty");
  return new Parser(tokenize(src), opts).parse();
}

export type EvalOutcome = { ok: true; value: number } | { ok: false; error: CalcError };

export function tryEvaluate(src: string, opts: EvalOptions = {}): EvalOutcome {
  try {
    return { ok: true, value: evaluate(src, opts) };
  } catch (e) {
    if (e instanceof CalcError) return { ok: false, error: e };
    return { ok: false, error: new CalcError("syntax") };
  }
}

/** Round to 15 significant digits so 0.1 + 0.2 shows 0.3. */
export function roundDisplay(v: number): number {
  return v === 0 ? 0 : Number(v.toPrecision(15));
}

/** Plain text of a result (no grouping): 15 significant digits, exponent form for extreme sizes. */
export function formatResult(v: number): string {
  const r = roundDisplay(v);
  const a = Math.abs(r);
  if (r === 0) return "0";
  if (a >= 1e21 || a < 1e-9) {
    const [m, e] = r.toExponential().split("e");
    return `${m}e${e.replace("+", "")}`;
  }
  return String(r);
}

/** Locale-formatted result for display. */
export function formatResultLocale(v: number, locale: string): string {
  const r = roundDisplay(v);
  const a = Math.abs(r);
  if (r === 0) return "0";
  if (a >= 1e21 || a < 1e-9) return formatResult(v);
  return new Intl.NumberFormat(locale, { maximumSignificantDigits: 15, useGrouping: true }).format(r);
}
