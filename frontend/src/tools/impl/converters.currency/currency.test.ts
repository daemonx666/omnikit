import { describe, expect, it } from "vitest";
import { amountDigits, convertAmount, fetchRates, getRate, manualKey, parseRatesResponse, type RateTable } from "./currency";

const table: RateTable = { rates: { EUR: 1, USD: 1.1, CNY: 7.7, JPY: 165 }, date: "2024-06-10", fetchedAt: 0 };

describe("currency", () => {
  it("computes cross rates through EUR", () => {
    expect(getRate("USD", "CNY", table)?.rate).toBeCloseTo(7, 10);
    expect(getRate("EUR", "JPY", table)?.rate).toBe(165);
    expect(getRate("JPY", "EUR", table)?.rate).toBeCloseTo(1 / 165, 12);
    expect(getRate("USD", "USD", table)?.rate).toBe(1);
    expect(convertAmount(100, getRate("USD", "CNY", table)!.rate)).toBeCloseTo(700, 8);
  });
  it("returns null for currencies without a rate", () => {
    expect(getRate("USD", "TWD", table)).toBeNull();
    expect(getRate("USD", "CNY", null)).toBeNull();
  });
  it("manual rates override and also work without a table", () => {
    const manual = { [manualKey("USD", "TWD")]: 32 };
    expect(getRate("USD", "TWD", table, manual)).toEqual({ rate: 32, source: "manual" });
    expect(getRate("TWD", "USD", table, manual)?.rate).toBeCloseTo(1 / 32, 12);
    expect(getRate("USD", "TWD", null, manual)?.source).toBe("manual");
    expect(getRate("USD", "CNY", table, { [manualKey("USD", "CNY")]: 7.2 })?.rate).toBe(7.2);
  });
  it("parses a frankfurter response", () => {
    const t = parseRatesResponse({ amount: 1, base: "EUR", date: "2024-06-10", rates: { USD: 1.07, CNY: 7.75, bad: "x" } }, 5);
    expect(t.rates).toEqual({ USD: 1.07, CNY: 7.75, EUR: 1 });
    expect(t.date).toBe("2024-06-10");
    expect(t.fetchedAt).toBe(5);
  });
  it("re-bases a non-EUR response", () => {
    const t = parseRatesResponse({ base: "USD", date: "2024-06-10", rates: { EUR: 0.5, CNY: 3.5 } });
    expect(t.rates.USD).toBeCloseTo(2, 10);
    expect(t.rates.CNY).toBeCloseTo(7, 10);
  });
  it("rejects malformed responses", () => {
    expect(() => parseRatesResponse(null)).toThrow();
    expect(() => parseRatesResponse({ date: 1, rates: {} })).toThrow();
    expect(() => parseRatesResponse({ date: "2024-01-01", rates: {} })).toThrow();
  });
  it("fetchRates handles errors and timeouts", async () => {
    const bad = (async () => new Response("x", { status: 500 })) as unknown as typeof fetch;
    await expect(fetchRates(100, bad)).rejects.toThrow("HTTP 500");
    const hang = ((_u: string, init: RequestInit) =>
      new Promise((_r, rej) => init.signal?.addEventListener("abort", () => rej(new Error("aborted"))))) as unknown as typeof fetch;
    await expect(fetchRates(20, hang)).rejects.toThrow("timeout");
    const ok = (async () => new Response(JSON.stringify({ base: "EUR", date: "2024-06-10", rates: { USD: 1.1 } }))) as unknown as typeof fetch;
    expect((await fetchRates(100, ok)).rates.USD).toBe(1.1);
  });
  it("picks digits", () => {
    expect(amountDigits("JPY")).toBe(0);
    expect(amountDigits("USD")).toBe(2);
  });
});
