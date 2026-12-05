import { describe, expect, it } from "vitest";
import { blobToBase64, extForMime, formatClock, levelFromRms, micErrorKind, pickMime, rmsOf, takeName } from "./recorder";

describe("pickMime", () => {
  it("takes the first supported candidate", () => {
    expect(pickMime((m) => m === "audio/mp4")).toBe("audio/mp4");
    expect(pickMime((m) => m.startsWith("audio/webm"))).toBe("audio/webm;codecs=opus");
    expect(pickMime(() => false)).toBe("");
  });
  it("maps mime types to extensions", () => {
    expect(extForMime("audio/webm;codecs=opus")).toBe("webm");
    expect(extForMime("audio/mp4;codecs=mp4a.40.2")).toBe("m4a");
    expect(extForMime("audio/ogg;codecs=opus")).toBe("ogg");
    expect(extForMime("")).toBe("webm");
  });
});

describe("level meter", () => {
  it("maps rms to 0..1", () => {
    expect(levelFromRms(0)).toBe(0);
    expect(levelFromRms(1)).toBe(1);
    expect(levelFromRms(0.001)).toBeCloseTo(0.0, 5); // -60 dBFS
    expect(levelFromRms(0.1)).toBeCloseTo(40 / 60, 5);
    expect(levelFromRms(NaN)).toBe(0);
    expect(levelFromRms(5)).toBe(1);
  });
  it("computes rms", () => {
    expect(rmsOf([])).toBe(0);
    expect(rmsOf([1, -1, 1, -1])).toBe(1);
    expect(rmsOf(new Float32Array([0.5, 0.5]))).toBeCloseTo(0.5, 6);
  });
});

describe("formatClock", () => {
  it("shows tenths", () => {
    expect(formatClock(0)).toBe("0:00.0");
    expect(formatClock(5300)).toBe("0:05.3");
    expect(formatClock(65_000)).toBe("1:05.0");
    expect(formatClock(3_723_400)).toBe("1:02:03.4");
    expect(formatClock(-5)).toBe("0:00.0");
  });
});

describe("micErrorKind", () => {
  it("classifies DOMException names", () => {
    expect(micErrorKind({ name: "NotAllowedError" })).toBe("denied");
    expect(micErrorKind({ name: "NotFoundError" })).toBe("notFound");
    expect(micErrorKind({ name: "NotReadableError" })).toBe("busy");
    expect(micErrorKind({ name: "SecurityError" })).toBe("insecure");
    expect(micErrorKind(new Error("x"))).toBe("other");
    expect(micErrorKind(null)).toBe("other");
  });
});

describe("takeName / base64", () => {
  it("builds a file-system-safe name", () => {
    expect(takeName("录音", new Date(2026, 11, 5, 9, 3, 7))).toBe("录音 2026-12-05 09.03.07");
  });
  it("encodes blobs, including large ones", async () => {
    expect(await blobToBase64(new Blob([new Uint8Array([104, 105])]))).toBe("aGk=");
    const big = new Uint8Array(200_000).fill(65);
    const b64 = await blobToBase64(new Blob([big]));
    expect(atob(b64).length).toBe(200_000);
  });
});
