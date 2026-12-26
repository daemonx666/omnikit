import { describe, expect, it, vi } from "vitest";
vi.mock("../store", () => ({
  active: { value: [] },
  records: { value: [] },
  dayKey: (ms: number) => {
    const d = new Date(ms);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  },
  lang: (zh: string) => zh,
}));
import { duration, focusStats, streak } from "./wellness";
describe("wellness calculations", () => {
  it("counts a current or yesterday-ending streak without filling missing days", () => {
    const now = new Date(2026, 11, 16, 12).getTime();
    expect(streak(["2026-12-14", "2026-12-15"], now)).toBe(2);
    expect(streak(["2026-12-14", "2026-12-16"], now)).toBe(1);
    expect(streak([], now)).toBe(0);
  });
  it("shows remaining time without negative values", () => {
    expect(duration(61000)).toBe("01:01");
    expect(duration(-1)).toBe("00:00");
    expect(duration(1)).toBe("00:01");
  });
  it("starts statistics at zero with no completed sessions", () => expect(focusStats()).toEqual({ count: 0, minutes: 0 }));
});
