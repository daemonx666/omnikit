import { describe, expect, it } from "vitest";
import { MAX_BYTES, MAX_SIDE, canSendAsIs, dataUrlBytes, dataUrlMime, fitSize, pickFormat } from "./image";

describe("fitSize", () => {
  it("leaves small images alone", () => {
    expect(fitSize(800, 600)).toEqual({ width: 800, height: 600, scale: 1, resized: false });
    expect(fitSize(2048, 1000)).toMatchObject({ width: 2048, height: 1000, resized: false });
  });
  it("scales the long side down to 2048 and keeps the aspect ratio", () => {
    expect(fitSize(4096, 2048)).toMatchObject({ width: 2048, height: 1024, scale: 0.5, resized: true });
    expect(fitSize(1000, 5000)).toMatchObject({ width: 410, height: 2048, resized: true });
    expect(fitSize(2880, 1800)).toMatchObject({ width: 2048, height: 1280, resized: true });
  });
  it("never produces a zero side and respects a custom limit", () => {
    expect(fitSize(100000, 10)).toMatchObject({ width: 2048, height: 1, resized: true });
    expect(fitSize(1000, 500, 500)).toMatchObject({ width: 500, height: 250 });
    expect(fitSize(0, 0).resized).toBe(false);
    expect(MAX_SIDE).toBe(2048);
  });
});

describe("data URLs", () => {
  it("counts the bytes behind the base64", () => {
    expect(dataUrlBytes("data:image/png;base64,QUJD")).toBe(3);
    expect(dataUrlBytes("data:image/png;base64,QUI=")).toBe(2);
    expect(dataUrlBytes("data:image/png;base64,QQ==")).toBe(1);
    expect(dataUrlBytes("nonsense")).toBe(0);
    expect(dataUrlMime("data:IMAGE/PNG;base64,AA==")).toBe("image/png");
    expect(dataUrlMime("x")).toBe("");
  });
});

describe("what gets re-encoded", () => {
  const ok = { width: 1200, height: 800, mime: "image/png", bytes: 500_000 };
  it("sends supported small images as they are", () => {
    expect(canSendAsIs(ok)).toBe(true);
    expect(canSendAsIs({ ...ok, mime: "image/jpeg" })).toBe(true);
  });
  it("re-encodes large, heavy or unsupported images", () => {
    expect(canSendAsIs({ ...ok, width: 4000 })).toBe(false);
    expect(canSendAsIs({ ...ok, bytes: MAX_BYTES + 1 })).toBe(false);
    expect(canSendAsIs({ ...ok, mime: "image/bmp" })).toBe(false);
    expect(canSendAsIs({ ...ok, mime: "image/gif" })).toBe(false);
  });
  it("keeps PNG unless it is too big", () => {
    expect(pickFormat(1_000_000)).toBe("png");
    expect(pickFormat(MAX_BYTES)).toBe("png");
    expect(pickFormat(MAX_BYTES + 1)).toBe("jpeg");
  });
});
