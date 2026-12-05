import { describe, expect, it } from "vitest";
import { classifyRecError, clock, needsFpsWarning, parseRegion, tailLines } from "./capture";

describe("parseRegion", () => {
  it("accepts integers and evens out the size", () => {
    expect(parseRegion({ x: 10, y: 20, w: 801, h: 601 })).toEqual({ region: { x: 10, y: 20, w: 800, h: 600 }, error: "" });
  });
  it("rejects empty, negative and fractional input", () => {
    expect(parseRegion({ x: null, y: 0, w: 100, h: 100 }).error).toBe("regionNumbers");
    expect(parseRegion({ x: -1, y: 0, w: 100, h: 100 }).error).toBe("regionNumbers");
    expect(parseRegion({ x: 0.5, y: 0, w: 100, h: 100 }).error).toBe("regionNumbers");
  });
  it("rejects tiny regions", () => {
    expect(parseRegion({ x: 0, y: 0, w: 8, h: 600 }).error).toBe("regionSize");
    expect(parseRegion({ x: 0, y: 0, w: 17, h: 15 }).error).toBe("regionSize");
  });
});

describe("misc", () => {
  it("warns about 60 fps on software encoders only", () => {
    expect(needsFpsWarning(60, false)).toBe(true);
    expect(needsFpsWarning(60, true)).toBe(false);
    expect(needsFpsWarning(30, false)).toBe(false);
  });
  it("formats the clock", () => {
    expect(clock(0)).toBe("00:00");
    expect(clock(65_400)).toBe("01:05");
    expect(clock(3_723_000)).toBe("1:02:03");
  });
  it("classifies errors", () => {
    expect(classifyRecError("NO_FRAMES")).toBe("noFrames");
    expect(classifyRecError("Error: NO_FRAMES")).toBe("noFrames");
    expect(classifyRecError("Could not find video device")).toBe("other");
  });
  it("trims ffmpeg noise", () => {
    const msg = "objc[1]: class `X' not linked into application\n\nreal error\nsecond\n";
    expect(tailLines(msg)).toBe("real error\nsecond");
    expect(tailLines("a\nb\nc\nd\ne\nf", 2)).toBe("e\nf");
  });
});
