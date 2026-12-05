import { describe, expect, it } from "vitest";
import { DB_FLOOR, formatDb, formatSize, measuredFps, mediaErrorKind, meterPos, panFor, peakOf, pickMime, presetSupported, PRESETS, rmsOf, snapshotName, toDb, videoConstraints } from "./logic";

describe("mediaErrorKind", () => {
  it("maps DOMException names", () => {
    expect(mediaErrorKind({ name: "NotAllowedError" })).toBe("denied");
    expect(mediaErrorKind({ name: "SecurityError" })).toBe("insecure");
    expect(mediaErrorKind({ name: "NotFoundError" })).toBe("notFound");
    expect(mediaErrorKind({ name: "NotReadableError" })).toBe("busy");
    expect(mediaErrorKind({ name: "OverconstrainedError" })).toBe("constraint");
    expect(mediaErrorKind({ name: "TypeError" })).toBe("unsupported");
    expect(mediaErrorKind(new Error("x"))).toBe("other");
    expect(mediaErrorKind(null)).toBe("other");
  });
});

describe("levels", () => {
  it("computes rms and peak", () => {
    expect(rmsOf([])).toBe(0);
    expect(rmsOf([1, -1, 1, -1])).toBe(1);
    expect(peakOf([0.1, -0.5, 0.2])).toBe(0.5);
    expect(peakOf([])).toBe(0);
  });
  it("converts to dBFS with a floor", () => {
    expect(toDb(1)).toBe(0);
    expect(toDb(0.5)).toBeCloseTo(-6.02, 1);
    expect(toDb(0)).toBe(DB_FLOOR);
    expect(toDb(1e-9)).toBe(DB_FLOOR);
    expect(toDb(NaN)).toBe(DB_FLOOR);
  });
  it("maps to meter positions and text", () => {
    expect(meterPos(0)).toBe(1);
    expect(meterPos(-30)).toBe(0.5);
    expect(meterPos(-90)).toBe(0);
    expect(meterPos(6)).toBe(1);
    expect(formatDb(-12.34)).toBe("-12.3 dB");
    expect(formatDb(DB_FLOOR)).toBe("-∞ dB");
  });
});

describe("camera helpers", () => {
  const [auto, p720, p1080, p4k] = PRESETS;
  it("checks preset support against capabilities", () => {
    const caps = { width: { max: 1920 }, height: { max: 1080 } };
    expect(presetSupported(auto, caps)).toBe(true);
    expect(presetSupported(p720, caps)).toBe(true);
    expect(presetSupported(p1080, caps)).toBe(true);
    expect(presetSupported(p4k, caps)).toBe(false);
    expect(presetSupported(p4k, null)).toBe(true);
    expect(presetSupported(p4k, {})).toBe(true);
  });
  it("builds constraints", () => {
    expect(videoConstraints("", auto)).toEqual({});
    expect(videoConstraints("abc", p720)).toEqual({ deviceId: { exact: "abc" }, width: { ideal: 1280 }, height: { ideal: 720 } });
  });
  it("formats size and fps", () => {
    expect(formatSize(1920, 1080)).toBe("1920×1080");
    expect(formatSize()).toBe("—");
    expect(measuredFps(60, 2000)).toBe(30);
    expect(measuredFps(10, 100)).toBeNull();
  });
  it("names snapshots", () => {
    expect(snapshotName(new Date(2026, 0, 2, 3, 4, 5))).toBe("camera-20260102-030405.png");
  });
});

describe("audio helpers", () => {
  it("pans channels", () => {
    expect(panFor("left")).toBe(-1);
    expect(panFor("right")).toBe(1);
    expect(panFor("both")).toBe(0);
  });
  it("picks the first supported mime", () => {
    expect(pickMime((m) => m === "audio/mp4")).toBe("audio/mp4");
    expect(pickMime(() => false)).toBe("");
  });
});
